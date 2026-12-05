package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ContactChangeRequester は、「連絡先の変更を申し込む」ユースケースである(UC-06 基本フロー 1〜4、A1、A2、E1、E3)。
// 受け付けだけを行う。新しい連絡先から、利用者を調べない(ADR-043)。
type ContactChangeRequester struct {
	gate    *SessionGate
	reauth  *Reauthenticator
	changes port.ContactChangeStore
	pending port.PendingNotices
	limiter port.AttemptLimiter
	rules   domain.LimitRules
	clock   port.Clock
	events  port.EventRecorder
}

// NewContactChangeRequester は、ContactChangeRequester を作る。
func NewContactChangeRequester(gate *SessionGate, reauth *Reauthenticator, changes port.ContactChangeStore, pending port.PendingNotices, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *ContactChangeRequester {
	return &ContactChangeRequester{gate: gate, reauth: reauth, changes: changes, pending: pending, limiter: limiter, rules: rules, clock: clock, events: events}
}

// Request は、現在の秘密を確かめ直してから、連絡先の変更の申し込みを受け付ける。以前の申し込みを消し、案内を待つ
// 申し込みとして預ける。応答は、新しい連絡先が登録済みかどうか、案内を送ったかどうか、引き渡せたかどうかに
// 依らない(SC-D2)。拒否は、ログイン状態、形式、仕様「連絡先を変更する」の表の順に判定する。
func (r *ContactChangeRequester) Request(ctx context.Context, in RequestContactChangeInput) (err error) {
	a := begin(r.events, "request contact change", in.Source)
	defer a.finish(ctx, &err)

	_, user, err := r.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return err
	}
	if in.Malformed {
		return rejected(InvalidInput)
	}
	// 照合の失敗の応答は、新しい連絡先の内容に依らない(仕様「確かめ直し」)。確かめ直しを、先に行う。
	account, err := r.reauth.reauthenticate(ctx, a, user.ID, in.CurrentSecret)
	if err != nil {
		return err
	}
	contact, err := domain.NewContact(in.Contact)
	if err != nil {
		return rejectedFields(FieldContact)
	}
	if contact == account.Contact {
		return rejected(ContactUnchanged)
	}
	now := r.clock.Now()
	exceeded, admitted, err := r.limiter.Admit(ctx, now, r.rules.ContactChangeRequestByUser(user.ID), r.rules.ContactChangeRequestByContact(contact))
	if err != nil {
		return err
	}
	if !admitted {
		a.limitExceeded(ctx, exceeded)
		return rejected(RateLimited)
	}
	a.record(ctx, domain.EventContactChangeRequested)

	// 以前の申し込みを消してから、預ける。預けられなかった場合、以前の申し込みは、消えたままである。
	// 逆の順では、消すことに失敗した場合に、完了できなかったことを示した後に、案内が届く(ADR-043 の表の順)。
	if err := r.changes.Discard(ctx, user.ID); err != nil {
		return err
	}
	language := domain.ParseDisplayLanguage(in.DisplayLanguage)
	if !r.pending.Hold(ctx, domain.PendingNotice{Kind: domain.NoticeContactChange, Contact: contact, UserID: user.ID, Language: language, AcceptedAt: now, Source: in.Source}) {
		return errNoticeQueueFull
	}
	return nil
}

// ContactChangeCompleter は、「連絡先の変更を完了する」ユースケースである(UC-06 基本フロー 5〜6、E2)。
// 上限は、設けない(SC-D9)。
type ContactChangeCompleter struct {
	gate   *SessionGate
	tx     port.Transactor
	clock  port.Clock
	events port.EventRecorder
}

// NewContactChangeCompleter は、ContactChangeCompleter を作る。
func NewContactChangeCompleter(gate *SessionGate, tx port.Transactor, clock port.Clock, events port.EventRecorder) *ContactChangeCompleter {
	return &ContactChangeCompleter{gate: gate, tx: tx, clock: clock, events: events}
}

// errChangeConsumed は、トランザクションの中で、当たる変更の申し込みが、なかったことを示す。
var errChangeConsumed = errors.New("usecase: contact change not found")

// Complete は、変更の資格を確かめて、連絡先を置き換える。申し込んだ利用者としてログインしている場合に限る(SC-D7)。
// その利用者の、再設定の申し込みを消す(SC-21)。ログイン状態は、変えない。
func (c *ContactChangeCompleter) Complete(ctx context.Context, in CompleteContactChangeInput) (err error) {
	a := begin(c.events, "complete contact change", in.Source)
	defer a.finish(ctx, &err)

	session, user, err := c.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return err
	}
	if in.Malformed {
		return rejected(InvalidInput)
	}

	now := c.clock.Now()
	err = c.tx.InAccountTransaction(ctx, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.SerializeReplacements(ctx, user.ID); err != nil {
			return err
		}
		valid, err := w.ConfirmSession(ctx, session.ID, now)
		if err != nil {
			return err
		}
		if !valid {
			return errSessionGone
		}
		// 資格と、操作する利用者の、両方が一致する申し込みだけを、使用済みにする。
		change, found, err := w.ConsumeContactChange(ctx, in.Credential, user.ID, now)
		if err != nil {
			return err
		}
		if !found {
			return errChangeConsumed
		}
		if err := w.ReplaceContact(ctx, user.ID, change.NewContact); err != nil {
			return err
		}
		return w.DiscardSecretResets(ctx, user.ID)
	})
	switch {
	case errors.Is(err, errSessionGone):
		a.record(ctx, domain.EventAuthenticationRejected)
		return rejected(Unauthenticated)
	case errors.Is(err, errChangeConsumed), errors.Is(err, port.ErrContactTaken):
		// 登録済みの連絡先では、取り消されるため、申し込みは、使用済みにならない(ADR-044)。
		return rejected(InvalidContactChangeCredential)
	case err != nil:
		return err
	}

	a.record(ctx, domain.EventContactChanged)
	return nil
}
