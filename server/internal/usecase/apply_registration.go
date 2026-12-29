package usecase

import (
	"context"
	"io"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// applicationLifetime は、申し込みの有効期限までの時間(AUTH-10)。
const applicationLifetime = 24 * time.Hour

// 登録の申し込みの、頻度の上限(AUTH-13)。
const (
	applyWindow       = time.Hour
	applyMaxBySource  = 20
	applyMaxByContact = 3
)

// ApplyRegistration は、登録を申し込む(AUTH-08)。inport.ApplyRegistration を実装する。
type ApplyRegistration struct {
	accounts outport.Accounts
	notifier outport.Notifier
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
	random   io.Reader
	appURL   string
}

var _ inport.ApplyRegistration = (*ApplyRegistration)(nil)

// NewApplyRegistration は、ApplyRegistration を作る。
//
// now は、現在の時刻を返す関数、random は、暗号に使える乱数の、読み取り元である。
// appURL は、アプリを開くアドレスであり、案内の行き先の先頭になる。断片と、問い合わせを、含まない。
func NewApplyRegistration(accounts outport.Accounts, notifier outport.Notifier, limiter outport.Limiter, log outport.EventLog, now func() time.Time, random io.Reader, appURL string) *ApplyRegistration {
	return &ApplyRegistration{accounts: accounts, notifier: notifier, limiter: limiter, log: log, now: now, random: random, appURL: appURL}
}

// Execute は、連絡先へ、案内を送り終えてから、戻る。
//
//   - 判定の順は、連絡先の形式(AUTH-12)、頻度の上限(AUTH-13)である。
//   - 連絡先が、登録済みであるかどうかは、結果に現れない。送る案内だけが、異なる(AUTH-08、AUTH-09)。
//   - 案内の言語は、添えられた表示言語から決める。添えられた値は、拒否の理由にせず、記録にも、エラーの文面にも、渡さない(LNG-07)。
//   - 申し込みは、案内を送る前に保管する。案内を送れなかった場合も、残る(以前の案内は、使えなくなっている)。
func (u *ApplyRegistration) Execute(ctx context.Context, in inport.ApplyRegistrationInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "apply_registration", at: now, source: in.Source}

	if in.Contact == nil {
		return reject(inport.ReasonInvalidInput)
	}
	contact, err := domain.NewContact(*in.Contact)
	if err != nil {
		return reject(inport.ReasonInvalidInput)
	}
	allowed := u.limiter.Allow(now,
		outport.Limit{Key: "apply:source:" + in.Source, Window: applyWindow, Max: applyMaxBySource},
		outport.Limit{Key: "apply:contact:" + domain.ContactDigest(contact.String()), Window: applyWindow, Max: applyMaxByContact},
	)
	if !allowed {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	lang := domain.NoticeLanguage(in.Language)
	_, _, registered, err := u.accounts.FindByContact(ctx, contact)
	if err != nil {
		return op.fail("連絡先の利用者を引けなかった", err)
	}
	if registered {
		if err := u.notifier.SendAlreadyRegistered(ctx, now, contact, lang); err != nil {
			return op.fail("登録済みの案内を送れなかった", err)
		}
		return nil
	}

	token, err := domain.NewToken(u.random)
	if err != nil {
		return op.fail("確認のための資格を作れなかった", err)
	}
	expiresAt := now.Add(applicationLifetime)
	if err := u.accounts.SaveApplication(ctx, contact, token.Hash(), expiresAt); err != nil {
		return op.fail("申し込みを保管できなかった", err)
	}
	if err := u.notifier.SendConfirmation(ctx, now, contact, lang, u.confirmationLink(token), expiresAt); err != nil {
		return op.fail("確認の案内を送れなかった", err)
	}
	return nil
}

// confirmationLink は、登録を続ける画面を開く行き先を作る。資格は、断片に置く。サーバーへの要求に、現れない(ADR-0012)。
func (u *ApplyRegistration) confirmationLink(token domain.Token) string {
	return u.appURL + "#confirm=" + token.Reveal()
}
