package usecase

import (
	"context"
	"io"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// resetLifetime は、再設定の申し込みの有効期限までの時間(AUTH-29)。
const resetLifetime = time.Hour

// 再設定の申し込みの、頻度の上限(AUTH-32)。
const (
	resetWindow       = time.Hour
	resetMaxBySource  = 20
	resetMaxByContact = 3
)

// ApplyReset は、再設定を申し込む(AUTH-28)。inport.ApplyReset を実装する。
type ApplyReset struct {
	accounts outport.Accounts
	notifier outport.Notifier
	limiter  outport.Limiter
	log      outport.EventLog
	detached *Detached
	now      func() time.Time
	random   io.Reader
	appURL   string
}

var _ inport.ApplyReset = (*ApplyReset)(nil)

// NewApplyReset は、ApplyReset を作る。now、random、appURL は、NewApplyRegistration と同じである。
func NewApplyReset(accounts outport.Accounts, notifier outport.Notifier, limiter outport.Limiter, log outport.EventLog, detached *Detached, now func() time.Time, random io.Reader, appURL string) *ApplyReset {
	return &ApplyReset{accounts: accounts, notifier: notifier, limiter: limiter, log: log, detached: detached, now: now, random: random, appURL: appURL}
}

// Execute は、連絡先の利用者が居る場合に、申し込みを保管し、再設定の案内を送る処理を、切り離す。
//
//   - 判定の順は、連絡先の形式(AUTH-31)、頻度の上限(AUTH-32)である。
//   - 利用者が居るかどうかは、結果に現れない。居る場合にだけ起きる失敗は、記録して、成功で戻る。居るかどうかに依らずに
//     起きる失敗(利用者を引けない)は、処理の失敗とする(AUTH-28)。
//   - 案内を送り終えるのを、待たない。待つと、応答までの時間から、利用者が居るかを、見分けられるためである(AC-9)。
//     申し込みの保管は、切り離さない。続けて申し込んだ場合に、保管の順が、入れ替わりうるためである(ADR-0013)。
func (u *ApplyReset) Execute(ctx context.Context, in inport.ApplyResetInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "apply_reset", at: now, source: in.Source}

	if in.Contact == nil {
		return reject(inport.ReasonInvalidInput)
	}
	contact, err := domain.NewContact(*in.Contact)
	if err != nil {
		return reject(inport.ReasonInvalidInput)
	}
	allowed := u.limiter.Allow(now,
		outport.Limit{Key: "reset:source:" + in.Source, Window: resetWindow, Max: resetMaxBySource},
		outport.Limit{Key: "reset:contact:" + domain.ContactDigest(contact.String()), Window: resetWindow, Max: resetMaxByContact},
	)
	if !allowed {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	user, _, found, err := u.accounts.FindByContact(ctx, contact)
	if err != nil {
		return op.fail("連絡先の利用者を引けなかった", err)
	}
	if !found {
		return nil
	}

	token, err := domain.NewToken(u.random)
	if err != nil {
		_ = op.fail("再設定のための資格を作れなかった", err)
		return nil
	}
	expiresAt := now.Add(resetLifetime)
	saved, err := u.accounts.SaveResetApplication(ctx, user.ID, contact, token.Hash(), expiresAt)
	if err != nil {
		_ = op.fail("再設定の申し込みを保管できなかった", err)
		return nil
	}
	if !saved {
		// 利用者を引いた後に、連絡先が、置き換えられた。利用者が居ない場合と、同じ結果にする(AUTH-51)。
		return nil
	}
	lang, link := domain.NoticeLanguage(in.Language), u.resetLink(token)
	u.detached.Go(ctx, func(ctx context.Context) {
		if err := u.notifier.SendReset(ctx, now, contact, lang, link, expiresAt); err != nil {
			_ = op.fail("再設定の案内を送れなかった", err)
		}
	})
	return nil
}

// resetLink は、再設定を続ける画面を開く行き先を作る。資格は、断片に置く。サーバーへの要求に、現れない(ADR-0012)。
func (u *ApplyReset) resetLink(token domain.Token) string {
	return u.appURL + "#reset=" + token.Reveal()
}
