package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ChangeSecret は、認証に用いる秘密を変更し、プレゼンスの変化を届ける(AUTH-36、PRES-04)。inport.ChangeSecret を実装する。
type ChangeSecret struct {
	accounts outport.Accounts
	sessions outport.Sessions
	store    outport.MessageStore
	blocks   outport.Blocks
	hasher   outport.SecretHasher
	limiter  outport.Limiter
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.ChangeSecret = (*ChangeSecret)(nil)

// NewChangeSecret は、ChangeSecret を作る。now は、現在の時刻を返す関数である。
func NewChangeSecret(accounts outport.Accounts, sessions outport.Sessions, store outport.MessageStore, blocks outport.Blocks, hasher outport.SecretHasher, limiter outport.Limiter, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *ChangeSecret {
	return &ChangeSecret{accounts: accounts, sessions: sessions, store: store, blocks: blocks, hasher: hasher, limiter: limiter, delivery: delivery, log: log, now: now}
}

// Execute は、要求を行った利用者の秘密を置き換え、操作した端末のものを除く、すべてのログイン状態を、無効にする。
//
//   - 判定の順は、ログイン状態(AUTH-03)、新しい秘密と、現在の秘密の有無(AUTH-37)、2つが同じ値でないこと(AUTH-42)、
//     連続した失敗の制限(AUTH-38)、照合(AUTH-39)である。新しい秘密の理由は、現在の秘密がない場合にも、示す。
//   - 照合の前に、試行を、1回数え、置き換えた後に、0 に戻す(ログインと、同じである)。
//   - 判定に使った秘密が、置き換えるまでに変わっていた場合は、ログイン状態の判定から、やり直す(AUTH-40)。試行は、数え直さない。
func (u *ChangeSecret) Execute(ctx context.Context, in inport.ChangeSecretInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "change_secret", at: now, source: in.Source}

	session, err := authenticate(ctx, u.sessions, op, in.Token)
	if err != nil {
		return err
	}
	secret, err := domain.NewSecret(valueOrEmpty(in.New))
	if err != nil {
		return rejectNewSecret(err)
	}
	if in.Current == nil {
		return reject(inport.ReasonInvalidInput)
	}
	if *in.Current == valueOrEmpty(in.New) {
		return reject(inport.ReasonSecretUnchanged)
	}
	attempts := currentSecretAttempts(session.User)
	if !u.limiter.CountAttempt(now, attempts) {
		op.record(outport.EventSecretChangeBlocked)
		return reject(inport.ReasonChangeBlocked)
	}

	var replacement domain.StoredSecret
	for try := range replaceMaxTries {
		if try > 0 {
			if session, err = authenticate(ctx, u.sessions, op, in.Token); err != nil {
				return err
			}
		}
		current, found, err := u.accounts.FindSecretByID(ctx, session.User)
		if err != nil {
			return op.fail("保管した秘密を引けなかった", err)
		}
		if !found {
			return op.fail("保管した秘密を引けなかった", errUserMissing)
		}
		match, err := u.hasher.Verify(ctx, current, *in.Current)
		if err != nil {
			return op.fail("認証に用いる秘密を照合できなかった", err)
		}
		if !match {
			op.record(outport.EventSecretChangeFailed)
			return reject(inport.ReasonCurrentSecretWrong)
		}
		// 計算は、保管した秘密に依らない。やり直しでは、行わない。
		if replacement == (domain.StoredSecret{}) {
			if replacement, err = u.hasher.Hash(ctx, secret); err != nil {
				return op.fail("認証に用いる秘密を計算できなかった", err)
			}
		}
		result, err := u.accounts.ChangeSecret(ctx, session.User, session.ID, current, replacement)
		if err != nil {
			return op.fail("秘密を置き換えられなかった", err)
		}
		switch result.Result {
		case outport.SecretReplaced:
			// 置き換えとは、ともに確定しない(ADR-0014「帰結」)。
			u.limiter.Clear(attempts.Key)
			for _, removed := range result.Removed {
				terminateSession(ctx, u.store, u.blocks, u.delivery, op, session.User, removed)
			}
			op.record(outport.EventSecretChanged)
			return nil
		case outport.SecretTargetGone:
			// ログイン状態を確かめた後に、同じ端末でのログインなどが、先に完了した。
			return op.requireLogin()
		case outport.SecretStale:
		default:
			return op.fail("秘密の置き換えの結果を、読めなかった", errUnknownResult)
		}
	}
	return op.fail("秘密を置き換えられなかった", errSecretKeepsChanging)
}
