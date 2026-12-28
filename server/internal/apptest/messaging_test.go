package apptest

import (
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// sentAtLayout は、送信の日時の形。協定世界時の、RFC 3339 の形(ミリ秒まで)である。
const sentAtLayout = "2006-01-02T15:04:05.000Z"

// CNV-02、CNV-05、MSG-05〜07、MSG-15: 最初のメッセージで、会話が成立する。送信の2つの形と、完了の応答、履歴。
func TestSendAndReadHistory(t *testing.T) {
	e := newChatEnv(t)

	// 会話を求めただけでは、成立しない。
	if id := e.findConversation(e.alice, e.bob.handle); id != "" {
		t.Fatalf("送信の前に、会話が成立している: %s", id)
	}
	if id := e.findConversation(e.alice, e.bob.handle); id != "" {
		t.Fatalf("会話を求めただけで、成立した: %s", id)
	}

	// 相手を指定する形。本文は、受け取った通りに保管する(揃えない)。
	const body = "  こんにちは\n\t😀  \n"
	before := time.Now().UTC().Truncate(time.Millisecond)
	first := e.mustSendTo(e.alice, e.bob.handle, body)
	after := time.Now().UTC()
	if first.Position != 1 || first.SenderID != e.alice.id || first.Body != body {
		t.Errorf("完了の応答が違う: %+v", first)
	}
	// 送信の日時は、システムが、要求を受け付けた時点である。
	sentAt, err := time.Parse(sentAtLayout, first.SentAt)
	if err != nil {
		t.Fatalf("送信の日時の形が違う: %q", first.SentAt)
	}
	if sentAt.Before(before) || sentAt.After(after) {
		t.Errorf("送信の日時が、要求の間にない: %v(%v から %v)", sentAt, before, after)
	}

	// 成立した会話は、どちらの参加者からも、同じ識別子で求められる。
	conv := e.findConversation(e.alice, e.bob.handle)
	if conv == "" || conv != first.ConversationID {
		t.Fatalf("会話の識別子が違う: %q、完了の応答は %q", conv, first.ConversationID)
	}
	if got := e.findConversation(e.bob, e.alice.handle); got != conv {
		t.Errorf("相手から求めた会話が違う: %q", got)
	}
	// ほかの相手との会話は、成立していない。
	if got := e.findConversation(e.alice, e.carol.handle); got != "" {
		t.Errorf("送っていない相手との会話が、成立している: %q", got)
	}

	// 会話を指定する形。
	second := e.mustSendIn(e.bob, conv, "返信")
	if second.ConversationID != conv || second.Position != 2 || second.SenderID != e.bob.id {
		t.Errorf("会話を指定する送信の応答が違う: %+v", second)
	}
	// MSG-06: 成立している相手への、相手を指定する送信は、その会話へのメッセージとして扱う。
	third := e.mustSendTo(e.bob, e.alice.handle, "相手を指定した、2通目")
	if third.ConversationID != conv || third.Position != 3 {
		t.Errorf("成立している相手への送信の応答が違う: %+v", third)
	}

	// 履歴は、順序の昇順であり、完了の応答と、同じ内容である。
	for _, actor := range []user{e.alice, e.bob} {
		msgs, hasMore := e.history(actor, conv, "")
		wantPositions(t, msgs, 1, 3)
		if hasMore {
			t.Errorf("より古いメッセージが、残っていることになっている")
		}
		for i, want := range []message{first, second, third} {
			if msgs[i] != want {
				t.Errorf("履歴の %d 件目が、完了の応答と違う: got %+v, want %+v", i+1, msgs[i], want)
			}
		}
	}
}

// MSG-13: 保管したメッセージを、会話の2人の、すべての接続に届ける。送信者の、別の接続を含む。参加者でない利用者の接続には、届けない。
func TestDeliveryRecipients(t *testing.T) {
	e := newChatEnv(t)
	alice1, alice2 := e.stream(e.alice), e.stream(e.alice)
	bob := e.stream(e.bob)
	carol := e.stream(e.carol)

	sent := e.mustSendTo(e.alice, e.bob.handle, "alice から bob へ")
	for name, conn := range map[string]*websocket.Conn{"送信者の接続": alice1, "送信者の、別の接続": alice2, "相手の接続": bob} {
		// 届ける内容は、参加者の2人と、完了の応答と同じメッセージである。
		got := receiveDelivery(t, conn)
		if got.Message != sent {
			t.Errorf("%sに届いた内容が違う: got %+v, want %+v", name, got.Message, sent)
		}
		if ids := got.ParticipantIDs; len(ids) != 2 || !slices.Contains(ids, e.alice.id) || !slices.Contains(ids, e.bob.id) {
			t.Errorf("%sに届いた参加者が違う: %v", name, ids)
		}
	}

	// 参加者でない carol には、届いていない。carol が次に受け取るのは、carol が参加する会話のメッセージである。
	toCarol := e.mustSendTo(e.bob, e.carol.handle, "bob から carol へ")
	if got := receive(t, carol); got != toCarol {
		t.Errorf("参加者でない利用者の接続に、届いた: %+v", got)
	}
	if got := receive(t, bob); got != toCarol {
		t.Errorf("送信者の接続に届いた内容が違う: %+v", got)
	}
	// alice には、bob と carol の会話のメッセージは、届いていない。
	reply := e.mustSendIn(e.bob, sent.ConversationID, "bob から alice へ")
	for _, conn := range []*websocket.Conn{alice1, alice2} {
		if got := receive(t, conn); got != reply {
			t.Errorf("参加者でない利用者の接続に、届いた: %+v", got)
		}
	}
}

// MSG-08: 同じ送信者の、同じ送信の識別子の送信は、新たに保管も配信もせず、既に保管したメッセージについて、完了を示す。
// 会話、相手、本文が異なっても、同じ送信として扱う。
func TestSameSend(t *testing.T) {
	e := newChatEnv(t)
	alice := e.stream(e.alice)
	sendID := newUUID(t)

	first := e.sendTo(e.alice, e.bob.handle, sendID, "最初の本文")
	sent := mustMessage(t, first)
	if got := receive(t, alice); got != sent {
		t.Fatalf("配信の内容が違う: %+v", got)
	}

	// 同じ本文。変えた本文。会話を指定する形。別の相手。どれも、最初のメッセージの完了を、同じ応答で示す。
	for name, resp := range map[string]response{
		"同じ本文の送り直し": e.sendTo(e.alice, e.bob.handle, sendID, "最初の本文"),
		"本文を変えた送信":  e.sendTo(e.alice, e.bob.handle, sendID, "変えた本文"),
		"会話を指定する形":  e.sendIn(e.alice, sent.ConversationID, sendID, "変えた本文"),
		"別の相手への送信":  e.sendTo(e.alice, e.carol.handle, sendID, "別の相手"),
	} {
		if resp != first {
			t.Errorf("%sの応答が、最初の完了と違う: %d %s", name, resp.status, resp.body)
		}
	}
	// 別の相手との会話は、成立していない(CNV-05)。
	if got := e.findConversation(e.alice, e.carol.handle); got != "" {
		t.Errorf("同じ送信を、別の相手に送って、会話が成立した: %q", got)
	}

	// 同じ送信者の、新しい送信の識別子は、別の送信である。送信者が異なれば、同じ送信の識別子でも、別の送信である。
	second := e.mustSendTo(e.alice, e.bob.handle, "2通目")
	byBob := mustMessage(t, e.sendTo(e.bob, e.alice.handle, sendID, "bob の送信"))
	if second.Position != 2 || byBob.Position != 3 {
		t.Errorf("別の送信の順序が違う: %d、%d", second.Position, byBob.Position)
	}
	// 重複は、配信していない。alice が次に受け取るのは、2通目である。
	if got := receive(t, alice); got != second {
		t.Errorf("重複を、配信した: %+v", got)
	}
	msgs, _ := e.history(e.alice, sent.ConversationID, "")
	wantPositions(t, msgs, 1, 3)
	if msgs[0] != sent {
		t.Errorf("最初に保管したメッセージが、変わっている: %+v", msgs[0])
	}
}

// MSG-08: 同じ送信の識別子を持つ要求が、同時に届いても、保管するメッセージは、1つであり、配信も、1回である。
func TestConcurrentSameSend(t *testing.T) {
	e := newChatEnv(t)
	bob := e.stream(e.bob)
	sendID := newUUID(t)

	const n = 8
	responses := make([]response, n)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			responses[i] = e.sendTo(e.alice, e.bob.handle, sendID, "同時の、同じ送信")
		}()
	}
	wg.Wait()

	sent := mustMessage(t, responses[0])
	for i, resp := range responses {
		if resp != responses[0] {
			t.Errorf("%d 件目の応答が違う: %d %s", i, resp.status, resp.body)
		}
	}
	msgs, _ := e.history(e.alice, sent.ConversationID, "")
	wantPositions(t, msgs, 1, 1)

	if got := receive(t, bob); got != sent {
		t.Errorf("配信の内容が違う: %+v", got)
	}
	next := e.mustSendTo(e.alice, e.bob.handle, "次の送信")
	if got := receive(t, bob); got != next {
		t.Errorf("同じ送信を、2回以上、配信した: %+v", got)
	}
}

// CNV-05: 双方が、同時に、最初のメッセージを送ると、1つの会話が成立し、両方のメッセージが、その会話に入る。
func TestConcurrentFirstMessages(t *testing.T) {
	e := newChatEnv(t)
	var fromAlice, fromBob response
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); fromAlice = e.sendTo(e.alice, e.bob.handle, newUUID(t), "alice から") }()
	go func() { defer wg.Done(); fromBob = e.sendTo(e.bob, e.alice.handle, newUUID(t), "bob から") }()
	wg.Wait()

	a, b := mustMessage(t, fromAlice), mustMessage(t, fromBob)
	if a.ConversationID != b.ConversationID {
		t.Fatalf("会話が、2つ成立した: %s と %s", a.ConversationID, b.ConversationID)
	}
	if a.Position+b.Position != 3 || a.Position == b.Position {
		t.Errorf("順序が違う: %d と %d", a.Position, b.Position)
	}
	msgs, hasMore := e.history(e.bob, a.ConversationID, "")
	wantPositions(t, msgs, 1, 2)
	if hasMore {
		t.Errorf("より古いメッセージが、残っていることになっている")
	}
}

// MSG-15: メッセージが50件の会話では、最初の応答が、50件と、残っていないことを示す。51件の会話では、最初の応答が、
// 新しい側の50件と、残っていることを示し、次の応答が、最も古い1件と、残っていないことを示す。
func TestHistoryPages(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob.handle, "1件目").ConversationID
	for i := 2; i <= 50; i++ {
		e.mustSendIn(e.bob, conv, strconv.Itoa(i)+"件目")
	}

	msgs, hasMore := e.history(e.alice, conv, "")
	wantPositions(t, msgs, 1, 50)
	if hasMore {
		t.Errorf("50件の会話で、残っていることになっている")
	}

	e.mustSendIn(e.alice, conv, "51件目")
	msgs, hasMore = e.history(e.alice, conv, "")
	wantPositions(t, msgs, 2, 50)
	if !hasMore {
		t.Errorf("51件の会話で、残っていないことになっている")
	}
	if msgs[49].Body != "51件目" {
		t.Errorf("最新のメッセージが、末尾にない: %q", msgs[49].Body)
	}

	// 取得したうちの、最も古いメッセージを指定して、続きを求める。
	msgs, hasMore = e.history(e.alice, conv, strconv.FormatInt(msgs[0].Position, 10))
	wantPositions(t, msgs, 1, 1)
	if hasMore {
		t.Errorf("続きで、残っていることになっている")
	}
	if msgs[0].Body != "1件目" {
		t.Errorf("最も古いメッセージが違う: %q", msgs[0].Body)
	}

	// MSG-17: 起点が、その会話のメッセージに当たらない(存在しない、形式が正しくない)要求は、同じ応答で拒否する。
	target := "/api/conversations/" + conv + "/messages?before="
	for _, before := range []string{"52", "999999", "0", "-1", "", "abc", "1.0", "%201", "1%20", "%2B1", "99999999999999999999"} {
		wantError(t, e.do("GET", target+before, e.alice, ""), http.StatusBadRequest, "invalid_input")
	}
}
