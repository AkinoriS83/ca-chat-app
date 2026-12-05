package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// mustConversationHistory は、b として、会話の識別子で指定した履歴の取得が完了することを確かめ、応答を読む。
func (s *testServer) mustConversationHistory(b *browser, conversation, query string) openapi.MessageList {
	s.t.Helper()
	resp := s.conversationHistoryFrom(b, conversation, query)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("履歴を取得できなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.MessageList
	decodeStrict(s.t, resp.Body, &out)
	return out
}

// mustSendToConversation は、b として、会話の識別子で指定した送信が完了することを確かめ、メッセージを返す。
func (s *testServer) mustSendToConversation(b *browser, conversation, body string) openapi.Message {
	s.t.Helper()
	resp := s.sendToConversationFrom(b, conversation, body)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("送信が完了しなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.SendMessageResponse
	decodeStrict(s.t, resp.Body, &out)
	return out.Message
}

// PF-13、PF-14: alice が識別名を変えた後も、bob は、会話の識別子で、alice との会話の履歴を読め(遡る取得を含む)、
// 送信でき、メッセージは alice に届く。相手の特定の上限に数えられず、上限に達している間も行える。dave が、alice の
// 以前の識別名を使い始めた後も、同じであり、dave には届かず、bob と dave の会話は成立しない。alice のプレゼンスは、
// 変更の後も、同じ会話の識別子で届く。
func TestDesignation_ConversationSurvivesRename(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.PeerLookupPerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	alice := s.as("alice")
	bob := s.as("bob")
	s.mustSendMany("alice", "bob", 3)
	ab := s.conversationID("alice", "bob")
	aliceTab := s.connectAs(alice)
	bobTab := s.connectAs(bob)
	aliceTab.requirePresence("bob", true)
	// bob の、相手の特定の上限は、達している。
	s.mustFind(bob, "carol")
	requireRateLimited(t, s.findUser(bob, "carol"))

	saved := s.mustSaveProfile(alice, map[string]string{"handle": "alice_new"})
	aliceTab.requireProfile(saved, "")
	bobTab.requireProfile(saved, ab)
	s.mustRegister(dave)
	daveBrowser := s.mustLogin(dave.Contact, dave.Secret)
	s.mustSaveProfile(daveBrowser, map[string]string{"handle": "alice"})
	daveTab := s.connectAs(daveBrowser)

	page := s.mustConversationHistory(bob, ab, "")
	if len(page.Messages) != 3 || page.ConversationId == nil || *page.ConversationId != ab || page.Peer == nil || *page.Peer != saved {
		t.Fatalf("識別子による履歴が違う: %+v", page)
	}
	if older := s.mustConversationHistory(bob, ab, "?before=2"); len(older.Messages) != 1 || older.Messages[0].Seq != 1 {
		t.Fatalf("識別子による遡る取得が違う: %+v", older)
	}
	if newer := s.mustConversationHistory(bob, ab, "?after=2"); len(newer.Messages) != 1 || newer.Messages[0].Seq != 3 {
		t.Fatalf("識別子による復帰の取得が違う: %+v", newer)
	}
	sent := s.mustSendToConversation(bob, ab, "to the conversation")
	if sent.ConversationId != ab || sent.Seq != 4 || !sent.Own {
		t.Fatalf("識別子による送信の応答が違う: %+v", sent)
	}
	ev := aliceTab.requireNext(sent)
	if ev.Message.Own || ev.Peer != bobProfile {
		t.Fatalf("alice に届いた配信が違う: %s", ev.Raw)
	}
	bobTab.requireNext(sent)
	// dave には、届かない(番兵)。bob と dave の会話は、成立していない。
	daveTab.requireNextIncludingPresence(s.mustSend("carol", "alice", "sentinel to dave"))
	s.requireStored(2, 5)

	// alice のプレゼンスは、同じ会話の識別子で、bob に届く。
	s.closeAndWait(aliceTab)
	s.clock.advance(domain.PresenceGrace)
	s.mustCheckPresence()
	ev = bobTab.nextIncludingPresence()
	if ev.Type != "presence" || ev.Presence != (openapi.Presence{ConversationId: ab, Online: false}) {
		t.Fatalf("プレゼンスの配信が違う: %s", ev.Raw)
	}
}

// PF-15: alice が識別名を変えた後、変更を受け取る前の、alice のほかの端末からの操作も、alice のものとして行われ、
// 自分のメッセージの見分け(own)は、変わらない。
func TestDesignation_OwnAfterRename(t *testing.T) {
	s := startServer(t)
	stale := s.newBrowser("alice")
	s.mustSend("alice", "bob", "before")
	ab := s.conversationID("alice", "bob")

	s.mustSaveProfile(s.as("alice"), map[string]string{"handle": "alice_new"})

	sent := s.mustSendToConversation(stale, ab, "from stale tab")
	if !sent.Own {
		t.Fatalf("送信者が、自分でない: %+v", sent)
	}
	for _, m := range s.mustConversationHistory(stale, ab, "").Messages {
		if !m.Own {
			t.Fatalf("自分のメッセージが、自分のものと見分けられない: %+v", m)
		}
	}
	for _, m := range s.mustConversationHistory(s.as("bob"), ab, "").Messages {
		if m.Own {
			t.Fatalf("相手のメッセージが、自分のものとされた: %+v", m)
		}
	}
}

// PF-16、R-2: 参加者でない会話の指定は、存在しない会話と同じ応答で拒否され、認可の拒否として記録される。形式が
// 正しくない指定は、先に、入力が正しくないことを示して拒否される。どちらも、相手の特定の上限に数えられない。
// carol は、どの指定によっても、alice と bob の会話のメッセージを取得できず、送信できない。
func TestDesignation_NonParticipantAndMalformed(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.PeerLookupPerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	carol := s.as("carol")
	s.mustSend("alice", "bob", "secret")
	ab := s.conversationID("alice", "bob")
	bobTab := s.connect("bob")

	for _, read := range []bool{true, false} {
		request := func(id string) response {
			if read {
				return s.conversationHistoryFrom(carol, id, "")
			}
			return s.sendToConversationFrom(carol, id, "intrusion")
		}
		before := len(s.eventsOf("authorization_denied"))
		other, none := request(ab), request(unknownConversation)
		requireError(t, other, http.StatusNotFound, "not_found")
		if other.Status != none.Status || string(other.Body) != string(none.Body) {
			t.Fatalf("参加者でない会話と、存在しない会話の応答が違う: %s, %s", other.Body, none.Body)
		}
		events := s.eventsOf("authorization_denied")
		if len(events) != before+1 || events[len(events)-1]["user_id"] != presetAccounts["carol"].ID || events[len(events)-1]["source"] != "127.0.0.1" {
			t.Fatalf("認可の拒否の記録が違う: %v", events)
		}

		// 形式が正しくない指定。保管先の問い合わせの中で意味を持つ文字、大文字、長さ。
		for _, id := range []string{
			"x",
			"c0000000-0000-4000-8000-00000000abc'",
			"c0000000-0000-4000-8000-00000000abc%25",
			"C0000000-0000-4000-8000-00000000ABCD",
			ab + "0",
			ab[:35],
			"c0000000-0000-4000-8000_00000000abcd",
			"%27%20OR%201%3D1%20--%20aaaaaaaaaaaaaaaa",
		} {
			requireError(t, request(id), http.StatusBadRequest, "invalid_input")
		}
		if got := len(s.eventsOf("authorization_denied")); got != before+1 {
			t.Fatalf("形式が正しくない指定が、認可の拒否として記録された: %d", got)
		}
	}
	// 何も保管されず、bob には届いていない(番兵)。相手の特定の上限に数えられていない。
	bobTab.requireNextIncludingPresence(s.mustSend("alice", "bob", "sentinel"))
	s.requireStored(1, 2)
	s.mustFind(carol, "alice")
}
