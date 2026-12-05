package main

// 「会話の一覧と履歴」の仕様の受け入れ基準を、サーバーの振る舞いとして確かめる。

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// summaryOf は、配信から、端末が作る一覧の項目を、組み立てる(ADR-032、ADR-048、ADR-049)。
// 会話の識別子は、メッセージから、相手は、届けた相手から見た相手のプロフィール(peer)から得る。
func summaryOf(ev wsEvent) openapi.ConversationSummary {
	return openapi.ConversationSummary{ConversationId: ev.Message.ConversationId, Peer: ev.Peer, LastMessageSeq: ev.Message.Seq, LastMessageAt: ev.Message.SentAt}
}

func requireSummary(t *testing.T, got openapi.ConversationSummary, want openapi.ConversationSummary) {
	t.Helper()
	if got.ConversationId != want.ConversationId || got.Peer != want.Peer || got.LastMessageSeq != want.LastMessageSeq || !got.LastMessageAt.Equal(want.LastMessageAt) {
		t.Fatalf("一覧の項目が違う:\n got %+v\nwant %+v", got, want)
	}
}

func summaryFor(peer openapi.Profile, m openapi.Message) openapi.ConversationSummary {
	return openapi.ConversationSummary{ConversationId: m.ConversationId, Peer: peer, LastMessageSeq: m.Seq, LastMessageAt: m.SentAt}
}

// あらかじめ置く利用者の、プロフィール。番号は、変更していない利用者の値(1)である(ADR-049)。
var (
	aliceProfile = openapi.Profile{Handle: "alice", DisplayName: "Alice", Revision: 1}
	bobProfile   = openapi.Profile{Handle: "bob", DisplayName: "Bob", Revision: 1}
	carolProfile = openapi.Profile{Handle: "carol", DisplayName: "Carol", Revision: 1}
)

// CH-01: 一覧は、参加する、成立した会話を、最後のメッセージの日時が新しい順に返す。項目は、相手の識別名と表示名、
// 最後のメッセージの連番と日時である。会話のない利用者には、空の一覧を返す。
func TestConversationList_ItemsAndOrder(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")

	if resp := s.listFrom(alice, ""); resp.Status != http.StatusOK || string(resp.Body) != `{"conversations":[]}` {
		t.Fatalf("空の一覧ではない: %d %s", resp.Status, resp.Body)
	}

	toBob := s.mustSend("alice", "bob", "one")
	toCarol := s.mustSendMany("carol", "alice", 2)[1]

	list := s.mustListFrom(alice, "")
	if list.NextCursor != nil || len(list.Conversations) != 2 {
		t.Fatalf("一覧が違う: %+v", list)
	}
	requireSummary(t, list.Conversations[0], summaryFor(carolProfile, toCarol))
	requireSummary(t, list.Conversations[1], summaryFor(bobProfile, toBob))
	if list.Conversations[0].LastMessageAt.Location() != time.UTC {
		t.Fatalf("日時が UTC ではない: %v", list.Conversations[0].LastMessageAt)
	}

	// 会話が改まると、並びが変わる。
	again := s.mustSend("bob", "alice", "two")
	list = s.mustListFrom(alice, "")
	requireSummary(t, list.Conversations[0], summaryFor(bobProfile, again))
	requireSummary(t, list.Conversations[1], summaryFor(carolProfile, toCarol))
}

// CH-03: 会話を開いただけでは、どちらの一覧にも現れない。最初の送信で、双方の一覧に現れる。
func TestConversationList_AppearsOnFirstMessage(t *testing.T) {
	s := startServer(t)

	if history := s.mustHistory("carol", "alice"); len(history) != 0 {
		t.Fatalf("履歴が空ではない: %+v", history)
	}
	if resp := s.findUser(s.as("carol"), "alice"); resp.Status != http.StatusOK {
		t.Fatal("相手の特定が、完了しなかった")
	}
	for _, name := range []string{"alice", "carol"} {
		if list := s.mustListFrom(s.as(name), ""); len(list.Conversations) != 0 {
			t.Fatalf("%s の一覧に、成立していない会話が現れた: %+v", name, list)
		}
	}

	sent := s.mustSend("carol", "alice", "first")
	requireSummary(t, s.mustListFrom(s.as("alice"), "").Conversations[0], summaryFor(carolProfile, sent))
	requireSummary(t, s.mustListFrom(s.as("carol"), "").Conversations[0], summaryFor(aliceProfile, sent))
}

// CH-04、CH-08: 配信は、参加者2人の、識別名と表示名を持つ。配信から作る項目と、一覧の応答の項目が、一致する。
// 送信者が、相手、自分の他の端末、自分の、いずれでも、同じである。参加者でない利用者には、届かない。
func TestConversationList_DeliveryCarriesProfiles(t *testing.T) {
	s := startServer(t)
	aliceTab := s.connect("alice")
	otherAlice := s.newBrowser("alice")
	carolTab := s.connect("carol")

	cases := []struct {
		name string
		own  bool
		send func() openapi.Message
	}{
		{"相手から", false, func() openapi.Message { return s.mustSend("bob", "alice", "from bob") }},
		{"他の端末から", true, func() openapi.Message {
			resp := s.sendFrom(otherAlice, "bob", "from other tab")
			if resp.Status != http.StatusOK {
				t.Fatalf("送信が完了しなかった: %d", resp.Status)
			}
			var out openapi.SendMessageResponse
			decodeStrict(t, resp.Body, &out)
			return out.Message
		}},
		{"その端末から", true, func() openapi.Message { return s.mustSend("alice", "bob", "from this tab") }},
	}
	for _, c := range cases {
		sent := c.send()
		ev := aliceTab.requireNext(sent)
		// PF-15: 送信者が、届けた相手自身か(own)は、届けた相手ごとに作る。
		if ev.Peer != bobProfile || ev.Message.Own != c.own {
			t.Fatalf("%s: 相手か、送信者が違う: %s", c.name, ev.Raw)
		}
		fromDelivery := summaryOf(ev)
		requireSummary(t, s.mustListFrom(s.as("alice"), "").Conversations[0], fromDelivery)
	}

	// carol には、届かない(番兵)。
	sentinel := s.mustSend("bob", "carol", "sentinel")
	ev := carolTab.requireNext(sentinel)
	if ev.Peer != bobProfile || ev.Message.Own {
		t.Fatalf("相手が違う: %s", ev.Raw)
	}
	// carol の一覧に、alice と bob の会話は、現れない。
	list := s.mustListFrom(s.as("carol"), "")
	if len(list.Conversations) != 1 || list.Conversations[0].Peer != bobProfile {
		t.Fatalf("carol の一覧が違う: %+v", list)
	}
}

// CH-08、PF-12: 一覧の応答と、配信は、定めた項目だけを持つ。連絡先と、利用者の識別子を、含めない。
// 会話の識別子は、参加者の応答と配信にだけ含める(ADR-048)。
func TestConversationList_CarriesOnlyDefinedFields(t *testing.T) {
	s := startServer(t)
	aliceTab := s.connect("alice")
	sent := s.mustSend("bob", "alice", "hello")
	ev := aliceTab.requireNext(sent)

	convID := s.conversationID("alice", "bob")
	resp := s.listFrom(s.as("alice"), "")
	for _, raw := range [][]byte{resp.Body, ev.Raw} {
		for _, forbidden := range []string{
			"@example.com", "contact", presetAccounts["alice"].ID, presetAccounts["bob"].ID, `"id"`,
		} {
			if strings.Contains(string(raw), forbidden) {
				t.Fatalf("定めていない項目(%q)を含む: %s", forbidden, raw)
			}
		}
		if !strings.Contains(string(raw), `"conversationId":"`+convID+`"`) {
			t.Fatalf("会話の識別子を含まない: %s", raw)
		}
	}
	// 定めた項目だけを許して、読める。
	var list openapi.ConversationList
	decodeStrict(t, resp.Body, &list)
	// 参加者でない carol の一覧は、会話の識別子を含まない。
	if other := s.listFrom(s.as("carol"), ""); strings.Contains(string(other.Body), convID) {
		t.Fatalf("参加者でない利用者の応答が、会話の識別子を含む: %s", other.Body)
	}
}

// CH-05: 30件の会話は、1回で返り、続きの位置を返さない。31件では、新しい30件と、位置を返し、
// 続きが、残りの1件を返す。全体は、新しい順で、欠けも、重複もない。
func TestConversationList_Paging(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	peers := s.mustSeedPeers("peer", 31)

	var sent []openapi.Message
	for _, p := range peers[:30] {
		sent = append(sent, s.mustSend("alice", p, "hello "+p))
	}
	all, pages := s.mustListAll(alice)
	if pages != 1 || len(all) != 30 {
		t.Fatalf("30件が、1回で返らなかった: %d回、%d件", pages, len(all))
	}

	sent = append(sent, s.mustSend("alice", peers[30], "hello "+peers[30]))
	first := s.mustListFrom(alice, "")
	if len(first.Conversations) != 30 || first.NextCursor == nil {
		t.Fatalf("1回目が違う: %d件、位置 %v", len(first.Conversations), first.NextCursor)
	}
	rest := s.mustListFrom(alice, "?cursor="+url.QueryEscape(*first.NextCursor))
	if len(rest.Conversations) != 1 || rest.NextCursor != nil {
		t.Fatalf("続きが違う: %+v", rest)
	}

	got := append(first.Conversations, rest.Conversations...)
	for i, c := range got {
		// 送った順の逆(新しい順)である。
		m, peer := sent[len(sent)-1-i], peers[len(sent)-1-i]
		requireSummary(t, c, summaryFor(openapi.Profile{Handle: peer, DisplayName: "Peer " + peer, Revision: 1}, m))
	}
}

// CH-05: 最後のメッセージの日時が同じ会話が、1回分の境目をまたぐ場合も、欠けも、重複もなく、
// 取得のたびに、同じ順で返る。
func TestConversationList_SameTimeAcrossPages(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	for _, p := range s.mustSeedPeers("peer", 35) {
		s.mustSend("alice", p, "hello")
	}
	// 新しい方から、20件目〜40件目を、同じ日時にする(マイクロ秒の桁が、0でない値)。境目(30件目)をまたぐ。
	same := time.Date(2026, 11, 30, 1, 2, 3, 456789000, time.UTC)
	if _, err := s.pool.Exec(context.Background(), `
		UPDATE conversations SET last_message_at = $1
		WHERE id IN (SELECT id FROM conversations ORDER BY last_message_at DESC OFFSET 19)`, same); err != nil {
		t.Fatal(err)
	}

	first, pages := s.mustListAll(alice)
	second, _ := s.mustListAll(alice)
	if pages != 2 || len(first) != 35 {
		t.Fatalf("件数が違う: %d回、%d件", pages, len(first))
	}
	seen := map[string]bool{}
	for i, c := range first {
		if seen[c.Peer.Handle] {
			t.Fatalf("重複がある: %s", c.Peer.Handle)
		}
		seen[c.Peer.Handle] = true
		if i > 0 && c.LastMessageAt.After(first[i-1].LastMessageAt) {
			t.Fatalf("新しい順ではない: %d件目", i)
		}
		if i >= 19 && !c.LastMessageAt.Equal(same) {
			t.Fatalf("%d件目の日時が違う: %v", i, c.LastMessageAt)
		}
		if second[i].Peer != c.Peer {
			t.Fatalf("取得のたびに、順が変わった: %d件目", i)
		}
	}
}

// CH-10: 51件の会話では、新しい50件と、より古いメッセージがあることを返す。最も古い連番を添えると、
// 残りの1件と、ないことを返す。50件では、最初の応答が、ないことを返す。
func TestHistory_Paging(t *testing.T) {
	s := startServer(t)
	bob := s.as("bob")

	sent := s.mustSendMany("alice", "bob", 50)
	page := s.historyPageFrom(bob, "alice", "")
	// 通信の形式(MessageList): after を添えない要求の応答は、hasOlder だけを含む。
	if page.HasOlder == nil || page.HasNewer != nil {
		t.Fatalf("応答の項目が違う: hasOlder=%v、hasNewer=%v", page.HasOlder, page.HasNewer)
	}
	if flag(page.HasOlder) || len(page.Messages) != 50 {
		t.Fatalf("50件の会話の応答が違う: %d件、%v", len(page.Messages), flag(page.HasOlder))
	}

	sent = append(sent, s.mustSend("bob", "alice", "the 51st"))
	page = s.historyPageFrom(bob, "alice", "")
	if !flag(page.HasOlder) || len(page.Messages) != 50 || page.Messages[0].Seq != 2 || !sameMessage(page.Messages[49], sent[50]) {
		t.Fatalf("51件の会話の、最初の応答が違う: %d件、%v", len(page.Messages), flag(page.HasOlder))
	}
	for i, m := range page.Messages {
		if !sameMessage(m, sent[i+1]) {
			t.Fatalf("%d件目が違う: %+v", i, m)
		}
	}
	older := s.historyPageFrom(bob, "alice", "?before=2")
	if flag(older.HasOlder) || len(older.Messages) != 1 || !sameMessage(older.Messages[0], sent[0]) {
		t.Fatalf("遡った応答が違う: %+v", older)
	}
}

// CH-10、CH-25: 101件の会話を、最も古いメッセージまで遡ると、欠けも、重複もない。
// 会話のすべてのメッセージを、1回で取得する手段は、ない(WS-20 のテストを、置き換える)。
func TestHistory_WalkToOldest(t *testing.T) {
	s := startServer(t)
	sent := s.mustSendMany("alice", "bob", 101)

	var got []openapi.Message
	query := ""
	for pages := 1; ; pages++ {
		page := s.historyPageFrom(s.as("alice"), "bob", query)
		if len(page.Messages) > domain.HistoryPageSize {
			t.Fatalf("1回分を超えて返した: %d", len(page.Messages))
		}
		got = append(page.Messages, got...)
		if !flag(page.HasOlder) {
			if pages != 3 {
				t.Fatalf("取得の回数が違う: %d", pages)
			}
			break
		}
		query = fmt.Sprintf("?before=%d", page.Messages[0].Seq)
	}
	if len(got) != len(sent) {
		t.Fatalf("件数が違う: %d", len(got))
	}
	for i := range sent {
		if !sameMessage(got[i], sent[i]) {
			t.Fatalf("%d件目が違う: %+v", i, got[i])
		}
	}
}

// CH-14、CH-25: 件数を指定するクエリを添えても、返る件数は、1回分を超えない。
func TestPositions_CountQueriesAreIgnored(t *testing.T) {
	s := startServer(t)
	s.mustSendMany("alice", "bob", 60)
	for _, p := range s.mustSeedPeers("peer", 31) {
		s.mustSend("bob", p, "hello")
	}

	for _, q := range []string{"?limit=100", "?count=100&size=100", "?limit=100&before=61", "?per_page=1000&page=0"} {
		if page := s.historyPageFrom(s.as("alice"), "bob", q); len(page.Messages) != 50 {
			t.Fatalf("%s: 返した件数が違う: %d", q, len(page.Messages))
		}
		if list := s.mustListFrom(s.as("bob"), q); len(list.Conversations) != 30 {
			t.Fatalf("%s: 一覧の件数が違う: %d", q, len(list.Conversations))
		}
	}
}

// CH-14: 形式が正しくない位置の指定は、相手の指定の確認より先に、invalid_input で拒否され、
// 相手の特定の上限に、数えられない。
func TestPositions_Validation(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.PeerLookupPerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	alice := s.as("alice")
	s.mustSend("alice", "bob", "hello") // 相手の特定の上限に、1回と数える(成立していない会話への送信)

	invalid := []string{"", "0", "-1", "+1", "1.5", "1e3", "9223372036854775808", " 1", "1'", "1;", "1--", "1' OR '1'='1", "1)", "abc"}
	for _, value := range invalid {
		query := "?before=" + url.QueryEscape(value)
		for _, peer := range []string{"bob", "nobody", "alice", "no%20such"} {
			resp := s.do(http.MethodGet, messagesPath(peer)+query, alice.header(), nil)
			requireError(t, resp, http.StatusBadRequest, "invalid_input")
			requireNoInternals(t, resp)
		}
		resp := s.listFrom(alice, "?cursor="+url.QueryEscape(value))
		requireError(t, resp, http.StatusBadRequest, "invalid_input")
	}
	for _, value := range []string{
		"1_x", "1796042045123456", "1796042045123456_", "1796042045123456_0B6F5C1E-3A52-4D0E-9A0E-5F1C2D3E4F50",
		"1796042045123456_0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f50'", "1796042045123456_0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f50;--",
		"253402300800000000_0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f50",
	} {
		resp := s.listFrom(alice, "?cursor="+url.QueryEscape(value))
		requireError(t, resp, http.StatusBadRequest, "invalid_input")
		requireNoInternals(t, resp)
	}
	// 同じ名前の指定が、複数ある。
	requireError(t, s.do(http.MethodGet, messagesPath("nobody")+"?before=2&before=3", alice.header(), nil), http.StatusBadRequest, "invalid_input")
	requireError(t, s.listFrom(alice, "?cursor=a&cursor=b"), http.StatusBadRequest, "invalid_input")

	// 位置の形式による拒否は、相手の特定の上限に数えられていない(上限は1回で、送信の準備で、数え終えている)。
	// 上限に達していることは、成立していない会話の相手の指定が、拒否されることで、確かめる。
	requireRateLimited(t, s.historyFrom(alice, "carol"))
	if got := len(s.eventsOf("limit_exceeded")); got != 1 {
		t.Fatalf("上限の超過の記録の数が違う: %d", got)
	}
	s.requireStored(1, 1)
}

// CH-15: carol は、位置にどの値を指定しても、alice と bob の会話のメッセージを取得できない。
// 一覧の位置に、参加していない会話の識別子を添えた応答と、存在しない識別子を添えた応答は、一致する。
func TestPositions_DoNotRevealOtherConversations(t *testing.T) {
	s := startServer(t)
	carol := s.as("carol")
	s.mustSendMany("alice", "bob", 3)
	s.mustSend("carol", "bob", "carol to bob")

	ab := s.conversationID("alice", "bob")
	for _, before := range []string{"", "?before=1", "?before=2", "?before=4", "?before=9223372036854775807"} {
		for _, peer := range []string{"alice", "bob"} {
			page := s.historyPageFrom(carol, peer, before)
			for _, m := range page.Messages {
				if m.ConversationId == ab {
					t.Fatalf("参加していない会話のメッセージを、取得した: %+v", m)
				}
			}
		}
	}

	var abID, abAt string
	if err := s.pool.QueryRow(context.Background(), `
		SELECT c.id::text, (extract(epoch FROM c.last_message_at) * 1000000)::bigint::text
		FROM conversations c JOIN users u ON u.id = c.user_low OR u.id = c.user_high
		WHERE u.handle = 'alice'`).Scan(&abID, &abAt); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour).UnixMicro()
	for _, at := range []string{abAt, fmt.Sprint(later)} {
		withOther := s.listFrom(carol, "?cursor="+at+"_"+abID)
		withNone := s.listFrom(carol, "?cursor="+at+"_00000000-0000-4000-8000-00000000abcd")
		if withOther.Status != http.StatusOK || string(withOther.Body) != string(withNone.Body) {
			t.Fatalf("応答が一致しない:\n%s\n%s", withOther.Body, withNone.Body)
		}
		if strings.Contains(string(withOther.Body), `"alice"`) {
			t.Fatalf("参加していない会話が現れた: %s", withOther.Body)
		}
	}
}

// CH-17、CH-18、CH-19: 送信の頻度の上限(利用者ごと)。
func TestLimit_MessageSendPerUser(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.MessageSendPerUser = domain.LimitRule{Count: 3, Window: time.Minute}
	}))
	aliceID := presetAccounts["alice"].ID
	bobTab := s.connect("bob")
	otherAlice := s.newBrowser("alice")

	// 2つのログイン状態と、2つの会話にまたがって、数える。
	firstID := newSendID(t)
	first := s.mustSendWithID("alice", "bob", firstID, "one")
	if resp := s.sendFrom(otherAlice, "carol", "two"); resp.Status != http.StatusOK {
		t.Fatal("送信が完了しなかった")
	}
	bobTab.requireNext(first)
	third := s.mustSend("alice", "bob", "three")
	bobTab.requireNext(third)

	// 上限に達した後の、新しいメッセージの送信は、拒否される。保管されず、配信されず、会話を成立させない。
	const marker = "RATE-LIMITED-BODY"
	requireRateLimited(t, s.send("alice", "bob", newSendID(t), marker))
	resp := s.sendFrom(otherAlice, "dave", "x")
	requireError(t, resp, http.StatusNotFound, "not_found") // 居ない相手は、その理由で拒否する
	seeded := s.mustSeedPeers("peer", 1)
	requireRateLimited(t, s.send("alice", seeded[0], newSendID(t), marker))
	s.requireStored(2, 3)
	// 他の利用者は、送信できる。配信の番兵を兼ねる(拒否された送信は、bob に届いていない)。
	sentinel := s.mustSend("carol", "bob", "sentinel")
	bobTab.requireNext(sentinel)

	// 上限に達している間も、正しくない送信には、その理由の拒否が返る。
	requireError(t, s.send("alice", "bob", newSendID(t), ""), http.StatusBadRequest, "invalid_body")
	requireError(t, s.send("alice", "bob", "not-an-id", "x"), http.StatusBadRequest, "invalid_input")
	requireError(t, s.send("alice", "alice", newSendID(t), "x"), http.StatusBadRequest, "invalid_peer")
	requireError(t, s.send("alice", "carol", firstID, "x"), http.StatusBadRequest, "invalid_input")
	// 保管済みのメッセージの送り直しには、完了が示される。
	again := s.mustSendWithID("alice", "bob", firstID, "one")
	if !sameMessage(again, first) {
		t.Fatalf("送り直しの応答が違う: %+v", again)
	}
	// 一覧と履歴は、取得できる。
	if list := s.mustListFrom(s.as("alice"), ""); len(list.Conversations) != 2 {
		t.Fatalf("一覧が違う: %+v", list)
	}
	if history := s.mustHistory("alice", "bob"); len(history) != 2 {
		t.Fatalf("履歴が違う: %+v", history)
	}

	// 記録は、上限の超過として、数える単位の種類、利用者、送信元とともに残る。本文は、記録されない。
	events := s.eventsOf("limit_exceeded")
	if len(events) != 2 || events[0]["limit"] != "message_send_per_user" || events[0]["user_id"] != aliceID || events[0]["source"] != "127.0.0.1" {
		t.Fatalf("上限の超過の記録が違う: %v", events)
	}
	if strings.Contains(s.logs.String(), marker) {
		t.Fatal("ログに、本文が含まれる")
	}

	// 定めた時間が過ぎると、再び受け付けられる。
	s.clock.advance(time.Minute)
	s.mustSend("alice", "bob", "after a minute")
}

const fixedSendID = "0c1d2e3f-4a5b-4c6d-8e7f-8091a2b3c4d5"

var errInjected = errors.New("injected")

// CH-18: ほかの理由で拒否された送信と、保管済みのメッセージの送り直しは、数えない。
// 保管を完了できなかった送信は、数える。
func TestLimit_MessageSendCounting(t *testing.T) {
	failing := &failBeforeCommit{}
	s := startServer(t,
		withLimits(func(r *domain.LimitRules) { r.MessageSendPerUser = domain.LimitRule{Count: 3, Window: time.Minute} }),
		withTransactor(func(inner port.Transactor) port.Transactor {
			failing.inner = inner
			return failing
		}))

	sent := s.mustSendWithID("alice", "bob", fixedSendID, "one") // 1回目
	for i := 0; i < 5; i++ {
		requireError(t, s.send("alice", "bob", newSendID(t), ""), http.StatusBadRequest, "invalid_body")
		requireError(t, s.send("alice", "nobody", newSendID(t), "x"), http.StatusNotFound, "not_found")
		requireError(t, s.send("alice", "carol", fixedSendID, "x"), http.StatusBadRequest, "invalid_input")
		if again := s.mustSendWithID("alice", "bob", fixedSendID, "one"); !sameMessage(again, sent) {
			t.Fatal("送り直しの応答が違う")
		}
	}
	failing.err = errInjected
	requireError(t, s.send("alice", "bob", newSendID(t), "will fail"), http.StatusInternalServerError, "internal") // 2回目
	failing.err = nil
	s.mustSend("alice", "bob", "two") // 3回目
	requireRateLimited(t, s.send("alice", "bob", newSendID(t), "over"))
}
