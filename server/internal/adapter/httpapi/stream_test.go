package httpapi

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, srv.URL+target, &websocket.DialOptions{Host: testHost, HTTPHeader: header})
	if err == nil {
		t.Cleanup(func() { _ = conn.CloseNow() })
	}
	return conn, resp, err
}

// mustDial は、配信の接続を開き、登録された口を返す。
func (f *fixture) mustDial(t *testing.T, srv *httptest.Server, token string) (*websocket.Conn, inport.DeliverySink) {
	t.Helper()
	conn, _, err := dial(t, srv, "/api/stream", http.Header{"Cookie": {"__Host-chat-session=" + token}})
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
		Participants: [2]string{"alice", "bob"},
		Message: inport.MessageOutput{
			ConversationID: convID,
			Position:       position,
			Sender:         "bob",
			SentAt:         time.Date(2026, 12, 27, 12, 30, 45, 120000000, time.UTC),
			Body:           body,
		},
	}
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

// 端末が、接続を閉じると、登録を解除する。解除の後に、口に渡されても、止まらない。
func TestStreamUnsubscribesWhenClientCloses(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, sink := f.mustDial(t, srv, "alice")
	other, otherSink := f.mustDial(t, srv, "bob")

	_ = conn.Close(websocket.StatusNormalClosure, "")
	if actor := waitFor(t, f.subscribe.unsubscribed, "登録の解除"); actor != "alice" {
		t.Errorf("解除した登録が違う: %q", actor)
	}
	for i := int64(0); i < 3*streamQueueSize; i++ {
		sink.Deliver(output(i, "解除の後"))
	}

	// ほかの接続は、続く。
	otherSink.Deliver(output(1, "ほかの接続"))
	if got := readText(t, other); !strings.Contains(got, "ほかの接続") {
		t.Errorf("ほかの接続に、届かない: %s", got)
	}
}

// 端末が、接続を、手順を踏まずに切った場合も、登録を解除する。
func TestStreamUnsubscribesWhenClientDrops(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	conn, _ := f.mustDial(t, srv, "alice")
	_ = conn.CloseNow()
	waitFor(t, f.subscribe.unsubscribed, "登録の解除")
}

// サーバーが停止する時に、配信の接続を閉じて、登録を解除する。
func TestStreamClosesWhenHandlerCloses(t *testing.T) {
	f := newFixture(t)
	srv := f.serve(t)
	alice, _ := f.mustDial(t, srv, "alice")
	bob, _ := f.mustDial(t, srv, "bob")

	f.handler.Close()
	f.handler.Close()
	waitFor(t, f.subscribe.unsubscribed, "登録の解除")
	waitFor(t, f.subscribe.unsubscribed, "登録の解除")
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

// MSG-13: 接続の受け付けに失敗した場合に、登録が残らない。応答は、符号だけである(CMN-02)。
func TestStreamHandshakeFailure(t *testing.T) {
	t.Run("接続を切り替える要求でない", func(t *testing.T) {
		f := newFixture(t)
		rec := f.do(as(request("GET", "/api/stream", ""), "alice"))
		wantError(t, rec, http.StatusBadRequest, "unreadable")
		wantUnsubscribedOnce(t, f)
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
		wantUnsubscribedOnce(t, f)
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
		wantUnsubscribedOnce(t, f)
	})
	// 接続を引き取れない場合は、処理の失敗である。
	t.Run("接続を引き取れない", func(t *testing.T) {
		f := newFixture(t)
		rec := f.do(handshakeHeaders(as(request("GET", "/api/stream", ""), "alice")))
		wantError(t, rec, http.StatusInternalServerError, "internal")
		wantUnsubscribedOnce(t, f)
		if got := f.log.String(); !strings.Contains(got, "配信の接続") {
			t.Errorf("失敗を、記録に書いていない: %s", got)
		}
	})
}

// wantUnsubscribedOnce は、登録が、1度だけ、解除されたことを確かめる。
func wantUnsubscribedOnce(t *testing.T, f *fixture) {
	t.Helper()
	if f.subscribe.callCount() != 1 {
		t.Fatalf("登録の回数が違う: %d", f.subscribe.callCount())
	}
	waitFor(t, f.subscribe.unsubscribed, "登録の解除")
	select {
	case <-f.subscribe.unsubscribed:
		t.Errorf("登録を、2度解除した")
	default:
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
	if actor := waitFor(t, f.subscribe.unsubscribed, "登録の解除"); actor != "alice" {
		t.Errorf("解除した登録が違う: %q", actor)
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatalf("接続が、閉じない")
			}
			return count, websocket.CloseStatus(err)
		}
		count++
	}
}

// AUTH-26: 終わりを伝えられると、符号 4001 を付けて閉じ、登録を解除する。ほかの接続は、続く。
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
	if token := waitFor(t, f.subscribe.unsubscribed, "登録の解除"); token != "alice" {
		t.Errorf("解除した登録が違う: %q", token)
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
			waitFor(t, f.subscribe.unsubscribed, "登録の解除")
		})
	}
}

// ADR-0011: 閉じる処理と、待ち行列の書き込みが重なっても、符号が、端末に届く。終わりを伝えられた場合と、期限の時点の、両方で確かめる。
func TestStreamCloseCodeWhileWriting(t *testing.T) {
	body := strings.Repeat("😀", 2000)
	for name, byExpiry := range map[string]bool{"終わりを伝えられた": false, "期限の時点": true} {
		t.Run(name, func(t *testing.T) {
			for i := range 20 {
				f := newFixture(t)
				if byExpiry {
					f.subscribe.expiresAt = time.Now().Add(time.Duration(20+i) * time.Millisecond)
				}
				conn, sink := f.mustDial(t, f.serve(t), "alice")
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
				if !byExpiry {
					go func() {
						time.Sleep(time.Duration(i) * time.Millisecond)
						sink.Terminate()
					}()
				}
				count, code := readUntilClosed(t, conn)
				close(stop)
				<-stopped
				if code != 4001 {
					t.Fatalf("%d 回目: 符号が、届かない: %d(%d件の後)", i+1, code, count)
				}
			}
		})
	}
}

// AUTH-26: 終わりを伝えられた後は、待ち行列に残る内容も、書き込まない。書き込みの途中の1件だけは、届きうる。
func TestStreamDropsQueueOnTerminate(t *testing.T) {
	queue := make(chan inport.DeliveryOutput, 1)
	queue <- output(1, "残っていた内容")
	stop := make(chan struct{})
	close(stop)
	// 接続がなくても、書き込まないため、止まらない。
	for range 100 {
		writeDeliveries(context.Background(), nil, queue, stop)
		if len(queue) == 0 {
			queue <- output(1, "残っていた内容")
		}
	}
}
