package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// streamQueueSize は、配信の接続ごとの、待ち行列の大きさ。
//
// 通常のやり取りでは、いっぱいにならず、書き込みが進まない接続が、メモリに持つ量を、限れる値として置いた
// (本文が、すべて上限の場合に、約 0.5 メガバイト。計測は、していない)。
const streamQueueSize = 64

// heartbeatInterval は、配信の接続へ、合図を書く間隔(ADR-0018)。
//
// 端末は、何も受け取らない時間が25秒に達すると、切れたとする(RCN-01 の30秒から、端末の処理の遅れの余裕を引いた値)。
// その半分より短くし、合図が、1つ遅れただけでは、切れたとさせない。
const heartbeatInterval = 10 * time.Second

// pingInterval は、配信の接続へ、Ping を送る間隔。pingTimeout は、その応答を待つ時間(ADR-0018)。
//
// 通じなくなってから、知るまでは、最長で、2つを合わせた25秒である。PRES-02 の30秒に、処理の遅れの余裕(5秒)を残す。
// 待つ時間を短くすると、応答が遅れただけの端末の接続を、閉じることが増える。合図の間隔と揃えないのは、Ping を、
// 要る数より多く送らないためである。
const (
	pingInterval = 15 * time.Second
	pingTimeout  = 10 * time.Second
)

// statusSessionEnded は、ログイン状態が無効になった接続を、閉じる時の符号。端末は、この符号だけで、ログインを求める表示に
// 替わる(AUTH-26)。ほかの理由で閉じる時に、使わない。
const statusSessionEnded websocket.StatusCode = 4001

// stream は、配信の接続を受ける(MSG-13、PRES-04)。
//
// 順は、別の出所の判定、読み取り、登録(Subscribe)、接続の受け付けである。登録の後に、接続を受け付けるのは、
// 接続が成り立った後に求めた履歴と、配信の間で、メッセージを欠かさないためである(MSG-19、ADR-0003)。
// 受け付けたことを、ユースケースに知らせてから、書き込みを始める。登録の後は、どの終わり方でも(接続の受け付けに
// 失敗した場合を含む)、接続が終わったことを知らせる(endSubscription)。
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	const operation = "配信の接続"
	if _, ok := readQuery(r); !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	sink := newStreamSink()
	out, sub, err := h.cfg.Subscribe.Execute(r.Context(), inport.SubscribeInput{Caller: caller(r)}, sink)
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	// 後から登録した処理が、先に動くため、接続を閉じた後になる。
	defer h.endSubscription(sub)

	// ライブラリの、別の出所の検査は、既定のまま使う。
	handshake := &handshakeWriter{w: w, header: make(http.Header)}
	conn, err := websocket.Accept(handshake, r, nil)
	if err != nil {
		h.rejectHandshake(w, r, operation, handshake, err)
		return
	}
	// 終わり方に依らず、接続を閉じる。
	defer func() { _ = conn.CloseNow() }()

	sub.Established(h.running)
	h.serveStream(r, conn, sink, out.ExpiresAt)
}

// endSubscription は、接続が切れたことを知らせ、返された時点まで待って、もう1度、知らせる(ADR-0020)。
//
// 数えるのをやめるかどうかは、判定しない。時計と比べるのは、待つためだけである。サーバーが停止する時は、待つのをやめ、
// 以後の知らせを、呼ばない。
func (h *Handler) endSubscription(sub inport.Subscription) {
	if h.running.Err() != nil {
		return
	}
	if !h.waitUntil(sub.Disconnected(h.running)) {
		return
	}
	sub.Released(h.running)
}

// waitUntil は、at の時点まで待つ。サーバーが停止する場合は、待つのをやめて、false を返す。
//
// 待った後に、時計を比べ直すのは、時計が、待つ間に合わせ直されて、at より前を指す場合があるためである。at より前の知らせでは、
// 何も起きず、接続が、数えられ続ける。
func (h *Handler) waitUntil(at time.Time) bool {
	for {
		left := time.Until(at)
		if h.running.Err() != nil {
			return false
		}
		if left <= 0 {
			return true
		}
		timer := time.NewTimer(left)
		select {
		case <-timer.C:
		case <-h.running.Done():
			timer.Stop()
		}
	}
}

// rejectHandshake は、接続の受け付けに失敗した要求に、応答する。ライブラリが書こうとした応答は、使わない
// (応答の本体に、符号のほかを含めないためである。CMN-02)。
func (h *Handler) rejectHandshake(w http.ResponseWriter, r *http.Request, operation string, handshake *handshakeWriter, err error) {
	switch {
	case handshake.upgraded:
		// 接続を切り替える応答を、書いた後の失敗である。応答は、書き直せない。
		h.logFailure(r, operation, err)
	case handshake.status == http.StatusForbidden:
		// ライブラリの検査が、別の出所からの要求として、拒否した(CMN-03)。
		h.reject(w, inport.ReasonCrossOrigin)
	case handshake.status >= http.StatusBadRequest && handshake.status < http.StatusInternalServerError:
		// 接続を切り替える要求の形が、崩れている(CMN-10)。
		h.reject(w, inport.ReasonUnreadable)
	default:
		h.fail(w, r, operation, err)
	}
}

// serveStream は、待ち行列の内容と、合図を、接続へ書き込み、Ping を送る。次のいずれかで、接続を閉じて、戻る。
//
//   - ログイン状態の終わりを、伝えられた。または、expiresAt の時点になった。符号を付けて閉じる(AUTH-26)。
//     時計と比べるのは、閉じる時点を待つためだけである。期限を過ぎた後に届けないことは、ユースケースが守る(ADR-0011)。
//   - 接続が閉じた。書き込みに失敗した。Ping に、応答がない。待ち行列があふれた。サーバーが停止する。符号を付けない。
func (h *Handler) serveStream(r *http.Request, conn *websocket.Conn, sink *streamSink, expiresAt time.Time) {
	// 接続は、サーバーから端末への向きにだけ使う。端末からのメッセージは、読まない。
	// 接続が閉じると、ctx が終わる。要求の ctx は、接続を受け付けた後には、使わない。
	ctx, cancel := context.WithCancel(conn.CloseRead(context.Background()))
	defer cancel()
	expired := time.NewTimer(time.Until(expiresAt))
	defer expired.Stop()
	heartbeat := time.NewTicker(h.heartbeatInterval)
	defer heartbeat.Stop()

	stop := make(chan struct{})
	written := make(chan struct{})
	go func() {
		defer close(written)
		writeStream(ctx, conn, sink.queue, heartbeat.C, stop)
	}()
	// Ping は、応答を待つ間、戻らない。配信と合図を止めないように、別の処理が送る。
	pinged := make(chan struct{})
	go func() {
		defer close(pinged)
		h.pingStream(ctx, conn)
	}()

	select {
	case <-written:
	case <-pinged:
	case <-sink.terminated:
		endSession(conn, stop)
	case <-expired.C:
		endSession(conn, stop)
	case <-sink.overflow:
		// 書き込みが進まない接続である。この端末への配信を、やめる(ADR-0005)。
		h.log.Warn("配信の待ち行列が、あふれたため、接続を閉じる", "source", source(r))
	case <-h.running.Done():
	}
	// 書き込みの途中であっても、やめさせる。
	cancel()
	_ = conn.CloseNow()
	<-written
	<-pinged
}

// pingStream は、間隔ごとに、Ping を送って、応答を待つ。応答が、待つ時間のうちにないか、ctx が終わると、戻る。
// 応答は、conn.CloseRead の処理が、受け取る。
//
// 符号を付けて閉じる処理(endSession)の間も、止めさせない。送る途中でやめさせると、ライブラリが、符号を送る前に、
// 接続を切るためである。閉じた後の Ping は、失敗し、戻る。
//
// 接続への書き込みが進まず、Ping を送れない場合は、ライブラリが、5秒でやめる。待つ時間より短いが、書き込みの失敗として、
// 同じく扱う。
func (h *Handler) pingStream(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(h.pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !h.ping(ctx, conn) {
			return
		}
	}
}

// ping は、Ping を1つ送り、待つ時間のうちに、応答があったかを返す。
func (h *Handler) ping(ctx context.Context, conn *websocket.Conn) bool {
	ctx, cancel := context.WithTimeout(ctx, h.pingTimeout)
	defer cancel()
	return conn.Ping(ctx) == nil
}

// endSession は、待ち行列の残りを書き込ませずに、符号を付けて、接続を閉じる。
//
// 書き込みの途中の1件は、終わるのを待つ。途中でやめさせると、符号を送る前に、接続が切れるためである。
// 書き込みが進まない場合と、端末が応じない場合は、ライブラリが、それぞれ5秒でやめて、接続を切る。
func endSession(conn *websocket.Conn, stop chan<- struct{}) {
	close(stop)
	_ = conn.Close(statusSessionEnded, "")
}

// writeStream は、待ち行列の内容と、heartbeat の時点ごとの合図を、1件ずつ、テキストで書き込む。
// stop が閉じるか、ctx が終わるか、書き込みに失敗すると、戻る。
//
// 合図も、この処理が書くのは、接続を閉じる処理が待つ書き込みを、1つに限るためである(endSession)。
// 合図は、待ち行列に入れず、あふれの判定に数えない。ユースケースを通さずに、接続へ送ってよいのは、
// 合図と、Ping(pingStream)だけである(ADR-0018)。
func writeStream(ctx context.Context, conn *websocket.Conn, queue <-chan inport.DeliveryOutput, heartbeat <-chan time.Time, stop <-chan struct{}) {
	for {
		var data []byte
		var err error
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case out := <-queue:
			// 種類ごとに、別の型を渡すのは、合図(下)と同じ理由である。
			switch {
			case out.Message != nil:
				data, err = json.Marshal(deliveryJSON{ParticipantIDs: out.Message.Participants, Message: toMessageJSON(out.Message.Message)})
			case out.Presence != nil:
				data, err = json.Marshal(presenceDeliveryJSON{Presence: userPresenceJSON{UserID: out.Presence.UserID, Online: out.Presence.Online, Revision: out.Presence.Revision}})
			default:
				continue
			}
		case <-heartbeat:
			// 固定のバイト列で書かないのは、make api-doc が、接続で届く内容を、ここに渡す型から拾うためである。
			data, err = json.Marshal(heartbeatJSON{})
		}
		if err != nil {
			return
		}
		// 両方が揃っていた場合に、終わりを優先する。
		select {
		case <-stop:
			return
		default:
		}
		if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
			return
		}
	}
}

// streamSink は、inport.DeliverySink を実装する。配信の接続ごとに、1つ作る。
//
// 接続への書き込みを待つ仕組み(待ち行列)を持ち、呼び出した側を、待たせない。待ち行列が、いっぱいの場合は、
// その内容と、以後の内容を捨てて、あふれたことを知らせる。接続は、閉じられる。
type streamSink struct {
	queue chan inport.DeliveryOutput
	// overflow は、待ち行列が、あふれた時に、閉じる。
	overflow chan struct{}
	// terminated は、ログイン状態の終わりを、伝えられた時に、閉じる。
	terminated chan struct{}

	mu sync.Mutex
	// ended は、あふれたか、終わりを伝えられたことを示す。以後の内容を、捨てる。
	ended bool
}

var _ inport.DeliverySink = (*streamSink)(nil)

func newStreamSink() *streamSink {
	return &streamSink{
		queue:      make(chan inport.DeliveryOutput, streamQueueSize),
		overflow:   make(chan struct{}),
		terminated: make(chan struct{}),
	}
}

// Deliver は、届ける内容を、待ち行列に入れる。待たない。
func (s *streamSink) Deliver(out inport.DeliveryOutput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	select {
	case s.queue <- out:
	default:
		s.ended = true
		close(s.overflow)
	}
}

// Terminate は、ログイン状態の終わりを、接続を扱う処理に知らせる。待たない。
func (s *streamSink) Terminate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先に、あふれていた場合は、接続は、既に閉じられる。
	if s.ended {
		return
	}
	s.ended = true
	close(s.terminated)
}

// handshakeWriter は、接続の受け付けの間、ライブラリに渡す、応答の書き込み先。
//
// 接続を切り替える応答(101)だけを、元の書き込み先へ通す。ほかの応答(受け付けの失敗)は、状態コードを覚えて、捨てる。
type handshakeWriter struct {
	w http.ResponseWriter
	// header は、ライブラリが設定するヘッダー。接続を切り替える応答を書く時にだけ、元の書き込み先へ写す。
	header http.Header
	// status は、ライブラリが、最初に書こうとした状態コード。
	status int
	// upgraded は、接続を切り替える応答を、元の書き込み先へ書いたかを示す。
	upgraded bool
}

// Header は、http.ResponseWriter を実装する。
func (h *handshakeWriter) Header() http.Header { return h.header }

// WriteHeader は、http.ResponseWriter を実装する。
func (h *handshakeWriter) WriteHeader(status int) {
	if h.status != 0 {
		return
	}
	h.status = status
	if status != http.StatusSwitchingProtocols {
		return
	}
	for name, values := range h.header {
		h.w.Header()[name] = values
	}
	h.w.WriteHeader(status)
	h.upgraded = true
}

// Write は、http.ResponseWriter を実装する。ライブラリが書く本体は、捨てる。
func (h *handshakeWriter) Write(data []byte) (int, error) {
	if h.status == 0 {
		h.status = http.StatusOK
	}
	return len(data), nil
}

// Unwrap は、元の書き込み先を返す。ライブラリが、接続を引き取るために使う。
func (h *handshakeWriter) Unwrap() http.ResponseWriter { return h.w }
