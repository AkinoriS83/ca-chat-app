package usecase

import (
	"context"
	"io"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// sessionLifetime は、ログイン状態の有効期限までの時間(AUTH-24)。要求によって、延びない。
const sessionLifetime = 30 * 24 * time.Hour

// 連続した失敗による制限(AUTH-21)。
const (
	loginWindow      = 15 * time.Minute
	loginMaxAttempts = 5
)

// loginAttemptsKey は、ログインの、連続した失敗を数える単位(AUTH-21)。contact は、揃えた後の値である。
// 再設定の完了も、同じ単位を、0 に戻す。
func loginAttemptsKey(contact string) string {
	return "login:contact:" + domain.ContactDigest(contact)
}

// Login は、ログインし、以前のログイン状態の利用者の、プレゼンスの変化を届ける(AUTH-19、PRES-04)。inport.Login を実装する。
type Login struct {
	accounts outport.Accounts
	sessions outport.Sessions
	store    outport.MessageStore
	blocks   outport.Blocks
	hasher   outport.SecretHasher
	limiter  outport.Limiter
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
	random   io.Reader
}

var _ inport.Login = (*Login)(nil)

// NewLogin は、Login を作る。now は、現在の時刻を返す関数、random は、暗号に使える乱数の、読み取り元である。
func NewLogin(accounts outport.Accounts, sessions outport.Sessions, store outport.MessageStore, blocks outport.Blocks, hasher outport.SecretHasher, limiter outport.Limiter, delivery outport.Delivery, log outport.EventLog, now func() time.Time, random io.Reader) *Login {
	return &Login{accounts: accounts, sessions: sessions, store: store, blocks: blocks, hasher: hasher, limiter: limiter, delivery: delivery, log: log, now: now, random: random}
}

// Execute は、照合に成功した場合に、新しいログイン状態を与え、伴っていたログイン状態を、無効にする(AUTH-23)。
//
//   - 判定の順は、項目の有無(AUTH-20)、連続した失敗の制限(AUTH-21)、照合(AUTH-22)である。
//   - 照合の前に、試行を、1回数え、ログイン状態を作った後に、0 に戻す。失敗の後に数えると、同時の要求が、すべて、
//     照合に進むためである。照合に成功した後の、処理の失敗では、数えたままになる。
//   - 照合に使った秘密が、ログイン状態を作るまでに、置き換えられていた場合は、照合の失敗として、拒否する(AUTH-40)。
//   - 利用者が居ない場合も、居る場合と同じ計算を行い、同じ理由で拒否する。応答の内容と、時間から、区別させないためである。
//   - 口を終わらせるのは、ログイン状態を無効にした後である(ADR-0011)。
func (u *Login) Execute(ctx context.Context, in inport.LoginInput) (inport.LoginOutput, error) {
	now := u.now()
	op := &operation{log: u.log, name: "login", at: now, source: in.Source}

	if in.Contact == nil || in.Secret == nil {
		return inport.LoginOutput{}, reject(inport.ReasonInvalidInput)
	}

	// AUTH-04 に当たらない連絡先の利用者は、居ない。数えることは、検証を通らない連絡先でも、行う。
	var (
		user   domain.User
		stored domain.StoredSecret
		found  bool
	)
	if contact, err := domain.NewContact(*in.Contact); err == nil {
		user, stored, found, err = u.accounts.FindByContact(ctx, contact)
		if err != nil {
			return inport.LoginOutput{}, op.fail("連絡先の利用者を引けなかった", err)
		}
		op.subject = user.ID
	}

	attempts := outport.Limit{
		Key:    loginAttemptsKey(domain.NormalizeContact(*in.Contact)),
		Window: loginWindow,
		Max:    loginMaxAttempts,
	}
	if !u.limiter.CountAttempt(now, attempts) {
		op.record(outport.EventLoginBlocked)
		return inport.LoginOutput{}, reject(inport.ReasonLoginBlocked)
	}
	// 利用者が居ない場合は、stored が、ゼロ値である。
	match, err := u.hasher.Verify(ctx, stored, *in.Secret)
	if err != nil {
		return inport.LoginOutput{}, op.fail("認証に用いる秘密を照合できなかった", err)
	}
	if !found || !match {
		op.record(outport.EventLoginFailed)
		return inport.LoginOutput{}, reject(inport.ReasonLoginFailed)
	}

	// 伴っていたログイン状態。期限を過ぎたものも、除く。
	previous, hadPrevious, err := findSession(ctx, u.sessions, in.Token)
	if err != nil {
		return inport.LoginOutput{}, op.fail("以前のログイン状態を引けなかった", err)
	}
	var old *domain.SessionID
	if hadPrevious {
		old = &previous.ID
		if !previous.ExpiredAt(now) {
			op.actor = previous.User
		}
	}

	token, err := domain.NewToken(u.random)
	if err != nil {
		return inport.LoginOutput{}, op.fail("ログイン状態を示す資格を作れなかった", err)
	}
	session, created, err := u.sessions.ReplaceSession(ctx, old, token.Hash(), user.ID, stored, now.Add(sessionLifetime))
	if err != nil {
		return inport.LoginOutput{}, op.fail("ログイン状態を保管できなかった", err)
	}
	if !created {
		// 照合した後に、秘密が、置き換えられた。以前の秘密での、照合の失敗として扱う(AUTH-40)。
		op.record(outport.EventLoginFailed)
		return inport.LoginOutput{}, reject(inport.ReasonLoginFailed)
	}
	u.limiter.Clear(attempts.Key)
	if hadPrevious {
		// 以前のログイン状態の利用者は、ログインした利用者とは、限らない。
		terminateSession(ctx, u.store, u.blocks, u.delivery, op, previous.User, previous.ID)
	}
	op.record(outport.EventLoginSucceeded)
	return inport.LoginOutput{Token: token.Reveal(), ExpiresAt: session.ExpiresAt, User: toProfile(user)}, nil
}
