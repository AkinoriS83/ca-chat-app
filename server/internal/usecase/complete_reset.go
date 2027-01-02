package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 再設定の完了の、頻度の上限(AUTH-33)。
const (
	completeResetWindow      = time.Hour
	completeResetMaxBySource = 20
)

// CompleteReset は、再設定を完了し、プレゼンスの変化を届ける(AUTH-30、PRES-04)。inport.CompleteReset を実装する。
type CompleteReset struct {
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	hasher   outport.SecretHasher
	limiter  outport.Limiter
	delivery outport.Delivery
	notifier outport.Notifier
	log      outport.EventLog
	detached *Detached
	now      func() time.Time
}

var _ inport.CompleteReset = (*CompleteReset)(nil)

// NewCompleteReset は、CompleteReset を作る。now は、現在の時刻を返す関数である。
func NewCompleteReset(accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, hasher outport.SecretHasher, limiter outport.Limiter, delivery outport.Delivery, notifier outport.Notifier, log outport.EventLog, detached *Detached, now func() time.Time) *CompleteReset {
	return &CompleteReset{accounts: accounts, store: store, blocks: blocks, hasher: hasher, limiter: limiter, delivery: delivery, notifier: notifier, log: log, detached: detached, now: now}
}

// Execute は、申し込みの利用者の秘密を置き換え、すべてのログイン状態を、無効にする。ログイン状態は、与えない。
//
//   - 判定の順は、頻度の上限(AUTH-33)、再設定のための資格(AUTH-34)、新しい秘密(AUTH-35)、現在の秘密と同じ値でないこと
//     (AUTH-41)である。資格が無効である、どの場合も、同じ理由で拒否する。
//   - 判定に使った秘密が、置き換えるまでに変わっていた場合は、申し込みを引くところから、やり直す(AUTH-40)。
//   - 置き換えた後に行うことは、置き換えとは、ともに確定しない。失敗を返さない(ADR-0014「帰結」)。
func (u *CompleteReset) Execute(ctx context.Context, in inport.CompleteResetInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "complete_reset", at: now, source: in.Source}

	if !u.limiter.Allow(now, outport.Limit{Key: "reset_complete:source:" + in.Source, Window: completeResetWindow, Max: completeResetMaxBySource}) {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}
	token, err := domain.ParseToken(valueOrEmpty(in.Reset))
	if err != nil {
		return reject(inport.ReasonResetInvalid)
	}
	// 新しい秘密の拒否は、資格の判定の後に返す。
	secret, secretErr := domain.NewSecret(valueOrEmpty(in.Secret))

	var replacement domain.StoredSecret
	for range replaceMaxTries {
		reset, current, found, err := u.accounts.FindResetApplication(ctx, token.Hash())
		if err != nil {
			return op.fail("再設定の申し込みを引けなかった", err)
		}
		if !found || reset.ExpiredAt(now) {
			return reject(inport.ReasonResetInvalid)
		}
		if secretErr != nil {
			return rejectNewSecret(secretErr)
		}
		same, err := u.hasher.Verify(ctx, current, secret.Reveal())
		if err != nil {
			return op.fail("認証に用いる秘密を照合できなかった", err)
		}
		if same {
			return reject(inport.ReasonSecretUnchanged)
		}
		// 計算は、保管した秘密に依らない。やり直しでは、行わない。
		if replacement == (domain.StoredSecret{}) {
			if replacement, err = u.hasher.Hash(ctx, secret); err != nil {
				return op.fail("認証に用いる秘密を計算できなかった", err)
			}
		}
		result, err := u.accounts.CompleteReset(ctx, token.Hash(), current, replacement)
		if err != nil {
			return op.fail("秘密を置き換えられなかった", err)
		}
		switch result.Result {
		case outport.SecretReplaced:
			op.subject = reset.User
			u.finish(ctx, op, reset, result.Removed, domain.NoticeLanguage(in.Language))
			return nil
		case outport.SecretTargetGone:
			// 引いた後に、同じ資格の、別の要求が、先に完了したか、再び申し込まれた。
			return reject(inport.ReasonResetInvalid)
		case outport.SecretStale:
		default:
			return op.fail("秘密の置き換えの結果を、読めなかった", errUnknownResult)
		}
	}
	return op.fail("秘密を置き換えられなかった", errSecretKeepsChanging)
}

// finish は、置き換えた後に行うことを、行う。ログインの制限を終わらせ(AUTH-21)、除いたログイン状態の口を終わらせて(ADR-0011)、
// プレゼンスの変化を届け、記録してから、再設定の完了の案内を送る処理を、切り離す。要求を中断することで、案内を止められないようにするためである(ADR-0013)。
func (u *CompleteReset) finish(ctx context.Context, op *operation, reset domain.ResetApplication, removed []domain.SessionID, lang domain.Language) {
	u.limiter.Clear(loginAttemptsKey(reset.Contact.String()))
	for _, session := range removed {
		terminateSession(ctx, u.store, u.blocks, u.delivery, op, reset.User, session)
	}
	op.record(outport.EventSecretReset)
	u.detached.Go(ctx, func(ctx context.Context) {
		if err := u.notifier.SendResetCompleted(ctx, op.at, reset.Contact, lang); err != nil {
			_ = op.fail("再設定の完了の案内を送れなかった", err)
		}
	})
}
