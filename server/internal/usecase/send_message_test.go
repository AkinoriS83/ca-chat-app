package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) sendMessage() *SendMessage {
	return NewSendMessage(f.sessions, f.accounts, f.store, f.blocks, f.limiter, f.delivery, f.log, f.clock)
}

// MSG-05、MSG-06: 相手を指定する形。保管の後に、会話の2人へ届ける(MSG-13)。
func TestSendMessageToPartner(t *testing.T) {
	f := newFixture(t)
	out, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("  こんにちは\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "FindByHandle", "Directions", "Save", "Deliver")
	if f.store.savedPair != mustPair(t, alice, bob) {
		t.Fatalf("保管の、2人の組が違う")
	}
	draft := f.store.savedDraft
	if draft.Sender != alice || draft.SendID.String() != sendID1 || draft.Body.String() != "  こんにちは\n" {
		t.Fatalf("保管する内容が違う: %+v", draft)
	}
	wantRecipients(t, f.delivery.deliveredTo, alice, bob)
	// MSG-13: 届ける内容に、会話の参加者が入る。
	if want := (domain.Conversation{ID: domain.RestoreConversationID(convAliceBob), Pair: mustPair(t, alice, bob)}); f.delivery.deliveredConv != want {
		t.Fatalf("届ける会話が違う: %+v", f.delivery.deliveredConv)
	}
	// 完了と、配信には、保管が返したメッセージを使う。
	if want := toOutput(f.delivery.deliveredMsg); out != want {
		t.Fatalf("完了と、配信の内容が違う: got %+v, want %+v", out, want)
	}
	if out.ConversationID != convAliceBob || out.Position != 1 || out.Sender != string(alice) || out.Body != "  こんにちは\n" {
		t.Fatalf("完了の内容が違う: %+v", out)
	}
}

// MSG-06、AUTH-43: 相手が、識別名を変えた後は、以前の識別名でも、別の利用者が使い始めた識別名でも、届かない。
func TestSendMessageAfterHandleChanged(t *testing.T) {
	f := newFixture(t)
	send := func(handle string) error {
		_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
			Caller: as(alice), Partner: ptr(handle), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a"),
		})
		return err
	}
	if _, err := f.editProfile(as(bob), ptr("bob_new"), nil); err != nil {
		t.Fatal(err)
	}
	wantRejection(t, send("bob"), inport.ReasonNotFound)
	if _, err := f.editProfile(as(carol), ptr("bob"), nil); err != nil {
		t.Fatal(err)
	}
	wantRejection(t, send("bob"), inport.ReasonNotFound)
	if f.delivery.deliveredTo != nil {
		t.Errorf("届けた: %v", f.delivery.deliveredTo)
	}
	if err := send("bob_new"); err != nil {
		t.Fatal(err)
	}
	wantRecipients(t, f.delivery.deliveredTo, alice, bob)
}

// MSG-05: 会話を指定する形。会話を引き、参加者を確かめてから、その2人で保管する。
func TestSendMessageToConversation(t *testing.T) {
	f := newFixture(t)
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Caller: as(carol), ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "Find", "Directions", "Save", "Deliver")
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
		Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a"),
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
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{})
	wantRejection(t, err, inport.ReasonLoginRequired)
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
		Caller: as(bob), Partner: ptr("alice"), PartnerID: ptr(string(alice)), SendID: ptr(sendID1), Body: ptr("変えた本文"),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "FindByHandle", "Directions", "Save")
	if out != toOutput(first) {
		t.Fatalf("最初に保管したメッセージを、返していない: %+v", out)
	}
}

// CMN-07、MSG-13: 保管に失敗した場合は、届けずに、処理の失敗を返す。
func TestSendMessageSaveFailure(t *testing.T) {
	f := newFixture(t)
	f.store.saveErr = errInjected
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a"),
	})
	wantFailure(t, err)
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "send_message", Source: testSource, Actor: alice})
	wantEvents(t, f.events, "FindSession", "FindByHandle", "Directions", "Save")
}

// CMN-07: 会話を引けなかった場合も、処理の失敗を返す。
func TestSendMessageFindFailure(t *testing.T) {
	f := newFixture(t)
	f.store.findErr = errInjected
	_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{
		Caller: as(alice), ConversationID: ptr(convAliceBob), SendID: ptr(sendID1), Body: ptr("a"),
	})
	wantFailure(t, err)
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "send_message", Source: testSource, Actor: alice})
	wantEvents(t, f.events, "FindSession", "Find")
}

// MSG-09〜12 と、判定の順序。拒否した要求は、保管も、配信も、しない。参加関係による拒否だけを、記録する(CMN-12)。
func TestSendMessageRejections(t *testing.T) {
	tooLong := strings.Repeat("a", 2001)
	tests := []struct {
		name   string
		in     inport.SendMessageInput
		reason inport.Reason
		events []string
	}{
		// MSG-09
		{"MSG-09 使えない文字(MSG-01)", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a\xff")}, inport.ReasonBodyInvalidChar, nil},
		{"MSG-09 長すぎる(MSG-02)", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr(tooLong)}, inport.ReasonBodyTooLong, nil},
		{"MSG-09 使えない文字(MSG-03)", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a\rb")}, inport.ReasonBodyInvalidChar, nil},
		{"MSG-09 空(MSG-04)。長さが 0 の本文は、MSG-10 ではない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("")}, inport.ReasonBodyEmpty, nil},
		{"MSG-09 は、MSG-10 より先", inport.SendMessageInput{Caller: as(alice), Body: ptr(" ")}, inport.ReasonBodyEmpty, nil},
		// MSG-10
		{"MSG-10 会話と相手の、両方", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convAliceBob), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 会話も相手も、ない", inport.SendMessageInput{Caller: as(alice), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 相手の識別名がない", inport.SendMessageInput{Caller: as(alice), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 相手を識別する値がない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 会話と、相手の識別名", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convAliceBob), Partner: ptr("bob"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 会話と、相手を識別する値", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convAliceBob), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 本文がない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1)}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子がない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子の形式が正しくない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 送信の識別子が大文字", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(bob)), SendID: ptr(strings.ToUpper(sendID1)), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-11 より先", inport.SendMessageInput{Caller: as(alice), Partner: ptr("alice"), PartnerID: ptr(string(alice)), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-12 より先(会話)", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convUnknown), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		{"MSG-10 は、MSG-12 より先(相手)", inport.SendMessageInput{Caller: as(alice), Partner: ptr("dave"), PartnerID: ptr("id-dave"), SendID: ptr("1"), Body: ptr("a")}, inport.ReasonInvalidInput, nil},
		// MSG-11
		{"MSG-11 相手が、自分自身", inport.SendMessageInput{Caller: as(alice), Partner: ptr("alice"), PartnerID: ptr(string(alice)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonPartnerIsSelf, []string{"FindByHandle"}},
		// MSG-12
		{"MSG-12 当たらない相手", inport.SendMessageInput{Caller: as(alice), Partner: ptr("dave"), PartnerID: ptr("id-dave"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"FindByHandle"}},
		{"MSG-12 識別名の利用者が、指定した値の利用者でない", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(carol)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"FindByHandle"}},
		{"MSG-12 識別名だけが、自分自身", inport.SendMessageInput{Caller: as(alice), Partner: ptr("alice"), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"FindByHandle"}},
		{"MSG-12 値だけが、自分自身", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(alice)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"FindByHandle"}},
		{"MSG-12 空の、相手を識別する値", inport.SendMessageInput{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(""), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"FindByHandle"}},
		{"MSG-12 相手を、利用者を識別する値で指定", inport.SendMessageInput{Caller: as(alice), Partner: ptr(string(bob)), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 空の相手", inport.SendMessageInput{Caller: as(alice), Partner: ptr(""), PartnerID: ptr(string(bob)), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 存在しない会話", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convUnknown), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-12 参加していない会話", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-12 会話の識別子の形式が正しくない", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr("1"), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
		{"MSG-12 空の、会話の識別子", inport.SendMessageInput{Caller: as(alice), ConversationID: ptr(""), SendID: ptr(sendID1), Body: ptr("a")}, inport.ReasonNotFound, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.sendMessage().Execute(context.Background(), tt.in)
			wantRejection(t, err, tt.reason)
			wantEvents(t, f.events, append([]string{"FindSession"}, tt.events...)...)
			if tt.reason == inport.ReasonNotFound && tt.in.ConversationID != nil {
				wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventConversationDenied, Operation: "send_message", Source: testSource, Actor: alice})
			} else {
				wantRecorded(t, f.log)
			}
		})
	}
}

// MSG-12、MSG-22、MSG-23、CMN-12: 2つの形と、ブロックの向きの、組み合わせごとの拒否。どれも、記録し、保管も、配信もしない。
// 双方がブロックしている場合は、相手を指定する形では、MSG-12 を、会話の識別子を指定する形では、MSG-22 を、先に判定する。
func TestSendMessageBlocked(t *testing.T) {
	blocking, blockedBy := [2]domain.UserID{alice, bob}, [2]domain.UserID{bob, alice}
	byPartner, byConversation := toPartner(alice, bob), toConversation(alice, convAliceBob)
	for name, tt := range map[string]struct {
		in     inport.SendMessageInput
		blocks [][2]domain.UserID
		reason inport.Reason
	}{
		"相手の形、相手を、ブロックしている": {byPartner, [][2]domain.UserID{blocking}, inport.ReasonBlocking},
		"相手の形、相手が、ブロックしている": {byPartner, [][2]domain.UserID{blockedBy}, inport.ReasonNotFound},
		"相手の形、双方":           {byPartner, [][2]domain.UserID{blocking, blockedBy}, inport.ReasonNotFound},
		"会話の形、相手を、ブロックしている": {byConversation, [][2]domain.UserID{blocking}, inport.ReasonBlocking},
		"会話の形、相手が、ブロックしている": {byConversation, [][2]domain.UserID{blockedBy}, inport.ReasonSendRefused},
		"会話の形、双方":           {byConversation, [][2]domain.UserID{blocking, blockedBy}, inport.ReasonBlocking},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			for _, pair := range tt.blocks {
				f.blocked(pair[0], pair[1])
			}
			if err := f.send(tt.in); err != error(inport.Rejection{Reason: tt.reason}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
			found := "FindByHandle"
			if tt.in.ConversationID != nil {
				found = "Find"
			}
			wantEvents(t, f.events, "FindSession", found, "Directions")
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventBlockDenied, Operation: "send_message", Source: testSource, Actor: alice})

			// 頻度の上限、本文、送信の形の判定は、ブロックの関係より、先である。
			empty, shapeless := tt.in, tt.in
			empty.Body, shapeless.SendID = ptr(""), nil
			wantRejection(t, f.send(empty), inport.ReasonBodyEmpty)
			wantRejection(t, f.send(shapeless), inport.ReasonInvalidInput)
		})
	}
}

// MSG-22、MSG-23: 送信者と、相手でない利用者との間のブロックは、送信に、関わらない。
func TestSendMessageUnrelatedBlocks(t *testing.T) {
	f := newFixture(t)
	f.blocked(alice, carol)
	f.blocked(carol, bob)
	for _, in := range []inport.SendMessageInput{toPartner(alice, bob), toConversation(alice, convAliceBob)} {
		if err := f.send(in); err != nil {
			t.Errorf("ブロックの関係にない相手への送信を、拒否した: %v", err)
		}
	}
	wantRecorded(t, f.log)
}

// CMN-07: ブロックの向きを引けなかった場合は、保管も、配信もせずに、処理の失敗を返す。
func TestSendMessageDirectionFailure(t *testing.T) {
	for name, in := range map[string]inport.SendMessageInput{"相手の形": toPartner(alice, bob), "会話の形": toConversation(alice, convAliceBob)} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.blocks.errs["Directions"] = errInjected
			wantFailure(t, f.send(in))
			if slices.Contains(f.events, "Save") || slices.Contains(f.events, "Deliver") {
				t.Errorf("保管か、配信をした: %v", f.events)
			}
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "send_message", Source: testSource, Actor: alice})
		})
	}
}

// sendLimitFixture は、1時間が過ぎた後も、ログイン状態が有効な fixture を作る。
func sendLimitFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	for user, session := range f.sessions.sessions {
		session.ExpiresAt = f.now.Add(24 * time.Hour)
		f.sessions.sessions[user] = session
	}
	return f
}

func (f *fixture) send(in inport.SendMessageInput) error {
	_, err := f.sendMessage().Execute(context.Background(), in)
	return err
}

// toConversation は、会話の識別子を指定する送信。toPartner は、相手を指定する送信。
func toConversation(sender domain.UserID, conversationID string) inport.SendMessageInput {
	return inport.SendMessageInput{Caller: as(sender), ConversationID: ptr(conversationID), SendID: ptr(sendID1), Body: ptr("a")}
}

func toPartner(sender, partner domain.UserID) inport.SendMessageInput {
	return inport.SendMessageInput{Caller: as(sender), Partner: ptr(handleOf(partner)), PartnerID: ptr(string(partner)), SendID: ptr(sendID1), Body: ptr("a")}
}

// MSG-20: 利用者ごとに、1分に60回まで。1分ちょうどが過ぎると、受け付ける。超過は、保管も、配信もせず、記録する(CMN-12)。
func TestSendMessageLimit(t *testing.T) {
	f := sendLimitFixture(t)
	first := f.now
	for i := range 60 {
		if err := f.send(toConversation(alice, convAliceBob)); err != nil {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}
	wantRecorded(t, f.log)

	f.now = first.Add(time.Minute - time.Nanosecond)
	f.events = nil
	wantRejection(t, f.send(toConversation(alice, convAliceBob)), inport.ReasonRateLimited)
	wantEvents(t, f.events, "FindSession")
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "send_message", Source: testSource, Actor: alice})
	if err := f.send(toConversation(bob, convAliceBob)); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}

	f.now = first.Add(time.Minute)
	if err := f.send(toConversation(alice, convAliceBob)); err != nil {
		t.Errorf("1分が過ぎた後も、拒否した: %v", err)
	}
}

// MSG-21: 相手の指定を伴う送信は、利用者ごとに、1時間に30回まで。会話の識別子を指定する送信は、数えず、拒否しない。
func TestSendMessagePartnerLimit(t *testing.T) {
	f := sendLimitFixture(t)
	first := f.now
	// 会話の識別子を指定する送信は、先に送っても、数に入らない。
	for range 30 {
		if err := f.send(toConversation(alice, convAliceBob)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 30 {
		if err := f.send(toPartner(alice, bob)); err != nil {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}

	f.now = first.Add(time.Hour - time.Nanosecond)
	f.events = nil
	wantRejection(t, f.send(toPartner(alice, bob)), inport.ReasonRateLimited)
	wantEvents(t, f.events, "FindSession")
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "send_message", Source: testSource, Actor: alice})
	if err := f.send(toConversation(alice, convAliceBob)); err != nil {
		t.Errorf("会話の識別子を指定する送信を、拒否した: %v", err)
	}
	if err := f.send(toPartner(bob, alice)); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}

	f.now = first.Add(time.Hour)
	if err := f.send(toPartner(alice, bob)); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-11: 相手の指定を伴う送信は、MSG-20 と MSG-21 の、両方に数える。一方が達している間は、どちらにも数えない。
func TestSendMessageBothLimits(t *testing.T) {
	t.Run("MSG-20 にも数える", func(t *testing.T) {
		f := sendLimitFixture(t)
		for range 30 {
			if err := f.send(toPartner(alice, bob)); err != nil {
				t.Fatal(err)
			}
		}
		for range 30 {
			if err := f.send(toConversation(alice, convAliceBob)); err != nil {
				t.Fatal(err)
			}
		}
		wantRejection(t, f.send(toConversation(alice, convAliceBob)), inport.ReasonRateLimited)
	})
	t.Run("MSG-21 に達している間は、MSG-20 に数えない", func(t *testing.T) {
		f := sendLimitFixture(t)
		for range 30 {
			if err := f.send(toPartner(alice, bob)); err != nil {
				t.Fatal(err)
			}
		}
		f.now = f.now.Add(time.Minute)
		for range 10 {
			wantRejection(t, f.send(toPartner(alice, bob)), inport.ReasonRateLimited)
		}
		for i := range 60 {
			if err := f.send(toConversation(alice, convAliceBob)); err != nil {
				t.Fatalf("拒否した送信を、MSG-20 に数えた(%d 回目): %v", i+1, err)
			}
		}
	})
	t.Run("MSG-20 に達している間は、MSG-21 に数えない", func(t *testing.T) {
		f := sendLimitFixture(t)
		for range 60 {
			if err := f.send(toConversation(alice, convAliceBob)); err != nil {
				t.Fatal(err)
			}
		}
		for range 10 {
			wantRejection(t, f.send(toPartner(alice, bob)), inport.ReasonRateLimited)
		}
		f.now = f.now.Add(time.Minute)
		for i := range 30 {
			if err := f.send(toPartner(alice, bob)); err != nil {
				t.Fatalf("拒否した送信を、MSG-21 に数えた(%d 回目): %v", i+1, err)
			}
		}
	})
}

// CMN-11、MSG-20、MSG-21: 後の判定で拒否する送信、失敗した送信、重複として扱う送信も、数える。上限は、どの判定よりも先に判定する。
func TestSendMessageLimitCountsEverySend(t *testing.T) {
	const (
		byUser    = 60
		byPartner = 30
	)
	invalidBody := toConversation(alice, convAliceBob)
	invalidBody.Body = ptr("")
	noSendID := toConversation(alice, convAliceBob)
	noSendID.SendID = nil
	onlyHandle := toPartner(alice, bob)
	onlyHandle.PartnerID = nil
	onlyID := toPartner(alice, bob)
	onlyID.Partner = nil
	both := toPartner(alice, bob)
	both.ConversationID = ptr(convAliceBob)
	otherHandle := toPartner(alice, bob)
	otherHandle.Partner = ptr("carol")

	for name, tt := range map[string]struct {
		in     inport.SendMessageInput
		inject func(f *fixture)
		max    int
	}{
		"MSG-09 本文が空":              {invalidBody, nil, byUser},
		"MSG-10 送信の識別子がない":         {noSendID, nil, byUser},
		"MSG-12 参加していない会話":         {toConversation(alice, convBobCarol), nil, byUser},
		"MSG-22 相手をブロックしている":       {toConversation(alice, convAliceBob), func(f *fixture) { f.blocked(alice, bob) }, byUser},
		"MSG-12 相手がブロックしている":       {toPartner(alice, bob), func(f *fixture) { f.blocked(bob, alice) }, byPartner},
		"MSG-08 重複":                {toConversation(alice, convAliceBob), func(f *fixture) { f.store.saveCreated = false }, byUser},
		"CMN-07 保管の失敗":             {toConversation(alice, convAliceBob), func(f *fixture) { f.store.saveErr = errInjected }, byUser},
		"MSG-10 相手の識別名だけ":          {onlyHandle, nil, byPartner},
		"MSG-10 相手を識別する値だけ":        {onlyID, nil, byPartner},
		"MSG-10 会話と相手の、両方":         {both, nil, byPartner},
		"MSG-11 自分自身":              {toPartner(alice, alice), nil, byPartner},
		"MSG-12 識別名が、指定した値の利用者でない": {otherHandle, nil, byPartner},
	} {
		t.Run(name, func(t *testing.T) {
			f := sendLimitFixture(t)
			if tt.inject != nil {
				tt.inject(f)
			}
			for i := range tt.max {
				var rejection inport.Rejection
				if err := f.send(tt.in); errors.As(err, &rejection) && rejection.Reason == inport.ReasonRateLimited {
					t.Fatalf("%d 回目を、上限で拒否した", i+1)
				}
			}
			wantRejection(t, f.send(tt.in), inport.ReasonRateLimited)
		})
	}
}

// AUTH-03: ログイン状態を確かめられない送信は、上限より先に拒否し、数えない。
func TestSendMessageLimitAfterLogin(t *testing.T) {
	f := newFixture(t)
	wantRejection(t, f.send(inport.SendMessageInput{}), inport.ReasonLoginRequired)
	if len(f.limiter.limits) != 0 {
		t.Errorf("上限を、判定した: %+v", f.limiter.limits)
	}
}

// CNV-06、MSG-12: 見つからないことを示す拒否は、どの場合も、同じ値である(内容から区別できない)。
func TestSendMessageNotFoundIsIndistinguishable(t *testing.T) {
	var errs []error
	for _, in := range []inport.SendMessageInput{
		{Caller: as(alice), ConversationID: ptr(convUnknown), SendID: ptr(sendID1), Body: ptr("a")},
		{Caller: as(alice), ConversationID: ptr(convBobCarol), SendID: ptr(sendID1), Body: ptr("a")},
		{Caller: as(alice), ConversationID: ptr("1"), SendID: ptr(sendID1), Body: ptr("a")},
		{Caller: as(alice), Partner: ptr("dave"), PartnerID: ptr("id-dave"), SendID: ptr(sendID1), Body: ptr("a")},
		{Caller: as(alice), Partner: ptr("bob"), PartnerID: ptr(string(carol)), SendID: ptr(sendID1), Body: ptr("a")},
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
