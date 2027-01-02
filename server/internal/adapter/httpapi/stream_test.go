package httpapi

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// serve は、ハンドラーを、テストのためのサーバーで、待ち受ける。
func (f *fixture) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(f.handler)
	t.Cleanup(srv.Close)
	// 配信の接続を、先に閉じさせる(後から登録した処理が、先に動く)。
	t.Cleanup(f.handler.Close)
	return srv
}

// dial は、配信の接続を開く。宛てた名前は、受け付ける名前にする。
func dial(t *testing.T, srv *httptest.Server, target string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	return dialCountingPings(t, srv, target, header, nil)
}

// dialCountingPings は、dial と同じく、接続を開き、届いた Ping を、pings に数える。Ping には、読んでいる間だけ、応じる。
func dialCountingPings(t *testing.T, srv *httptest.Server, target string, header http.Header, pings *atomic.Int64) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, srv.URL+target, &websocket.DialOptions{
		Host: testHost, HTTPHeader: header,
		OnPingReceived: func(context.Context, []byte) bool {
			if pings != nil {
				pings.Add(1)
			}
			return true
		},
	})
	if err == nil {
		t.Cleanup(func() { _ = conn.CloseNow() })
	}
	return conn, resp, err
}

// mustDial は、配信の接続を開き、登録された口を返す。
func (f *fixture) mustDial(t *testing.T, srv *httptest.Server, token string) (*websocket.Conn, inport.DeliverySink) {
	t.Helper()
	return f.mustDialCountingPings(t, srv, token, nil)
}

// mustDialCountingPings は、mustDial と同じく、接続を開き、届いた Ping を、pings に数える。
func (f *fixture) mustDialCountingPings(t *testing.T, srv *httptest.Server, token string, pings *atomic.Int64) (*websocket.Conn, inport.DeliverySink) {
	t.Helper()
	conn, _, err := dialCountingPings(t, srv, "/api/stream", http.Header{"Cookie": {"__Host-chat-session=" + token}}, pings)
	if err != nil {
		t.Fatalf("配信の接続を、開けない: %v", err)
	}
	return conn, waitFor(t, f.subscribe.sinks, "登録")
}

// readText は、接続から、テキストのメッセージを、1件読む。
func readText(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("メッセージを、読めない: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("テキストでない: %v", typ)
	}
	return string(data)
}

func output(position int64, body string) inport.DeliveryOutput {
	return inport.DeliveryOutput{
		Message: &inport.MessageDeliveryOutput{
			Participants: [2]string{"alice", "bob"},
			Message: inport.MessageOutput{
				ConversationID: convID,
				Position:       position,
				Sender:         "bob",
				SentAt:         time.Date(2026, 12, 27, 12, 30, 45, 120000000, time.UTC),
				Body:           body,
			},
		},
	}
}

// presenceOutput は、プレゼンスの変化を、届ける内容にする。
func presenceOutput(user string, online bool, revision uint64) inport.DeliveryOutput {
	return inport.DeliveryOutput{Presence: &inport.PresenceDeliveryOutput{
		UserID: user, PresenceOutput: inport.PresenceOutput{Online: online, Revision: revision},
	}}
}

// MSG-13: 配信の接続。資格は、Cookie から取り出す。口に渡された内容を、参加者とともに、1件ずつ、テキストで書き込む。
func TestStreamDeliversMessages(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, sink := f.mustDial(t, srv, "alice")
	if in := f.subscribe.lastInput(); in != (inport.SubscribeInput{Caller: inport.Caller{Token: "alice", Source: "127.0.0.1"}}) {
		t.Errorf("入力が違う: %+v", in)
	}

	sink.Deliver(output(1, "1件目\n<b>"))
	sink.Deliver(output(2, "2件目"))
	want := `{"participantIds":["alice","bob"],"message":{"conversationId":"` + convID + `","position":1,"senderId":"bob","sentAt":"2026-12-27T12:30:45.120Z","body":"1件目\n<b>"}}`
	if got := readText(t, conn); got != want {
		t.Errorf("1件目が違う:\n got  %s\n want %s", got, want)
	}
	if got := readText(t, conn); !strings.Contains(got, `"position":2`) {
		t.Errorf("2件目が違う: %s", got)
	}
}

// PRES-04: プレゼンスの変化を、メッセージと同じ待ち行列で、渡された順に、書き込む。届けるものがない内容は、書かない。
func TestStreamDeliversPresence(t *testing.T) {
	f := newFixture(t)
	conn, sink := f.mustDial(t, f.serve(t), "alice")
	sink.Deliver(output(1, "前"))
	sink.Deliver(presenceOutput("bob", true, 7))
	sink.Deliver(inport.DeliveryOutput{})
	sink.Deliver(presenceOutput("bob", false, 18446744073709551615))
	sink.Deliver(output(2, "後"))
	for i, want := range []string{
		`"position":1,`, `{"presence":{"userId":"bob","online":true,"revision":7}}`,
		`{"presence":{"userId":"bob","online":false,"revision":18446744073709551615}}`, `"position":2,`,
	} {
		if got := readText(t, conn); got != want && (want[0] == '{' || !strings.Contains(got, want)) {
			t.Errorf("%d 件目が違う:\n got  %s\n want %s", i+1, got, want)
		}
	}
}

// 待ち行列の大きさを超える数のメッセージも、端末が読み進めていれば、すべて届く。
func TestStreamDeliversMoreThanQueueSize(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, sink := f.mustDial(t, srv, "alice")
	for i := int64(1); i <= 3*streamQueueSize; i++ {
		sink.Deliver(output(i, "本文"))
		if got := readText(t, conn); !strings.Contains(got, `"position":`+itoa(i)+`,`) {
			t.Fatalf("%d 件目が違う: %s", i, got)
		}
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for ; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}

// AUTH-03: 登録が拒否された場合は、接続を受け付けずに、拒否の応答を返す。
func TestStreamRejectedBySubscribe(t *testing.T) {
	f := newFixture(t)
	f.subscribe.err = inport.Rejection{Reason: inport.ReasonLoginRequired}
	srv := f.serve(t)
	_, resp, err := dial(t, srv, "/api/stream", nil)
	if err == nil {
		t.Fatal("接続が、成り立った")
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("応答が違う: %v %v", resp, err)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != `{"error":"login_required"}` {
		t.Errorf("本体が違う: %s", body)
	}
}

// 端末が、接続を閉じると、切れたことと、待ち終えたことを知らせる。その後に、口に渡されても、止まらない。
func TestStreamNotifiesWhenClientCloses(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, sink := f.mustDial(t, srv, "alice")
	other, otherSink := f.mustDial(t, srv, "bob")

	_ = conn.Close(websocket.StatusNormalClosure, "")
	if actor := f.subscribe.waitReleased(t); actor != "alice" {
		t.Errorf("知らせた接続が違う: %q", actor)
	}
	for i := int64(0); i < 3*streamQueueSize; i++ {
		sink.Deliver(output(i, "切れた後"))
	}

	// ほかの接続は、続く。
	otherSink.Deliver(output(1, "ほかの接続"))
	if got := readText(t, other); !strings.Contains(got, "ほかの接続") {
		t.Errorf("ほかの接続に、届かない: %s", got)
	}
}

// 端末が、接続を、手順を踏まずに切った場合も、切れたことと、待ち終えたことを知らせる。
func TestStreamNotifiesWhenClientDrops(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, _ := f.mustDial(t, srv, "alice")
	_ = conn.CloseNow()
	f.subscribe.waitReleased(t)
}

// PRES-01、PRES-02: 接続を受け付けると、成り立ったことを、切れると、切れたことを知らせ、返された時点まで待って、
// もう1度、知らせる。返された時点より前には、知らせない。
func TestStreamNotifications(t *testing.T) {
	f := newFixture(t)
	f.subscribe.releaseAfter = 300 * time.Millisecond
	conn, _ := f.mustDial(t, f.serve(t), "alice")
	established := waitFor(t, f.subscribe.established, "成り立ったことの知らせ")
	if len(f.subscribe.disconnected) != 0 {
		t.Fatalf("通じている接続で、切れたことを知らせた")
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
	disconnected := waitFor(t, f.subscribe.disconnected, "切れたことの知らせ")
	released := waitFor(t, f.subscribe.released, "待ち終えたことの知らせ")
	if established.at.After(disconnected.at) || released.at.Before(disconnected.releaseAt) {
		t.Errorf("知らせの時点が違う: 成り立った %v、切れた %v、やめる時点 %v、待ち終えた %v",
			established.at, disconnected.at, disconnected.releaseAt, released.at)
	}
	for _, one := range []notification{established, disconnected, released} {
		// 渡す文脈は、接続が終わった後も、サーバーが停止するまで、終わらない。
		if one.token != "alice" || one.ctx.Err() != nil {
			t.Errorf("知らせの内容が違う: %q %v", one.token, one.ctx.Err())
		}
	}
	if len(f.subscribe.established)+len(f.subscribe.disconnected)+len(f.subscribe.released) != 0 {
		t.Errorf("重ねて、知らせた")
	}
	f.handler.Close()
	if released.ctx.Err() == nil {
		t.Errorf("サーバーが停止しても、文脈が、終わらない")
	}
}

// PRES-03: サーバーが停止する時は、数えるのをやめる時点を待つのをやめ、以後の知らせを、呼ばない。
func TestStreamStopsWaitingWhenHandlerCloses(t *testing.T) {
	// serve は、要求を受けた処理が終わったことを、returned に知らせる。
	serve := func(t *testing.T, f *fixture) (srv *httptest.Server, returned chan struct{}) {
		returned = make(chan struct{}, 1)
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f.handler.ServeHTTP(w, r)
			returned <- struct{}{}
		}))
		t.Cleanup(srv.Close)
		t.Cleanup(f.handler.Close)
		return srv, returned
	}
	t.Run("待つ間", func(t *testing.T) {
		f := newFixture(t)
		f.subscribe.releaseAfter = time.Hour
		srv, returned := serve(t, f)
		conn, _ := f.mustDial(t, srv, "alice")
		_ = conn.CloseNow()
		waitFor(t, f.subscribe.disconnected, "切れたことの知らせ")
		f.handler.Close()
		waitFor(t, returned, "待つのをやめること")
		if len(f.subscribe.released) != 0 {
			t.Errorf("停止する時に、待ち終えたことを知らせた")
		}
	})
	t.Run("接続が通じている間", func(t *testing.T) {
		f := newFixture(t)
		srv, returned := serve(t, f)
		f.mustDial(t, srv, "alice")
		waitFor(t, f.subscribe.established, "成り立ったことの知らせ")
		f.handler.Close()
		waitFor(t, returned, "終わること")
		if len(f.subscribe.disconnected)+len(f.subscribe.released) != 0 {
			t.Errorf("停止する時に、切れたことか、待ち終えたことを知らせた")
		}
	})
}

// サーバーが停止する時に、配信の接続を閉じる。
func TestStreamClosesWhenHandlerCloses(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	alice, _ := f.mustDial(t, srv, "alice")
	bob, _ := f.mustDial(t, srv, "bob")

	f.handler.Close()
	f.handler.Close()
	for _, conn := range []*websocket.Conn{alice, bob} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if _, _, err := conn.Read(ctx); err == nil || websocket.CloseStatus(err) == statusSessionEnded {
			t.Errorf("接続が、閉じていないか、ログイン状態の終わりの符号が付いている: %v", err)
		}
		cancel()
	}
}

// handshakeHeaders は、接続を切り替える要求の、ヘッダーを添える。
func handshakeHeaders(r *http.Request) *http.Request {
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	// 値は、16バイトを、base64 で表したものであれば、何でもよい。
	r.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(make([]byte, 16)))
	return r
}

// MSG-13、PRES-01: 接続の受け付けに失敗した場合は、成り立ったことを知らせず、切れたことを知らせる(登録が残らない)。応答は、符号だけである(CMN-02)。
func TestStreamHandshakeFailure(t *testing.T) {
	t.Run("接続を切り替える要求でない", func(t *testing.T) {
		f := newFixture(t)
		rec := f.do(as(request("GET", "/api/stream", ""), "alice"))
		wantError(t, rec, http.StatusBadRequest, "unreadable")
		wantDisconnectedOnce(t, f)
		if got := f.log.String(); got != "" {
			t.Errorf("拒否を、記録に書いた: %s", got)
		}
	})
	t.Run("版が違う", func(t *testing.T) {
		f := newFixture(t)
		r := handshakeHeaders(as(request("GET", "/api/stream", ""), "alice"))
		r.Header.Set("Sec-WebSocket-Version", "12")
		rec := f.do(r)
		wantError(t, rec, http.StatusBadRequest, "unreadable")
		wantDisconnectedOnce(t, f)
		// ライブラリが設定するヘッダーを、応答に含めない。
		if got := rec.Header().Get("Sec-WebSocket-Version"); got != "" {
			t.Errorf("ライブラリのヘッダーが、応答にある: %q", got)
		}
	})
	// ハンドラーの判定は通るが、ライブラリの、別の出所の検査が拒否する要求(Origin が、Host と一致しない)。
	t.Run("ライブラリの検査が、別の出所として拒否する", func(t *testing.T) {
		f := newFixture(t)
		r := handshakeHeaders(as(request("GET", "/api/stream", ""), "alice"))
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Origin", "http://evil.example")
		wantError(t, f.do(r), http.StatusForbidden, "forbidden")
		wantDisconnectedOnce(t, f)
	})
	// 接続を引き取れない場合は、処理の失敗である。
	t.Run("接続を引き取れない", func(t *testing.T) {
		f := newFixture(t)
		rec := f.do(handshakeHeaders(as(request("GET", "/api/stream", ""), "alice")))
		wantError(t, rec, http.StatusInternalServerError, "internal")
		wantDisconnectedOnce(t, f)
		if got := f.log.String(); !strings.Contains(got, "配信の接続") {
			t.Errorf("失敗を、記録に書いていない: %s", got)
		}
	})
}

// wantDisconnectedOnce は、成り立ったことを知らせずに、切れたことと、待ち終えたことを、1度ずつ、知らせたことを確かめる。
func wantDisconnectedOnce(t *testing.T, f *fixture) {
	t.Helper()
	if f.subscribe.callCount() != 1 {
		t.Fatalf("登録の回数が違う: %d", f.subscribe.callCount())
	}
	f.subscribe.waitReleased(t)
	if len(f.subscribe.established) != 0 {
		t.Errorf("受け付けに失敗した接続で、成り立ったことを知らせた")
	}
	if len(f.subscribe.disconnected)+len(f.subscribe.released) != 0 {
		t.Errorf("重ねて、知らせた")
	}
}

// 待ち行列は、64件までを持つ。いっぱいの場合は、待たずに、そのメッセージと、以後のメッセージを捨てて、あふれたことを知らせる。
func TestStreamSinkQueue(t *testing.T) {
	sink := newStreamSink()
	overflowed := func() bool {
		select {
		case <-sink.overflow:
			return true
		default:
			return false
		}
	}
	for i := int64(1); i <= streamQueueSize; i++ {
		sink.Deliver(output(i, "本文"))
	}
	if streamQueueSize != 64 || len(sink.queue) != 64 || overflowed() {
		t.Fatalf("64件で、あふれた: 待ち行列 %d件", len(sink.queue))
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		sink.Deliver(output(65, "本文"))
		sink.Deliver(output(66, "本文"))
	}()
	waitFor(t, done, "待たずに戻ること")
	if !overflowed() {
		t.Errorf("65件目で、あふれたことを、知らせない")
	}

	// あふれた後は、待ち行列が空いても、入れない(間のメッセージが欠けた並びを、届けないためである)。
	<-sink.queue
	sink.Deliver(output(67, "本文"))
	if len(sink.queue) != streamQueueSize-1 {
		t.Errorf("あふれた後に、待ち行列に入れた: %d件", len(sink.queue))
	}
}

// MSG-13: 待ち行列があふれた接続を閉じる。ほかの接続と、口を呼び出した側を、止めない。
func TestStreamOverflowClosesOnlyThatConnection(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	slow, slowSink := f.mustDial(t, srv, "alice")
	other, otherSink := f.mustDial(t, srv, "bob")

	// 読まない端末に、上限の長さの本文を、続けて渡す。口は、待たない。
	body := strings.Repeat("😀", 2000)
	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		for i := int64(1); i <= 10*streamQueueSize; i++ {
			slowSink.Deliver(output(i, body))
		}
	}()
	waitFor(t, delivered, "口が、待たずに戻ること")
	if actor := f.subscribe.waitReleased(t); actor != "alice" {
		t.Errorf("知らせた接続が違う: %q", actor)
	}
	if got := f.log.String(); !strings.Contains(got, "あふれた") || strings.Contains(got, "😀") || strings.Contains(got, "alice") || !strings.Contains(got, "source=127.0.0.1") {
		t.Errorf("記録が違う: %s", got)
	}

	// 閉じられた接続は、届いていた分を読み終えると、エラーになる。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		if _, _, err := slow.Read(ctx); err != nil {
			if ctx.Err() != nil || websocket.CloseStatus(err) == statusSessionEnded {
				t.Errorf("あふれた接続が、閉じていないか、ログイン状態の終わりの符号が付いている: %v", err)
			}
			break
		}
	}

	// ほかの接続は、続く。
	otherSink.Deliver(output(1, "ほかの接続"))
	if got := readText(t, other); !strings.Contains(got, "ほかの接続") {
		t.Errorf("ほかの接続に、届かない: %s", got)
	}
}

// readUntilClosed は、接続が閉じるまで読み、読めた数と、閉じた符号を返す。
func readUntilClosed(t *testing.T, conn *websocket.Conn) (count int, code websocket.StatusCode) {
	t.Helper()
	deliveries, heartbeats, code := countUntilClosed(t, conn)
	return deliveries + heartbeats, code
}

// countUntilClosed は、接続が閉じるまで読み、読めた配信と、合図の数と、閉じた符号を返す。
func countUntilClosed(t *testing.T, conn *websocket.Conn) (deliveries, heartbeats int, code websocket.StatusCode) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				t.Fatalf("接続が、閉じない")
			}
			return deliveries, heartbeats, websocket.CloseStatus(err)
		}
		if string(data) == heartbeatText {
			heartbeats++
		} else {
			deliveries++
		}
	}
}

// AUTH-26: 終わりを伝えられると、符号 4001 を付けて閉じ、切れたことを知らせる。ほかの接続は、続く。
func TestStreamTerminate(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, sink := f.mustDial(t, srv, "alice")
	other, otherSink := f.mustDial(t, srv, "bob")

	sink.Deliver(output(1, "終わりの前"))
	readText(t, conn)
	sink.Terminate()
	sink.Terminate()
	sink.Deliver(output(2, "終わりの後"))
	if count, code := readUntilClosed(t, conn); count != 0 || code != 4001 {
		t.Errorf("届いた数 %d、符号 %d", count, code)
	}
	if token := f.subscribe.waitReleased(t); token != "alice" {
		t.Errorf("知らせた接続が違う: %q", token)
	}
	otherSink.Deliver(output(1, "ほかの接続"))
	readText(t, other)
	if got := f.log.String(); got != "" {
		t.Errorf("記録に書いた: %s", got)
	}
}

// AUTH-26: 接続を受け付ける前に、終わりを伝えられていた場合も、符号を付けて閉じる。
func TestStreamTerminatedBeforeAccept(t *testing.T) {
	sink := newStreamSink()
	sink.Terminate()
	f := newFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		f.handler.serveStream(r, conn, sink, time.Now().Add(time.Hour))
	}))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.Dial(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count, code := readUntilClosed(t, conn); count != 0 || code != 4001 {
		t.Errorf("届いた数 %d、符号 %d", count, code)
	}
}

// AUTH-24、AUTH-26: 期限の時点に、メッセージが届かなくても、符号 4001 を付けて閉じる。過ぎた期限では、すぐに閉じる。
func TestStreamClosesAtExpiry(t *testing.T) {
	for name, left := range map[string]time.Duration{"期限まで待つ": 300 * time.Millisecond, "過ぎている": -time.Second} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.subscribe.expiresAt = time.Now().Add(left)
			conn, _ := f.mustDial(t, f.serve(t), "alice")
			_, code := readUntilClosed(t, conn)
			if code != 4001 {
				t.Errorf("符号が違う: %d", code)
			}
			if time.Now().Before(f.subscribe.expiresAt) {
				t.Errorf("期限より前に、閉じた")
			}
			f.subscribe.waitReleased(t)
		})
	}
}

// ADR-0011: 閉じる処理と、待ち行列の書き込みが重なっても、符号が、端末に届く。終わりを伝えられた場合と、期限の時点の、両方で確かめる。
// ADR-0018: 合図の書き込みと、Ping が、重なった場合も、同じである。
func TestStreamCloseCodeWhileWriting(t *testing.T) {
	body := strings.Repeat("😀", 2000)
	for _, tt := range []struct {
		name      string
		byExpiry  bool
		heartbeat time.Duration
		ping      time.Duration
	}{
		{name: "終わりを伝えられた", heartbeat: heartbeatInterval, ping: pingInterval},
		{name: "期限の時点", byExpiry: true, heartbeat: heartbeatInterval, ping: pingInterval},
		{name: "終わりを伝えられた、合図が重なる", heartbeat: 20 * time.Microsecond, ping: pingInterval},
		{name: "期限の時点、合図が重なる", byExpiry: true, heartbeat: 20 * time.Microsecond, ping: pingInterval},
		{name: "終わりを伝えられた、合図と Ping が重なる", heartbeat: 20 * time.Microsecond, ping: 20 * time.Microsecond},
		{name: "期限の時点、合図と Ping が重なる", byExpiry: true, heartbeat: 20 * time.Microsecond, ping: 20 * time.Microsecond},
	} {
		t.Run(tt.name, func(t *testing.T) {
			total := 0
			var pings atomic.Int64
			for i := range 20 {
				f := newFixture(t)
				f.handler.heartbeatInterval, f.handler.pingInterval = tt.heartbeat, tt.ping
				if tt.byExpiry {
					f.subscribe.expiresAt = time.Now().Add(time.Duration(20+i) * time.Millisecond)
				}
				conn, sink := f.mustDialCountingPings(t, f.serve(t), "alice", &pings)
				conn.SetReadLimit(-1)
				stop, stopped := make(chan struct{}), make(chan struct{})
				go func() {
					defer close(stopped)
					for n := int64(1); ; n++ {
						select {
						case <-stop:
							return
						default:
							// あふれさせずに、書き込みを続けさせる。
							if len(sink.(*streamSink).queue) < streamQueueSize/2 {
								sink.Deliver(output(n, body))
							}
						}
					}
				}()
				if !tt.byExpiry {
					go func() {
						time.Sleep(time.Duration(i) * time.Millisecond)
						sink.Terminate()
					}()
				}
				deliveries, heartbeats, code := countUntilClosed(t, conn)
				total += heartbeats
				close(stop)
				<-stopped
				if code != 4001 {
					t.Fatalf("%d 回目: 符号が、届かない: %d(配信 %d件、合図 %d件の後)", i+1, code, deliveries, heartbeats)
				}
			}
			if overlapped := tt.heartbeat < heartbeatInterval; overlapped != (total > 0) {
				t.Errorf("届いた合図の数が、想定と違う: %d", total)
			}
			if overlapped := tt.ping < pingInterval; overlapped != (pings.Load() > 0) {
				t.Errorf("届いた Ping の数が、想定と違う: %d", pings.Load())
			}
		})
	}
}

// AUTH-26: 終わりを伝えられた後は、待ち行列に残る内容も、合図も、書き込まない。書き込みの途中の1件だけは、届きうる。
func TestStreamDropsQueueOnTerminate(t *testing.T) {
	queue := make(chan inport.DeliveryOutput, 1)
	heartbeat := make(chan time.Time, 1)
	stop := make(chan struct{})
	close(stop)
	// 接続がなくても、書き込まないため、止まらない。
	for range 100 {
		if len(queue) == 0 {
			queue <- output(1, "残っていた内容")
		}
		if len(heartbeat) == 0 {
			heartbeat <- time.Time{}
		}
		writeStream(context.Background(), nil, queue, heartbeat, stop)
	}
}

// heartbeatText は、合図の内容。
const heartbeatText = `{}`

// ADR-0018: 配信がない間も、間隔ごとに、合図が届く。最初の合図は、接続を受け付けた時から、間隔だけ後である。
func TestStreamWritesHeartbeats(t *testing.T) {
	const interval = 50 * time.Millisecond
	f := newFixture(t)
	if f.handler.heartbeatInterval != 10*time.Second {
		t.Errorf("既定の間隔が違う: %v", f.handler.heartbeatInterval)
	}
	f.handler.heartbeatInterval = interval
	srv := f.serve(t)
	start := time.Now()
	conn, _ := f.mustDial(t, srv, "alice")
	for i := 1; i <= 3; i++ {
		if got := readText(t, conn); got != heartbeatText {
			t.Fatalf("%d 件目が、合図でない: %s", i, got)
		}
		if elapsed := time.Since(start); elapsed < time.Duration(i)*interval {
			t.Errorf("%d 件目が、間隔より早く届いた: %v", i, elapsed)
		}
	}
}

// ADR-0018: 合図は、配信とともに届く。待ち行列の大きさを超える数を書いても、あふれの判定に数えられず、配信は、欠けない。
func TestStreamHeartbeatsDoNotFillQueue(t *testing.T) {
	f := newFixture(t)
	f.handler.heartbeatInterval = time.Millisecond
	conn, sink := f.mustDial(t, f.serve(t), "alice")
	for i := range 2 * streamQueueSize {
		if got := readText(t, conn); got != heartbeatText {
			t.Fatalf("%d 件目が、合図でない: %s", i+1, got)
		}
	}
	for i := int64(1); i <= streamQueueSize; i++ {
		sink.Deliver(output(i, "本文"))
	}
	for i := int64(1); i <= streamQueueSize; {
		got := readText(t, conn)
		if got == heartbeatText {
			continue
		}
		if !strings.Contains(got, `"position":`+itoa(i)+`,`) {
			t.Fatalf("%d 件目の配信が違う: %s", i, got)
		}
		i++
	}
	// 配信の後も、合図が続く。
	if got := readText(t, conn); got != heartbeatText {
		t.Errorf("合図でない: %s", got)
	}
	if got := f.log.String(); got != "" {
		t.Errorf("記録に書いた: %s", got)
	}
}

// PRES-02、ADR-0018: Ping に応じない端末の接続を、待つ時間の後に、符号を付けずに閉じ、切れたことを知らせる。
// 合図の書き込みは、その間も、成功し続ける。
func TestStreamClosesUnresponsiveClient(t *testing.T) {
	const interval, timeout = 50 * time.Millisecond, 300 * time.Millisecond
	f := newFixture(t)
	if f.handler.pingInterval != 15*time.Second || f.handler.pingTimeout != 10*time.Second {
		t.Errorf("既定の値が違う: %v %v", f.handler.pingInterval, f.handler.pingTimeout)
	}
	f.handler.heartbeatInterval = 20 * time.Millisecond
	f.handler.pingInterval, f.handler.pingTimeout = interval, timeout
	srv := f.serve(t)
	start := time.Now()
	// 読まない端末は、Ping に応じない。接続は、開いたままである。
	conn, _ := f.mustDial(t, srv, "alice")
	disconnected := waitFor(t, f.subscribe.disconnected, "切れたことの知らせ")
	if elapsed := disconnected.at.Sub(start); elapsed < interval+timeout {
		t.Errorf("待つ時間より早く、閉じた: %v", elapsed)
	}
	waitFor(t, f.subscribe.released, "待ち終えたことの知らせ")
	deliveries, heartbeats, code := countUntilClosed(t, conn)
	if code != -1 {
		t.Errorf("符号が付いている: %d", code)
	}
	// 応答を待つ間も、合図は、書かれ続けている。
	if deliveries != 0 || heartbeats <= int(interval/f.handler.heartbeatInterval)+1 {
		t.Errorf("届いた数が違う: 配信 %d件、合図 %d件", deliveries, heartbeats)
	}
	if got := f.log.String(); got != "" {
		t.Errorf("記録に書いた: %s", got)
	}
}

// PRES-01、ADR-0018: Ping に応じる端末の接続は、待つ時間を超えて続いても、閉じない。配信が、届く。
func TestStreamKeepsResponsiveClient(t *testing.T) {
	const interval, timeout = 50 * time.Millisecond, time.Second
	f := newFixture(t)
	f.handler.pingInterval, f.handler.pingTimeout = interval, timeout
	srv := f.serve(t)
	var pings atomic.Int64
	start := time.Now()
	conn, sink := f.mustDialCountingPings(t, srv, "alice", &pings)
	time.AfterFunc(2*timeout, func() { sink.Deliver(output(1, "待つ時間の後")) })
	// 読んでいる間、Ping に応じる。
	if got := readText(t, conn); !strings.Contains(got, "待つ時間の後") {
		t.Errorf("配信が違う: %s", got)
	}
	// 前の Ping に応じたため、続けて送られている。間隔より多くは、送られない。
	if got, most := pings.Load(), int64(time.Since(start)/interval); got < 2 || got > most {
		t.Errorf("届いた Ping の数が違う: %d(多くとも %d)", got, most)
	}
	if len(f.subscribe.disconnected) != 0 {
		t.Errorf("応じる端末の接続で、切れたことを知らせた")
	}
}
