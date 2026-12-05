package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 案内を送る手順の、操作の名前である(ADR-043、ADR-021)。申し込みごとに、記録の通り道を作り、この名前で記録する。
const (
	sendSecretResetNoticeOperation   = "send secret reset notice"
	sendContactChangeNoticeOperation = "send contact change notice"
)

// NoticeDispatcher は、「案内を送る」ユースケースである(ADR-043)。受け付けを終えた申し込みについて、応答の後に、
// 資格を作り、申し込みを置き、案内を引き渡す。一定の間隔で呼ぶ adapter が呼ぶ。操作を行う利用者は、居ない。
type NoticeDispatcher struct {
	users       port.UserDirectory
	resets      port.SecretResetStore
	changes     port.ContactChangeStore
	pending     port.PendingNotices
	credentials port.CredentialSource
	notices     port.NoticeSender
	events      port.EventRecorder
}

// NewNoticeDispatcher は、NoticeDispatcher を作る。
func NewNoticeDispatcher(users port.UserDirectory, resets port.SecretResetStore, changes port.ContactChangeStore, pending port.PendingNotices, credentials port.CredentialSource, notices port.NoticeSender, events port.EventRecorder) *NoticeDispatcher {
	return &NoticeDispatcher{users: users, resets: resets, changes: changes, pending: pending, credentials: credentials, notices: notices, events: events}
}

// Dispatch は、預かっている申し込みが、なくなるまで、預かった順に、1件ずつ、案内を送る手順を行う(ADR-043)。
// 1件の失敗は、その申し込みの記録に残し、残りを続ける。手順は、その申し込みを、やり直さない(ADR-043)。
// ctx が取り消された場合は、そこで終える。戻り値は、持たない(失敗は、申し込みごとに記録済みである)。
func (d *NoticeDispatcher) Dispatch(ctx context.Context) {
	for ctx.Err() == nil {
		notice, found := d.pending.Take(ctx)
		if !found {
			return
		}
		switch notice.Kind {
		case domain.NoticeSecretReset:
			_ = d.dispatchSecretReset(ctx, notice)
		case domain.NoticeContactChange:
			_ = d.dispatchContactChange(ctx, notice)
		}
	}
}

// dispatchSecretReset は、再設定の申し込みの、案内を送る手順である。連絡先が、登録されている利用者のものであれば、
// 申し込みを置き(以前のものを、置き換える)、案内を引き渡す。そうでなければ、何もしない(記録もしない。受け付けた
// ことは、記録済みである)。
func (d *NoticeDispatcher) dispatchSecretReset(ctx context.Context, notice domain.PendingNotice) (err error) {
	a := begin(d.events, sendSecretResetNoticeOperation, notice.Source)
	defer a.finish(ctx, &err)

	credential, err := d.credentials.NewCredential()
	if err != nil {
		return err
	}
	expiresAt := notice.AcceptedAt.Add(domain.SecretResetLifetime)
	user, placed, err := d.resets.PlaceForContact(ctx, notice.Contact, credential, expiresAt)
	if err != nil || !placed {
		return err
	}
	a.identify(user)
	if err := d.notices.SendSecretResetNotice(ctx, notice.Contact, notice.Language, credential, expiresAt); err != nil {
		a.record(ctx, domain.EventSecretResetNoticeFailed)
		return err
	}
	return nil
}

// dispatchContactChange は、連絡先の変更の申し込みの、案内を送る手順である。申し込みを置き(以前のものを、
// 置き換える)、新しい連絡先が、登録済みでなければ、案内を引き渡す。申し込みを置くことは、登録済みかどうかを
// 確かめる前に行う(ADR-043)。
func (d *NoticeDispatcher) dispatchContactChange(ctx context.Context, notice domain.PendingNotice) (err error) {
	a := begin(d.events, sendContactChangeNoticeOperation, notice.Source)
	defer a.finish(ctx, &err)
	a.identify(notice.UserID)

	credential, err := d.credentials.NewCredential()
	if err != nil {
		return err
	}
	expiresAt := notice.AcceptedAt.Add(domain.ContactChangeLifetime)
	if err := d.changes.Put(ctx, notice.UserID, notice.Contact, credential, expiresAt); err != nil {
		return err
	}
	_, _, registered, err := d.users.FindByContact(ctx, notice.Contact)
	if err != nil || registered {
		// 登録済みであれば、案内を送らない(SC-D8)。
		return err
	}
	if err := d.notices.SendContactChangeNotice(ctx, notice.Contact, notice.Language, credential, expiresAt); err != nil {
		a.record(ctx, domain.EventContactChangeNoticeFailed)
		return err
	}
	return nil
}
