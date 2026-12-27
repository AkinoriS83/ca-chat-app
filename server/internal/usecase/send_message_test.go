package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

func (f *fixture) sendMessage() inport.SendMessage {
	return NewSendMessage(f.users, f.store, f.delivery, f.clock)
}

// MSG-05、MSG-06: 相手を指定する形。保管の後に、会話の2人へ届ける(MSG-13)。
func TestSendMessageToPartner(t *testing.T) {
	f := newFixture(t)
	out, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("  こんにちは\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "Save", "Deliver")
	if f.store.savedPair != mustPair(t, alice, bob) {
		t.Fatalf("保管の、2人の組が違う")
	}
	draft := f.store.savedDraft
	if draft.Sender != alice || draft.SendID.String() != sendID1 || draft.Body.String() != "  こんにちは\n" {
		t.Fatalf("保管する内容が違う: %+v", draft)
	}
	wantRecipients(t, f.delivery.deliveredTo, alice, bob)
	// 完了と、配信には、保管が返したメッセージを使う。
	if want := toOutput(f.delivery.deliveredMsg); out != want {
		t.Fatalf("完了と、配信の内容が違う: got %+v, want %+v", out, want)
	}
	if out.ConversationID != convAliceBob || out.Position != 1 || out.Sender != "alice" || out.Body != "  こんにちは\n" {
		t.Fatalf("完了の内容が違う: %+v", out)
	}
}

// MSG-05: 会話を指定する形。会話を引き、参加者を確かめてから、その2人で保管する。
func TestSendMessageToConversation(t *testing.T) {
	f := newFixture(t)
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "carol", ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "Find", "Save", "Deliver")
	if f.store.savedPair != mustPair(t, bob, carol) {
		t.Fatalf("保管の、2人の組が違う")
	}
	if f.store.savedDraft.Sender != carol {
		t.Fatalf("送信者が違う: %q", f.store.savedDraft.Sender)
	}
	wantRecipients(t, f.delivery.deliveredTo, bob, carol)
}

// MSG-07: 時刻を、1度だけ取り、ミリ秒までにして、保管と、配信と、完了に、同じ値を配る。
func TestSendMessageTakesTimeOnce(t *testing.T) {
	f := newFixture(t)
	out, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.nowCalls != 1 {
		t.Fatalf("時刻を取った回数: got %d, want 1", f.nowCalls)
	}
	want := time.Date(2026, 12, 27, 12, 30, 45, 123000000, time.UTC)
	for name, got := range map[string]time.Time{
		"保管": f.store.savedDraft.SentAt, "配信": f.delivery.deliveredMsg.SentAt, "完了": out.SentAt,
	} {
		if !got.Equal(want) || got.Nanosecond() != want.Nanosecond() || got.Location() != time.UTC {
			t.Errorf("%sの日時: got %v, want %v", name, got, want)
		}
	}
}

// MSG-07: 時刻は、拒否する要求でも、手順の最初に取る(判定に、時間が掛かっても、受け付けた時点になる)。
func TestSendMessageTakesTimeBeforeChecks(t *testing.T) {
	f := newFixture(t)
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{Actor: "dave"})
	wantRejection(t, err, inport.ReasonUnknownUser)
	if f.nowCalls != 1 {
		t.Fatalf("時刻を取った回数: got %d, want 1", f.nowCalls)
	}
}

// MSG-08: 同じ送信として扱った場合は、届けずに、最初に保管したメッセージを返す。
func TestSendMessageDuplicate(t *testing.T) {
	f := newFixture(t)
	first := domain.Message{
		Conversation: domain.RestoreConversationID(convBobCarol),
		Position:     7,
		Sender:       bob,
		Body:         domain.RestoreBody("最初の本文"),
		SentAt:       time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	f.store.saveResult, f.store.saveCreated = &first, false

	// 会話、相手、本文が、先の要求と異なっていても、同じ送信として扱う。判定は、保管の操作が行う。
	out, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "bob", Partner: ptr("alice"), SendID: ptr(sendID1), Body: ptr("変えた本文"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "Save")
	if out != toOutput(first) {
		t.Fatalf("最初に保管したメッセージを、返していない: %+v", out)
	}
}

// CMN-07、MSG-13: 保管に失敗した場合は、届けずに、処理の失敗を返す。
func TestSendMessageSaveFailure(t *testing.T) {
	f := newFixture(t)
	f.store.saveErr = errInjected
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a"),
	})
	wantFailure(t, err)
	wantEvents(t, f.events, "Save")
}

// CMN-07: 会話を引けなかった場合も、処理の失敗を返す。
func TestSendMessageFindFailure(t *testing.T) {
	f := newFixture(t)
	f.store.findErr = errInjected
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Actor: "alice", ConversationID: ptr(convAliceBob), SendID: ptr(sendID1), Body: ptr("a"),
	})
	wantFailure(t, err)
	wantEvents(t, f.events, "Find")
}

// MSG-09〜12、AUTH-03 と、判定の順序。拒否した要求は、保管も、配信も、しない。
func TestSendMessageRejections(t *testing.T) {
	tooLong := strings.Repeat("a", 2001)
	tests := []struct {
		name   string
		in     inport.SendMessageInput
		reason inport.Reason
		events []string
	}{
		// AUTH-03
		{"AUTH-03 名乗りがない", inport.SendMessageInput{Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonUnknownUser, nil},
		{"AUTH-03 当たらない利用者", inport.SendMessageInput{Actor: "dave", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonUnknownUser, nil},
		{"AUTH-03 は、MSG-09 より先", inport.SendMessageInput{Actor: "dave", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("")}, inport.ReasonUnknownUser, nil},
		{"AUTH-03 は、MSG-10 より先", inport.SendMessageInput{Actor: "dave"}, inport.ReasonUnknownUser, nil},
		// MSG-09
		{"MSG-09 使えない文字(MSG-01)", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a\xff")}, inport.ReasonBodyInvalidChar, nil},
		{"MSG-09 長すぎる(MSG-02)", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr(tooLong)}, inport.ReasonBodyTooLong, nil},
		{"MSG-09 使えない文字(MSG-03)", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a\rb")}, inport.ReasonBodyInvalidChar, nil},
		{"MSG-09 空(MSG-04)。長さが 0 の本文は、MSG-10 ではない", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("")}, inport.ReasonBodyEmpty, nil},
		{"MSG-09 は、MSG-10 より先", inport.SendMessageInput{Actor: "alice", Body: ptr(" ")}, inport.ReasonBodyEmpty, nil},
		// MSG-10
		{"MSG-10 会話と相手の、両方", inport.SendMessageInput{Actor: "alice", ConversationID: ptr(convAliceBob), Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 会話も相手も、ない", inport.SendMessageInput{Actor: "alice", SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 本文がない", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(sendID1)}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子がない", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子の形式が正しくない", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子が大文字", inport.SendMessageInput{Actor: "alice", Partner: ptr("bob"), SendID: ptr(strings.ToUpper(sendID1)), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-11 より先", inport.SendMessageInput{Actor: "alice", Partner: ptr("alice"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-12 より先(会話)", inport.SendMessageInput{Actor: "alice", ConversationID: ptr(convUnknown), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-12 より先(相手)", inport.SendMessageInput{Actor: "alice", Partner: ptr("dave"), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		// MSG-11
		{"MSG-11 相手が、自分自身", inport.SendMessageInput{Actor: "alice", Partner: ptr("alice"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonPartnerIsSelf, nil},
		// MSG-12
		{"MSG-12 当たらない相手", inport.SendMessageInput{Actor: "alice", Partner: ptr("dave"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 空の相手", inport.SendMessageInput{Actor: "alice", Partner: ptr(""), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 存在しない会話", inport.SendMessageInput{Actor: "alice", ConversationID: ptr(convUnknown), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-12 参加していない会話", inport.SendMessageInput{Actor: "alice", ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-12 会話の識別子の形式が正しくない", inport.SendMessageInput{Actor: "alice", ConversationID: ptr("1"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 空の、会話の識別子", inport.SendMessageInput{Actor: "alice", ConversationID: ptr(""), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.sendMessage().Execute(context.Background(), tt.in)
			wantRejection(t, err, tt.reason)
			wantEvents(t, f.events, tt.events...)
		})
	}
}

// CNV-06、MSG-12: 見つからないことを示す拒否は、どの場合も、同じ値である(内容から区別できない)。
func TestSendMessageNotFoundIsIndistinguishable(t *testing.T) {
	var errs []error
	for _, in := range []inport.SendMessageInput{
		{Actor: "alice", ConversationID: ptr(convUnknown), SendID: ptr(sendID1), Body: ptr("a")},
		{Actor: "alice", ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a")},
		{Actor: "alice", ConversationID: ptr("1"), SendID: ptr(sendID1), Body: ptr("a")},
		{Actor: "alice", Partner: ptr("dave"), SendID: ptr(sendID1), Body: ptr("a")},
	} {
		f := newFixture(t)
		_, err := f.sendMessage().Execute(context.Background(), in)
		errs = append(errs, err)
	}
	for _, err := range errs[1:] {
		if err != errs[0] || err.Error() != errs[0].Error() {
			t.Fatalf("拒否を、区別できる: %#v と %#v", errs[0], err)
		}
	}
}

func wantRecipients(t *testing.T, got []domain.UserID, want ...domain.UserID) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("宛先が違う: got %v, want %v", got, want)
	}
	seen := map[domain.UserID]bool{}
	for _, user := range got {
		seen[user] = true
	}
	for _, user := range want {
		if !seen[user] {
			t.Fatalf("宛先が違う: got %v, want %v", got, want)
		}
	}
}
