package usecase

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

func pendingReset(contact string, language domain.DisplayLanguage) domain.PendingNotice {
	return domain.PendingNotice{Kind: domain.NoticeSecretReset, Contact: domain.RestoreContact(contact), Language: language, AcceptedAt: testNow, Source: source}
}

func pendingChange(user domain.UserID, contact string) domain.PendingNotice {
	return domain.PendingNotice{Kind: domain.NoticeContactChange, Contact: domain.RestoreContact(contact), UserID: user, Language: domain.DisplayLanguageJapanese, AcceptedAt: testNow, Source: source}
}

// SC-01、SC-02、SC-26: 再設定の案内を送る手順。登録されている連絡先では、受け付けた時刻から1時間の申し込みを置き、
// 案内を、申し込みの言語で送る。登録されていない連絡先では、何もしない(記録もしない)。
func TestDispatch_SecretReset(t *testing.T) {
	w := newWorld()
	w.pending.held = []domain.PendingNotice{
		pendingReset(aliceContact, domain.DisplayLanguageEnglish),
		pendingReset("nobody@example.com", domain.DisplayLanguageJapanese),
	}

	w.noticeDispatcher().Dispatch(context.Background())

	expiresAt := testNow.Add(domain.SecretResetLifetime)
	if r := w.resets.byUser[alice.ID]; r.credential != "credential-1" || !r.expiresAt.Equal(expiresAt) {
		t.Fatalf("置いた申し込みが違う: %+v", r)
	}
	if len(w.resets.byUser) != 1 || w.resets.placed != 2 {
		t.Fatalf("申し込みの数が違う: %d", len(w.resets.byUser))
	}
	want := fakeNotice{kind: domain.NoticeSecretReset, to: aliceContact, language: domain.DisplayLanguageEnglish, credential: "credential-1", expiresAt: expiresAt}
	if len(w.notices.sent) != 1 || w.notices.sent[0] != want {
		t.Fatalf("送った案内が違う: %+v", w.notices.sent)
	}
	requireEvents(t, w.events)
	if len(w.pending.held) != 0 {
		t.Fatal("預かった申し込みが、残った")
	}
}

// SC-03、SC-28、ADR-043: 案内を引き渡せなかった場合は、種類ごとの出来事と、完了できなかったことを、申し込みの
// 送信元と、利用者とともに、操作の名前で記録する。1件の失敗で止めず、残りを続ける。
func TestDispatch_NoticeFailureIsRecordedAndContinues(t *testing.T) {
	w := newWorld()
	w.notices.err = errBoom
	w.pending.held = []domain.PendingNotice{
		pendingReset(aliceContact, domain.DisplayLanguageJapanese),
		pendingChange(bob.ID, "bob-new@example.com"),
	}

	w.noticeDispatcher().Dispatch(context.Background())

	requireEvents(t, w.events,
		domain.EventSecretResetNoticeFailed, domain.EventOperationFailed,
		domain.EventContactChangeNoticeFailed, domain.EventOperationFailed)
	e := w.events.events
	if e[0].UserID != alice.ID || e[0].Source != source || e[1].Operation != "send secret reset notice" || e[1].Error != errBoom.Error() || e[1].UserID != alice.ID {
		t.Fatalf("再設定の記録が違う: %+v, %+v", e[0], e[1])
	}
	if e[2].UserID != bob.ID || e[3].Operation != "send contact change notice" || e[3].Source != source {
		t.Fatalf("連絡先の変更の記録が違う: %+v, %+v", e[2], e[3])
	}
	// 申し込みは、置かれたままである(以前の申し込みは、使えない。SC-03)。
	if _, found := w.changes.byUser[bob.ID]; !found {
		t.Fatal("変更の申し込みが、置かれていない")
	}
}

// ADR-043 の Consequences: 保管先の失敗は、完了できなかったこととして記録する。再設定の申し込みを置けなかった場合、利用者は、
// 特定できていない。
func TestDispatch_StoreFailure(t *testing.T) {
	w := newWorld()
	w.resets.placeErr = errBoom
	w.changes.putErr = errBoom
	w.pending.held = []domain.PendingNotice{pendingReset(aliceContact, domain.DisplayLanguageJapanese), pendingChange(bob.ID, "new@example.com")}

	w.noticeDispatcher().Dispatch(context.Background())

	requireEvents(t, w.events, domain.EventOperationFailed, domain.EventOperationFailed)
	if e := w.events.events[0]; e.UserID != "" || e.Operation != "send secret reset notice" {
		t.Fatalf("記録が違う: %+v", e)
	}
	if e := w.events.events[1]; e.UserID != bob.ID || e.Operation != "send contact change notice" {
		t.Fatalf("記録が違う: %+v", e)
	}
	if len(w.notices.sent) != 0 {
		t.Fatal("案内を送った")
	}
}

// SC-15、SC-17、SC-D8: 連絡先の変更の案内を送る手順。申し込みを置いてから、新しい連絡先が登録済みかを確かめ、
// 登録済みでなければ、案内を送る。登録済みであれば、送らない(申し込みは、置かれる)。
func TestDispatch_ContactChange(t *testing.T) {
	w := newWorld()
	w.pending.held = []domain.PendingNotice{
		pendingChange(alice.ID, "alice-new@example.com"),
		pendingChange(carol.ID, bobContact),
	}

	w.noticeDispatcher().Dispatch(context.Background())

	expiresAt := testNow.Add(domain.ContactChangeLifetime)
	if c := w.changes.byUser[alice.ID]; c.newContact != "alice-new@example.com" || c.credential != "credential-1" || !c.expiresAt.Equal(expiresAt) {
		t.Fatalf("置いた申し込みが違う: %+v", c)
	}
	if c := w.changes.byUser[carol.ID]; c.newContact != bobContact {
		t.Fatalf("登録済みの連絡先で、申し込みが置かれていない: %+v", c)
	}
	want := fakeNotice{kind: domain.NoticeContactChange, to: "alice-new@example.com", language: domain.DisplayLanguageJapanese, credential: "credential-1", expiresAt: expiresAt}
	if len(w.notices.sent) != 1 || w.notices.sent[0] != want {
		t.Fatalf("送った案内が違う: %+v", w.notices.sent)
	}
	requireEvents(t, w.events)
}

// ADR-043: ctx が取り消された場合は、そこで終える。
func TestDispatch_StopsWhenCanceled(t *testing.T) {
	w := newWorld()
	w.pending.held = []domain.PendingNotice{pendingReset(aliceContact, domain.DisplayLanguageJapanese)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	w.noticeDispatcher().Dispatch(ctx)

	if len(w.pending.held) != 1 || len(w.notices.sent) != 0 {
		t.Fatal("取り消された後に、行った")
	}
}
