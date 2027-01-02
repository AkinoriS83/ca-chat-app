package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// authenticated は、ログイン状態を要する、すべての操作。ほかの判定に当たる入力を渡して、AUTH-03 が、先であることを確かめる。
var authenticated = map[string]func(f *fixture, caller inport.Caller) error{
	"logout": func(f *fixture, caller inport.Caller) error { return f.logout(caller) },
	"current_user": func(f *fixture, caller inport.Caller) error {
		_, err := f.currentUser(caller)
		return err
	},
	"find_conversation": func(f *fixture, caller inport.Caller) error {
		_, err := f.find(caller, "")
		return err
	},
	"list_conversations": func(f *fixture, caller inport.Caller) error {
		_, err := f.listConversations(caller, ptr("x"))
		return err
	},
	"read_listed_conversation": func(f *fixture, caller inport.Caller) error {
		_, err := f.readListed(caller, "1")
		return err
	},
	"block_partner": func(f *fixture, caller inport.Caller) error {
		return f.block(caller, nil, nil, nil)
	},
	"unblock_partner": func(f *fixture, caller inport.Caller) error {
		return f.unblock(caller, "")
	},
	"list_blocked_partners": func(f *fixture, caller inport.Caller) error {
		_, err := f.listBlocked(caller, ptr("x"))
		return err
	},
	"send_message": func(f *fixture, caller inport.Caller) error {
		_, err := f.sendMessage().Execute(context.Background(), inport.SendMessageInput{Caller: caller, Body: ptr("")})
		return err
	},
	"read_history": func(f *fixture, caller inport.Caller) error {
		_, err := f.readHistory(inport.ReadHistoryInput{Caller: caller, ConversationID: "1", Before: ptr("x")})
		return err
	},
	"edit_profile": func(f *fixture, caller inport.Caller) error {
		_, err := f.editProfile(caller, nil, nil)
		return err
	},
	"apply_contact_change": func(f *fixture, caller inport.Caller) error {
		return f.applyContactChange(caller, nil, nil, nil)
	},
	"confirm_contact_change": func(f *fixture, caller inport.Caller) error {
		return f.confirmContactChange(caller, nil)
	},
	"subscribe": func(f *fixture, caller inport.Caller) error {
		_, _, err := f.subscribe(caller, &fakeSink{})
		return err
	},
}

// AUTH-03、AUTH-24: 有効なログイン状態を伴わない、どの場合も、ほかの判定より先に、同じ値で拒否し、記録する。
func TestLoginRequired(t *testing.T) {
	valid := as(alice).Token
	for name, tt := range map[string]struct {
		token   string
		elapsed time.Duration
	}{
		"資格がない":     {token: ""},
		"形式が正しくない":  {token: "x"},
		"大文字の資格":    {token: strings.ToUpper(tokenOf(alice).Reveal()[:63]) + "A"},
		"当たらない資格":   {token: newToken(t, 9).Reveal()},
		"利用者を識別する値": {token: string(alice)},
		"期限ちょうど":    {token: valid, elapsed: time.Hour},
		"期限を過ぎた":    {token: valid, elapsed: 48 * time.Hour},
	} {
		for operation, run := range authenticated {
			t.Run(name+" "+operation, func(t *testing.T) {
				f := newFixture(t)
				f.now = f.now.Add(tt.elapsed)
				if err := run(f, inport.Caller{Token: tt.token, Source: testSource}); err != error(inport.Rejection{Reason: inport.ReasonLoginRequired}) {
					t.Fatalf("拒否が違う: %#v", err)
				}
				for _, event := range f.events {
					if event != "FindSession" {
						t.Errorf("拒否した要求で、%s を呼んだ", event)
					}
				}
				if len(f.limiter.limits) != 0 {
					t.Errorf("拒否した要求を、数えた")
				}
				wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventLoginRequired, Operation: operation, Source: testSource})
			})
		}
	}
}

// AUTH-24: 期限の直前の要求は、AUTH-03 で拒否しない。要求によって、期限は、延びない。
func TestAuthenticatedJustBeforeExpiry(t *testing.T) {
	f := newFixture(t)
	f.now = f.now.Add(time.Hour - time.Nanosecond)
	if _, err := f.currentUser(as(alice)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Nanosecond)
	_, err := f.currentUser(as(alice))
	wantRejection(t, err, inport.ReasonLoginRequired)
}

// CMN-07: ログイン状態を引けない場合は、拒否ではなく、処理の失敗である。
func TestAuthenticateFailure(t *testing.T) {
	for operation, run := range authenticated {
		t.Run(operation, func(t *testing.T) {
			f := newFixture(t)
			f.sessions.errs["FindSession"] = errInjected
			wantFailure(t, run(f, as(alice)))
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: operation, Source: testSource})
		})
	}
}
