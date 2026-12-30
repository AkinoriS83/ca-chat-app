package usecase

import (
	"context"
	"io"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// contactChangeLifetime は、連絡先の変更の申し込みの有効期限までの時間(AUTH-50)。
const contactChangeLifetime = time.Hour

// 連絡先の変更の申し込みの、頻度の上限(AUTH-55)。
const (
	contactChangeWindow       = time.Hour
	contactChangeMaxByUser    = 20
	contactChangeMaxByContact = 3
)

// ApplyContactChange は、連絡先の変更を申し込む(AUTH-49)。inport.ApplyContactChange を実装する。
type ApplyContactChange struct {
	accounts outport.Accounts
	sessions outport.Sessions
	hasher   outport.SecretHasher
	notifier outport.Notifier
	limiter  outport.Limiter
	log      outport.EventLog
	detached *Detached
	now      func() time.Time
	random   io.Reader
	appURL   string
}

var _ inport.ApplyContactChange = (*ApplyContactChange)(nil)

// NewApplyContactChange は、ApplyContactChange を作る。now、random、appURL は、NewApplyRegistration と同じである。
func NewApplyContactChange(accounts outport.Accounts, sessions outport.Sessions, hasher outport.SecretHasher, notifier outport.Notifier, limiter outport.Limiter, log outport.EventLog, detached *Detached, now func() time.Time, random io.Reader, appURL string) *ApplyContactChange {
	return &ApplyContactChange{accounts: accounts, sessions: sessions, hasher: hasher, notifier: notifier, limiter: limiter, log: log, detached: detached, now: now, random: random, appURL: appURL}
}

// Execute は、現在の秘密を照合し、新しい連絡先が、利用者の連絡先でない場合に、申し込みを保管して、案内を送る処理を、切り離す。
//
//   - 判定の順は、ログイン状態(AUTH-03)、新しい連絡先と、現在の秘密の有無(AUTH-52)、連続した失敗の制限(AUTH-53)、
//     照合(AUTH-54)、頻度の上限(AUTH-55)である。新しい連絡先の理由は、現在の秘密がない場合にも、示す。
//   - 照合の前に、試行を、1回数え、照合に成功した時点で、0 に戻す。頻度の上限で拒否する要求も、照合には、成功している。
//   - 新しい連絡先が、利用者の連絡先であるかどうかは、結果にも、記録にも、現れない。どちらの場合も、以前の申し込みは、
//     使えなくなる。案内を送る場合にだけ起きる失敗は、記録して、成功で戻る(AUTH-49)。
//   - 案内を送り終えるのを、待たない。理由は、ApplyReset と同じである(AC-9、ADR-0013)。
func (u *ApplyContactChange) Execute(ctx context.Context, in inport.ApplyContactChangeInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "apply_contact_change", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return err
	}
	contact, err := domain.NewContact(valueOrEmpty(in.Contact))
	if err != nil {
		return reject(inport.ReasonContactInvalid)
	}
	if in.Current == nil {
		return reject(inport.ReasonInvalidInput)
	}

	attempts := currentSecretAttempts(op.actor)
	if !u.limiter.CountAttempt(now, attempts) {
		op.record(outport.EventContactChangeBlocked)
		return reject(inport.ReasonChangeBlocked)
	}
	current, found, err := u.accounts.FindSecretByID(ctx, op.actor)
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
		op.record(outport.EventContactChangeFailed)
		return reject(inport.ReasonCurrentSecretWrong)
	}
	u.limiter.Clear(attempts.Key)

	allowed := u.limiter.Allow(now,
		outport.Limit{Key: "contact_change:user:" + string(op.actor), Window: contactChangeWindow, Max: contactChangeMaxByUser},
		outport.Limit{Key: "contact_change:contact:" + domain.ContactDigest(contact.String()), Window: contactChangeWindow, Max: contactChangeMaxByContact},
	)
	if !allowed {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	_, _, taken, err := u.accounts.FindByContact(ctx, contact)
	if err != nil {
		return op.fail("連絡先の利用者を引けなかった", err)
	}
	send := !taken
	var token domain.Token
	if send {
		if token, err = domain.NewToken(u.random); err != nil {
			// 案内を送らない場合の手順に、合流する。以前の資格を、使えるまま残さないためである。
			_ = op.fail("変更のための資格を作れなかった", err)
			send = false
		}
	}
	if !send {
		if err := u.accounts.DeleteContactChange(ctx, op.actor); err != nil {
			return op.fail("以前の、連絡先の変更の申し込みを除けなかった", err)
		}
		op.record(outport.EventContactChangeApplied)
		return nil
	}
	expiresAt := now.Add(contactChangeLifetime)
	if err := u.accounts.SaveContactChange(ctx, op.actor, contact, token.Hash(), expiresAt); err != nil {
		return op.fail("連絡先の変更の申し込みを保管できなかった", err)
	}
	op.record(outport.EventContactChangeApplied)
	lang, link := domain.NoticeLanguage(in.Language), u.contactChangeLink(token)
	u.detached.Go(ctx, func(ctx context.Context) {
		if err := u.notifier.SendContactChange(ctx, now, contact, lang, link, expiresAt); err != nil {
			_ = op.fail("連絡先の変更の案内を送れなかった", err)
		}
	})
	return nil
}

// contactChangeLink は、確認を完了する画面を開く行き先を作る。資格は、断片に置く。サーバーへの要求に、現れない(ADR-0012)。
func (u *ApplyContactChange) contactChangeLink(token domain.Token) string {
	return u.appURL + "#contact=" + token.Reveal()
}
