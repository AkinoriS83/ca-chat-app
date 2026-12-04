package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// Authenticator は、「ログインする」ユースケースである(UC-02)。
type Authenticator struct {
	users       port.UserDirectory
	hasher      port.SecretHasher
	sessions    port.SessionStore
	connections port.SessionConnections
	announcer   *PresenceAnnouncer
	credentials port.CredentialSource
	limiter     port.AttemptLimiter
	rules       domain.LimitRules
	clock       port.Clock
	events      port.EventRecorder
}

// NewAuthenticator は、Authenticator を作る。
func NewAuthenticator(users port.UserDirectory, hasher port.SecretHasher, sessions port.SessionStore, connections port.SessionConnections, announcer *PresenceAnnouncer, credentials port.CredentialSource, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *Authenticator {
	return &Authenticator{users: users, hasher: hasher, sessions: sessions, connections: connections, announcer: announcer, credentials: credentials, limiter: limiter, rules: rules, clock: clock, events: events}
}

// Login は、連絡先と秘密を照合し、新しいログイン状態を与える。
//
// 失敗の経路は、どれも、秘密の計算を、ちょうど1回行う(RL-13)。上限による拒否は、除く。
// 失敗は、照合の前に数え、照合に成功したときに、戻す。確かめることと数えることを分けると、
// 同時の要求が、上限を超えて照合に進むためである。
func (l *Authenticator) Login(ctx context.Context, in LoginInput) (out LoginOutput, err error) {
	a := begin(l.events, "login", in.Source)
	defer a.finish(ctx, &err)

	// 規則を満たさない連絡先は、照合の失敗として扱う。連絡先ごとには、数えない。
	contact, contactErr := domain.NewContact(in.Contact)
	contactValid := contactErr == nil

	now := l.clock.Now()
	bySource := l.rules.LoginFailureBySource(in.Source)
	byContact := l.rules.LoginFailureByContact(contact)
	limits := []domain.Limit{bySource}
	if contactValid {
		limits = append(limits, byContact)
	}
	exceeded, admitted, err := l.limiter.Admit(ctx, now, limits...)
	if err != nil {
		return LoginOutput{}, err
	}
	if !admitted {
		// 照合は、行わない。
		a.limitExceeded(ctx, exceeded)
		return LoginOutput{}, rejected(RateLimited)
	}

	matched, user, stored, err := l.verify(ctx, a, contact, contactValid, in.Secret)
	if err != nil {
		return LoginOutput{}, err
	}
	if !matched {
		// それまでのログイン状態は、変えない。数えた1回は、失敗として残る。
		a.record(ctx, domain.EventLoginFailed)
		return LoginOutput{}, rejected(LoginFailed)
	}

	if err := l.limiter.Forgive(ctx, bySource); err != nil {
		return LoginOutput{}, err
	}
	if err := l.limiter.Reset(ctx, byContact); err != nil {
		return LoginOutput{}, err
	}

	// ログイン状態を持つブラウザでのログインでは、それまでのログイン状態を無効にする(RL-14)。
	// 無効にしてから、接続を閉じる。逆の順では、閉じた後、無効にする前に、同じ資格で接続できる。
	if in.Credential != "" {
		previous, found, err := l.sessions.Revoke(ctx, in.Credential)
		if err != nil {
			return LoginOutput{}, err
		}
		if found {
			announcePresence(ctx, a, l.announcer, l.connections.CloseBySession(ctx, previous))
		}
	}

	credential, err := l.credentials.NewCredential()
	if err != nil {
		return LoginOutput{}, err
	}
	// 照合に使った、保管した秘密のままであれば、作る。照合の後に、秘密が置き換わっていれば、作られない(ADR-044)。
	// 照合の失敗と同じ拒否とする(DD-16)。数えた分は、戻したままである。
	session, created, err := l.sessions.Create(ctx, credential, user.ID, stored, now.Add(domain.SessionLifetime))
	if err != nil {
		return LoginOutput{}, err
	}
	if !created {
		a.record(ctx, domain.EventLoginFailed)
		return LoginOutput{}, rejected(LoginFailed)
	}

	a.record(ctx, domain.EventLoginSucceeded)
	return LoginOutput{
		Credential: credential,
		SessionID:  string(session.ID),
		ExpiresAt:  session.ExpiresAt,
		User:       toUserView(user),
	}, nil
}

// verify は、連絡先に当たる利用者の、保管した秘密と照合する。
// 照合する相手がない場合(連絡先が正しくない、登録されていない)は、同じ重さの計算を、1回行う。
// 秘密は、規則で検証しない。規則を満たさない秘密は、保管した値と一致しない。
// 照合に使った、保管した秘密を返す。
func (l *Authenticator) verify(ctx context.Context, a *attempt, contact domain.Contact, contactValid bool, secret string) (bool, domain.User, domain.SecretHash, error) {
	if contactValid {
		user, stored, found, err := l.users.FindByContact(ctx, contact)
		if err != nil {
			return false, domain.User{}, "", err
		}
		if found {
			a.identify(user.ID)
			matched, err := l.hasher.Verify(ctx, secret, stored)
			return matched, user, stored, err
		}
	}
	return false, domain.User{}, "", l.hasher.VerifyDummy(ctx)
}

// SessionKeeper は、「現在のログイン状態を確かめる」と「ログアウトする」ユースケースである(UC-03)。
type SessionKeeper struct {
	gate        *SessionGate
	sessions    port.SessionStore
	connections port.SessionConnections
	announcer   *PresenceAnnouncer
	clock       port.Clock
	events      port.EventRecorder
}

// NewSessionKeeper は、SessionKeeper を作る。
func NewSessionKeeper(gate *SessionGate, sessions port.SessionStore, connections port.SessionConnections, announcer *PresenceAnnouncer, clock port.Clock, events port.EventRecorder) *SessionKeeper {
	return &SessionKeeper{gate: gate, sessions: sessions, connections: connections, announcer: announcer, clock: clock, events: events}
}

// Current は、資格に当たる、ログイン中の利用者を返す。
// ログイン状態が有効でない場合は、拒否とせず、ログインしていないことを示す。理由は、区別せず、
// 認証の拒否として記録しない(RL-D9)。確かめられなかった場合は、エラーを返す(RL-23)。
func (k *SessionKeeper) Current(ctx context.Context, in CurrentSessionInput) (out CurrentSessionOutput, err error) {
	a := begin(k.events, "current session", in.Source)
	defer a.finish(ctx, &err)

	if in.Credential == "" {
		return CurrentSessionOutput{}, nil
	}
	session, user, found, err := k.sessions.Find(ctx, in.Credential, k.clock.Now())
	if err != nil {
		return CurrentSessionOutput{}, err
	}
	if !found {
		return CurrentSessionOutput{}, nil
	}
	return CurrentSessionOutput{Authenticated: true, SessionID: string(session.ID), User: toUserView(user)}, nil
}

// Logout は、ログイン状態を無効にし、そのログイン状態による接続を閉じる。
// 無効にしてから、閉じる(Login と同じ順である)。
func (k *SessionKeeper) Logout(ctx context.Context, in LogoutInput) (err error) {
	a := begin(k.events, "logout", in.Source)
	defer a.finish(ctx, &err)

	session, _, err := k.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return err
	}
	if _, _, err := k.sessions.Revoke(ctx, in.Actor.Credential); err != nil {
		return err
	}
	closeSessions(ctx, a, k.connections, k.announcer, session.ID)

	a.record(ctx, domain.EventLoggedOut)
	return nil
}

// announcePresenceOperation は、変化を届ける手順が、エラーになった場合に、記録する操作の名前である。
const announcePresenceOperation = "announce presence"

// announcePresence は、ログイン状態を無効にしたことで、オフラインになった利用者の変化を届ける。
// 手順がエラーになっても、操作の結果は、変えない(ログイン状態は、既に無効である)。エラーは、変化を届ける手順の
// 名前で、完了できなかったこととして記録する。変化は、届け終えていない利用者に残り、次の、猶予を確かめる操作が、
// やり直す(ADR-039)。エラーを返すと、端末に、ログアウトできなかったと示されるため、返さない。
func announcePresence(ctx context.Context, a *attempt, announcer *PresenceAnnouncer, wentOffline []domain.UserID) {
	for _, id := range wentOffline {
		if err := announcer.announce(ctx, id); err != nil {
			a.failed(ctx, announcePresenceOperation, err)
		}
	}
}

// closeSessions は、無効にしたログイン状態のそれぞれについて、接続を閉じ、オフラインになった利用者の変化を届ける。
// ログアウト、ログインし直し、秘密の置き換え(再設定の完了、秘密の変更)が使う。無効にしてから、呼ぶ(ADR-014、
// ADR-044)。変化を届ける手順のエラーは、announcePresence の通り、記録だけを行う。
func closeSessions(ctx context.Context, a *attempt, connections port.SessionConnections, announcer *PresenceAnnouncer, revoked ...domain.SessionID) {
	for _, id := range revoked {
		announcePresence(ctx, a, announcer, connections.CloseBySession(ctx, id))
	}
}
