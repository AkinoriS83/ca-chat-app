package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

func historyMessages() []domain.Message {
	conv := domain.RestoreConversationID(convAliceBob)
	at := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	return []domain.Message{
		{Conversation: conv, Position: 5, Sender: alice, Body: domain.RestoreBody("五"), SentAt: at},
		{Conversation: conv, Position: 6, Sender: bob, Body: domain.RestoreBody("六"), SentAt: at.Add(time.Second)},
	}
}

// MSG-15: 最新から、50件までを求める。件数は、要求からは、変えられない。
func TestReadHistory(t *testing.T) {
	f := newFixture(t)
	f.store.historyMsgs, f.store.historyMore = historyMessages(), true

	out, err := NewReadHistory(f.users, f.store).Execute(context.Background(), inport.ReadHistoryInput{Actor: "bob", ConversationID: convAliceBob})
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "Find", "History")
	if f.store.historyID.String() != convAliceBob || f.store.historyBefore != nil || f.store.historyLimit != 50 {
		t.Fatalf("履歴の求め方が違う: id=%s before=%v limit=%d", f.store.historyID, f.store.historyBefore, f.store.historyLimit)
	}
	if !out.HasMore || len(out.Messages) != 2 {
		t.Fatalf("got %+v", out)
	}
	for i, msg := range historyMessages() {
		if out.Messages[i] != toOutput(msg) {
			t.Fatalf("メッセージ %d が違う: %+v", i, out.Messages[i])
		}
	}
}

// MSG-15: 続きは、起点の順序を指定して求める。
func TestReadHistoryBefore(t *testing.T) {
	f := newFixture(t)
	out, err := NewReadHistory(f.users, f.store).Execute(context.Background(), inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob, Before: ptr("5")})
	if err != nil {
		t.Fatal(err)
	}
	if f.store.historyBefore == nil || *f.store.historyBefore != 5 {
		t.Fatalf("起点が違う: %v", f.store.historyBefore)
	}
	// メッセージがない場合も、空の並びを返す。
	if out.HasMore || out.Messages == nil || len(out.Messages) != 0 {
		t.Fatalf("got %+v", out)
	}
}

// MSG-16、MSG-17、AUTH-03 と、判定の順序。
func TestReadHistoryRejections(t *testing.T) {
	tests := []struct {
		name        string
		in          inport.ReadHistoryInput
		anchorFound bool
		reason      inport.Reason
		events      []string
	}{
		{"AUTH-03 名乗りがない", inport.ReadHistoryInput{ConversationID: convAliceBob}, true, inport.ReasonUnknownUser, nil},
		{"AUTH-03 当たらない利用者", inport.ReadHistoryInput{Actor: "dave", ConversationID: convAliceBob}, true, inport.ReasonUnknownUser, nil},
		{"AUTH-03 は、MSG-16 より先", inport.ReadHistoryInput{Actor: "dave", ConversationID: "1"}, true, inport.ReasonUnknownUser, nil},
		{"MSG-16 存在しない会話", inport.ReadHistoryInput{Actor: "alice", ConversationID: convUnknown}, true, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-16 参加していない会話", inport.ReadHistoryInput{Actor: "alice", ConversationID: convBobCarol}, true, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-16 形式が正しくない", inport.ReadHistoryInput{Actor: "alice", ConversationID: "1"}, true, inport.ReasonNotFound, nil},
		{"MSG-16 は、MSG-17 より先", inport.ReadHistoryInput{Actor: "alice", ConversationID: convBobCarol, Before: ptr("x")}, true, inport.ReasonNotFound, []string{"Find"}},
		{"MSG-17 起点の形式が正しくない", inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob, Before: ptr("x")}, true, inport.ReasonInvalidInput, []string{"Find"}},
		{"MSG-17 起点が 0", inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob, Before: ptr("0")}, true, inport.ReasonInvalidInput, []string{"Find"}},
		{"MSG-17 起点が空", inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob, Before: ptr("")}, true, inport.ReasonInvalidInput, []string{"Find"}},
		{"MSG-17 起点が、その会話にない", inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob, Before: ptr("999")}, false, inport.ReasonInvalidInput, []string{"Find", "History"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.store.historyAnchorFound = tt.anchorFound
			_, err := NewReadHistory(f.users, f.store).Execute(context.Background(), tt.in)
			wantRejection(t, err, tt.reason)
			wantEvents(t, f.events, tt.events...)
		})
	}
}

// CMN-07: 保管先の失敗は、処理の失敗として返す。
func TestReadHistoryFailure(t *testing.T) {
	t.Run("会話を引けない", func(t *testing.T) {
		f := newFixture(t)
		f.store.findErr = errInjected
		_, err := NewReadHistory(f.users, f.store).Execute(context.Background(), inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob})
		wantFailure(t, err)
	})
	t.Run("履歴を引けない", func(t *testing.T) {
		f := newFixture(t)
		f.store.historyErr = errInjected
		_, err := NewReadHistory(f.users, f.store).Execute(context.Background(), inport.ReadHistoryInput{Actor: "alice", ConversationID: convAliceBob})
		wantFailure(t, err)
	})
}
