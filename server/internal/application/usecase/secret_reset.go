package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errNoticeQueueFull は、案内を待つ申し込みを、預かる数の上限のために、預けられなかったことを示す(ADR-043)。
// 受け付けは、完了できなかったことを示す。連絡先が登録されているかどうかに、依らない。
var errNoticeQueueFull = errors.New("usecase: pending notices full")

// resetLoginFailuresOperation は、再設定の完了の後に、ログインの計数を戻す手順が、エラーになった場合に、
// 記録する操作の名前である(ADR-044 の Consequences)。
const resetLoginFailuresOperation = "reset login failures"

// SecretResetRequester は、「秘密の再設定を申し込む」ユースケースである(UC-04 基本フロー 1〜2、A1、A2)。
// 受け付けだけを行う。連絡先から、利用者を調べない。保管先を、読まず、書かない(ADR-043)。
type SecretResetRequester struct {
	pending port.PendingNotices
	limiter port.AttemptLimiter
	rules   domain.LimitRules
	clock   port.Clock
	events  port.EventRecorder
}

// NewSecretResetRequester は、SecretResetRequester を作る。
func NewSecretResetRequester(pending port.PendingNotices, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *SecretResetRequester {
	return &SecretResetRequester{pending: pending, limiter: limiter, rules: rules, clock: clock, events: events}
}

// Request は、再設定の申し込みを受け付け、案内を待つ申し込みとして預ける。応答は、連絡先が登録されているかどうか、
// 案内を送ったかどうか、引き渡せたかどうかに依らない(SC-D2)。拒否は、仕様「秘密を再設定する」の表の順に判定する。
func (r *SecretResetRequester) Request(ctx context.Context, in RequestSecretResetInput) (err error) {
	a := begin(r.events, "request secret reset", in.Source)
	defer a.finish(ctx, &err)

	contact, err := domain.NewContact(in.Contact)
	if err != nil {
		return rejectedFields(FieldContact)
	}
	now := r.clock.Now()
	exceeded, admitted, err := r.limiter.Admit(ctx, now, r.rules.SecretResetRequestBySource(in.Source), r.rules.SecretResetRequestByContact(contact))
	if err != nil {
		return err
	}
	if !admitted {
		a.limitExceeded(ctx, exceeded)
		return rejected(RateLimited)
	}
	// 受け付けたことは、利用者を調べる前に記録する。利用者の識別子は、持たない(ADR-043)。
	a.record(ctx, domain.EventSecretResetRequested)

	// 案内の言語の扱いは、登録の申し込みと同じである(ML-D5)。案内を送る手順が終わるまで、メモリに持つ(SC-D2)。
	language := domain.ParseDisplayLanguage(in.DisplayLanguage)
	if !r.pending.Hold(ctx, domain.PendingNotice{Kind: domain.NoticeSecretReset, Contact: contact, Language: language, AcceptedAt: now, Source: in.Source}) {
		return errNoticeQueueFull
	}
	return nil
}

// SecretResetCompleter は、「秘密の再設定を完了する」ユースケースである(UC-04 基本フロー 3〜5、E1〜E3)。
type SecretResetCompleter struct {
	resets        port.SecretResetStore
	users         port.UserDirectory
	commonSecrets port.CommonSecretList
	hasher        port.SecretHasher
	tx            port.Transactor
	connections   port.SessionConnections
	announcer     *PresenceAnnouncer
	limiter       port.AttemptLimiter
	rules         domain.LimitRules
	clock         port.Clock
	events        port.EventRecorder
}

// NewSecretResetCompleter は、SecretResetCompleter を作る。
func NewSecretResetCompleter(resets port.SecretResetStore, users port.UserDirectory, commonSecrets port.CommonSecretList, hasher port.SecretHasher, tx port.Transactor, connections port.SessionConnections, announcer *PresenceAnnouncer, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *SecretResetCompleter {
	return &SecretResetCompleter{resets: resets, users: users, commonSecrets: commonSecrets, hasher: hasher, tx: tx, connections: connections, announcer: announcer, limiter: limiter, rules: rules, clock: clock, events: events}
}

// errResetConsumed は、トランザクションの中で、再設定の申し込みが、既に使えなくなっていたことを示す。
var errResetConsumed = errors.New("usecase: secret reset already consumed")

// Complete は、再設定の資格を確かめて、秘密を置き換え、その利用者の、すべてのログイン状態を無効にする。
// ログイン状態は、与えない。拒否は、仕様「秘密を再設定する」の表の順に判定する。
func (c *SecretResetCompleter) Complete(ctx context.Context, in CompleteSecretResetInput) (err error) {
	a := begin(c.events, "complete secret reset", in.Source)
	defer a.finish(ctx, &err)

	now := c.clock.Now()
	exceeded, admitted, err := c.limiter.Admit(ctx, now, c.rules.SecretResetCompletionBySource(in.Source))
	if err != nil {
		return err
	}
	if !admitted {
		a.limitExceeded(ctx, exceeded)
		return rejected(RateLimited)
	}

	// 資格の確認を、秘密の規則より先に行う。現在の秘密と同じかどうかを、案内を持つ人にだけ示すためである(SC-D4)。
	reset, found, err := c.resets.Find(ctx, in.Credential, now)
	if err != nil {
		return err
	}
	if !found {
		return rejected(InvalidSecretResetCredential)
	}
	account, found, err := c.users.FindAccount(ctx, reset.UserID)
	if err != nil {
		return err
	}
	if !found {
		return rejected(InvalidSecretResetCredential)
	}
	a.identify(account.User.ID)

	secret, err := domain.NewSecret(in.Secret, account.Contact, account.User.Handle.String())
	if err != nil || c.commonSecrets.Contains(secret) {
		return rejectedFields(FieldSecret)
	}
	// 現在の秘密と同じものは、受け付けない。照合は、秘密の計算を1回行うため、ほかの規則を満たした後に行う(SC-D4)。
	same, err := c.hasher.Verify(ctx, secret.Expose(), account.Secret)
	if err != nil {
		return err
	}
	if same {
		return rejectedFields(FieldSecret)
	}

	// 秘密の計算は、トランザクションの前に行う(ADR-044)。
	hash, err := c.hasher.Hash(ctx, secret)
	if err != nil {
		return err
	}

	// 申し込みを使用済みにすること、秘密の置き換え、ログイン状態の無効化を、一体として行う(ADR-044)。
	// 関数の中では、渡された操作のほかに、ポートを呼ばない。
	var revoked []domain.SessionID
	err = c.tx.InAccountTransaction(ctx, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.SerializeReplacements(ctx, account.User.ID); err != nil {
			return err
		}
		consumed, found, err := w.ConsumeSecretReset(ctx, in.Credential, now)
		if err != nil {
			return err
		}
		if !found || consumed.UserID != account.User.ID {
			return errResetConsumed
		}
		if err := w.ReplaceSecret(ctx, account.User.ID, hash); err != nil {
			return err
		}
		revoked, err = w.RevokeSessions(ctx, account.User.ID, "")
		return err
	})
	switch {
	case errors.Is(err, errResetConsumed):
		// 同時の完了、再度の申し込み、連絡先の置き換えによって、使えなくなっていた(SC-05)。
		return rejected(InvalidSecretResetCredential)
	case err != nil:
		return err
	}

	// 確定の後に行う手順は、エラーになっても、操作を完了とする(ADR-044 の Consequences)。
	closeSessions(ctx, a, c.connections, c.announcer, revoked...)
	// ログインの、連絡先ごとの計数を、0に戻す(SC-D5)。送信元ごとの計数は、戻さない。
	if err := c.limiter.Reset(ctx, c.rules.LoginFailureByContact(account.Contact)); err != nil {
		a.failed(ctx, resetLoginFailuresOperation, err)
	}
	a.record(ctx, domain.EventSecretResetCompleted)
	return nil
}
