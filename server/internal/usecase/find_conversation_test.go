package usecase

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// CNV-02: 成立している会話は、識別子を返す。成立していないことは、拒否ではない。
func TestFindConversation(t *testing.T) {
	t.Run("成立している", func(t *testing.T) {
		f := newFixture(t)
		out, err := NewFindConversation(f.users, f.store).Execute(context.Background(), inport.FindConversationInput{Actor: "bob", Partner: "alice"})
		if err != nil {
			t.Fatal(err)
		}
		if !out.Established || out.ConversationID != convAliceBob {
			t.Fatalf("got %+v", out)
		}
	})
	t.Run("成立していない", func(t *testing.T) {
		f := newFixture(t)
		out, err := NewFindConversation(f.users, f.store).Execute(context.Background(), inport.FindConversationInput{Actor: "alice", Partner: "carol"})
		if err != nil {
			t.Fatal(err)
		}
		if out.Established || out.ConversationID != "" {
			t.Fatalf("got %+v", out)
		}
	})
}

// CNV-03、CNV-04、AUTH-03 と、判定の順序。
func TestFindConversationRejections(t *testing.T) {
	tests := []struct {
		name   string
		in     inport.FindConversationInput
		reason inport.Reason
	}{
		{"AUTH-03 名乗りがない", inport.FindConversationInput{Actor: "", Partner: "bob"}, inport.ReasonUnknownUser},
		{"AUTH-03 当たらない利用者", inport.FindConversationInput{Actor: "dave", Partner: "bob"}, inport.ReasonUnknownUser},
		{"AUTH-03 は、相手の判定より先(当たらない利用者が、自分自身を指定)", inport.FindConversationInput{Actor: "dave", Partner: "dave"}, inport.ReasonUnknownUser},
		{"AUTH-03 は、相手の判定より先(名乗りも、相手もない)", inport.FindConversationInput{}, inport.ReasonUnknownUser},
		{"CNV-03 自分自身", inport.FindConversationInput{Actor: "alice", Partner: "alice"}, inport.ReasonPartnerIsSelf},
		{"CNV-04 当たらない相手", inport.FindConversationInput{Actor: "alice", Partner: "dave"}, inport.ReasonNotFound},
		{"CNV-04 指定がない相手", inport.FindConversationInput{Actor: "alice", Partner: ""}, inport.ReasonNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := NewFindConversation(f.users, f.store).Execute(context.Background(), tt.in)
			wantRejection(t, err, tt.reason)
			wantEvents(t, f.events)
		})
	}
}

// CMN-07: 保管先の失敗は、拒否ではなく、処理の失敗として返す。
func TestFindConversationFailure(t *testing.T) {
	f := newFixture(t)
	f.store.findErr = errInjected
	_, err := NewFindConversation(f.users, f.store).Execute(context.Background(), inport.FindConversationInput{Actor: "alice", Partner: "bob"})
	wantFailure(t, err)
}
