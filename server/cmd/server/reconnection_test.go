package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// 「切断からの復帰」の、サーバーの振る舞いのテストである(仕様 RC-07、RC-08、RC-13)。

// RC-08、RC-13: after を添えると、その連番より後のメッセージを、古い方から1回分返し、続きの有無を、hasNewer で示す。
// 切断中のメッセージが、0件、50件、51件、101件の場合、取得は、1回、1回、2回、3回で、欠けも、重複もない。
// 応答は、hasNewer だけを含む(通信の形式の MessageList)。
func TestHistory_After(t *testing.T) {
	for _, tt := range []struct {
		missed, pages int
	}{
		{0, 1}, {50, 1}, {51, 2}, {101, 3},
	} {
		t.Run(strconv.Itoa(tt.missed), func(t *testing.T) {
			s := startServer(t)
			known := s.mustSendMany("alice", "bob", 2)
			missed := s.mustSendMany("bob", "alice", tt.missed)

			var got []openapi.Message
			after := known[len(known)-1].Seq
			for pages := 1; ; pages++ {
				page := s.historyPageFrom(s.as("alice"), "bob", fmt.Sprintf("?after=%d", after))
				if page.HasNewer == nil || page.HasOlder != nil {
					t.Fatalf("応答の項目が違う: hasOlder=%v、hasNewer=%v", page.HasOlder, page.HasNewer)
				}
				if len(page.Messages) > domain.HistoryPageSize {
					t.Fatalf("1回分を超えて返した: %d", len(page.Messages))
				}
				got = append(got, page.Messages...)
				if !*page.HasNewer {
					if pages != tt.pages {
						t.Fatalf("取得の回数が違う: %d", pages)
					}
					break
				}
				after = page.Messages[len(page.Messages)-1].Seq
			}
			if len(got) != len(missed) {
				t.Fatalf("件数が違う: %d", len(got))
			}
			for i := range missed {
				if !sameMessage(got[i], missed[i]) {
					t.Fatalf("%d件目が違う: %+v", i, got[i])
				}
			}
		})
	}
}

// RC-13: after=0 は、最初のメッセージから返す。成立していない会話は、空の一覧を返す。
func TestHistory_AfterZero(t *testing.T) {
	s := startServer(t)
	sent := s.mustSendMany("alice", "bob", 2)

	page := s.historyPageFrom(s.as("bob"), "alice", "?after=0")
	if len(page.Messages) != 2 || !sameMessage(page.Messages[0], sent[0]) || flag(page.HasNewer) {
		t.Fatalf("応答が違う: %+v", page)
	}
	empty := s.historyPageFrom(s.as("alice"), "carol", "?after=0")
	if len(empty.Messages) != 0 || empty.HasNewer == nil || *empty.HasNewer {
		t.Fatalf("成立していない会話の応答が違う: %+v", empty)
	}
}

// RC-13、CH-14: 形式が正しくない after と、before との併用は、相手の指定の確認より先に、invalid_input で拒否され、
// 相手の特定の上限に、数えられない。
func TestPositions_AfterValidation(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.PeerLookupPerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	alice := s.as("alice")
	s.mustSend("alice", "bob", "hello") // 相手の特定の上限に、1回と数える(成立していない会話への送信)

	invalid := []string{"", "-1", "-0", "+1", "00", "01", "1.5", "0.0", "1e3", "9223372036854775808", " 1", "1'", "1;", "1--", "1' OR '1'='1", "abc"}
	for _, value := range invalid {
		for _, peer := range []string{"bob", "nobody", "alice", "no%20such"} {
			resp := s.do(http.MethodGet, messagesPath(peer)+"?after="+url.QueryEscape(value), alice.header(), nil)
			requireError(t, resp, http.StatusBadRequest, "invalid_input")
			requireNoInternals(t, resp)
		}
	}
	for _, query := range []string{"?after=1&after=2", "?before=5&after=1", "?after=1&before=5", "?before=5&after="} {
		for _, peer := range []string{"bob", "nobody"} {
			resp := s.do(http.MethodGet, messagesPath(peer)+query, alice.header(), nil)
			requireError(t, resp, http.StatusBadRequest, "invalid_input")
			requireNoInternals(t, resp)
		}
	}

	// 位置の形式による拒否は、相手の特定の上限に数えられていない(上限に、既に達している)。
	requireRateLimited(t, s.historyFrom(alice, "carol"))
	if got := len(s.eventsOf("limit_exceeded")); got != 1 {
		t.Fatalf("上限の超過の記録の数が違う: %d", got)
	}
}

// RC-13、CH-15: carol は、after にどの値を指定しても、alice と bob の会話のメッセージを取得できない。
// 応答は、相手が居ない場合と、同じである。
func TestPositions_AfterDoesNotRevealOtherConversations(t *testing.T) {
	s := startServer(t)
	carol := s.as("carol")
	s.mustSendMany("alice", "bob", 3)
	s.mustSend("carol", "bob", "carol to bob")

	ab := s.conversationID("alice", "bob")
	for _, after := range []string{"0", "1", "3", "9223372036854775807"} {
		for _, peer := range []string{"alice", "bob"} {
			page := s.historyPageFrom(carol, peer, "?after="+after)
			for _, m := range page.Messages {
				if m.ConversationId == ab {
					t.Fatalf("参加していない会話のメッセージを、取得した: %+v", m)
				}
			}
		}
		withNone := s.do(http.MethodGet, messagesPath("nobody")+"?after="+after, carol.header(), nil)
		requireError(t, withNone, http.StatusNotFound, "not_found")
	}
}

// RC-02: サーバーは、受信を開始できたことの知らせの後、間隔ごとに、定期の知らせを、繰り返し届ける。
// 定期の知らせは、種類のほかの項目を持たない。その間の配信も、届く。
func TestRealtime_Keepalive(t *testing.T) {
	s := startServer(t, withKeepalive(50*time.Millisecond))
	alice := s.connect("alice") // 最初のイベントが ready であることは、connect が確かめる

	for range 3 {
		if ev := alice.nextIncludingKeepalive(); string(ev.Raw) != `{"type":"keepalive"}` {
			t.Fatalf("定期の知らせではない: %s", ev.Raw)
		}
	}
	sent := s.mustSend("bob", "alice", "hello")
	for {
		ev := alice.nextIncludingKeepalive()
		if ev.Type == "keepalive" {
			continue
		}
		if ev.Type != "message" || !sameMessage(ev.Message, sent) {
			t.Fatalf("配信が届かない: %s", ev.Raw)
		}
		break
	}
	// 最初のメッセージによる、成立のときのプレゼンスの配信(ADR-040)は、読み飛ばす。
	ev := alice.nextIncludingKeepalive()
	for ev.Type == "presence" {
		ev = alice.nextIncludingKeepalive()
	}
	if ev.Type != "keepalive" {
		t.Fatalf("配信の後に、定期の知らせが続かない: %s", ev.Raw)
	}
}

// RC-07: 同じログイン状態の、2つの接続(切断の前の接続が、サーバーの側に残っている場合)には、同じ配信が届く。
// 端末が閉じた接続の後に、確立し直した接続にも、届く。
func TestRealtime_ReconnectWithSameSession(t *testing.T) {
	s := startServer(t)
	b := s.as("alice")
	remaining := s.connectAs(b)
	closed := s.connectAs(b)
	closed.close()
	again := s.connectAs(b)

	sent := s.mustSend("bob", "alice", "hello")
	remaining.requireNext(sent)
	again.requireNext(sent)
}

// RC-06、RC-23: 接続していたログイン状態が、ログアウトで無効になると、接続は閉じられ、同じブラウザからの再接続の試みは、
// 認証の拒否を受け、記録される。
func TestRealtime_ReconnectAfterLogoutIsRejectedAndRecorded(t *testing.T) {
	s := startServer(t)
	b := s.newBrowser("alice")
	conn := s.connectAs(b)

	if resp := s.logout(b); resp.Status != http.StatusNoContent && resp.Status != http.StatusOK {
		t.Fatalf("ログアウトが完了しない: %d", resp.Status)
	}
	conn.requireSessionEnded()

	before := len(s.eventsOf("authentication_rejected"))
	s.requireRejectedDial(b, http.StatusUnauthorized, "unauthenticated")
	if got := len(s.eventsOf("authentication_rejected")) - before; got != 1 {
		t.Fatalf("再接続の試みの、認証の拒否の記録の数が違う: %d", got)
	}
}
