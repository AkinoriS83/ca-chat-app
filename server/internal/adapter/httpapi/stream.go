package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"sync"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// streamQueueSize は、配信の接続ごとの、待ち行列の大きさ。
//
// 通常のやり取りでは、いっぱいにならず、書き込みが進まない接続が、メモリに持つ量を、限れる値として置いた
// (本文が、すべて上限の場合に、約 0.5 メガバイト。計測は、していない)。
const streamQueueSize = 64

// stream は、配信の接続を受ける(MSG-13)。
//
// 順は、別の出所の判定、読み取り、登録(Subscribe)、接続の受け付けである。登録の後に、接続を受け付けるのは、
// 接続が成り立った後に求めた履歴と、配信の間で、メッセージを欠かさないためである(MSG-19、ADR-0003)。
// 登録の後は、どの終わり方でも(接続の受け付けに失敗した場合を含む)、登録を解除する。
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	const operation = "配信の接続"
	query, ok := readQuery(r)
	// 配信の接続だけ、名乗りを、問い合わせの引数で受ける。ブラウザの WebSocket は、ヘッダーを加えられないためである。
	actor := query.Get("user")
	if !ok || !validText(actor) {
		h.reject(w, inport.ReasonUnreadable)
		return
	}

	sink := newStreamSink()
	unsubscribe, err := h.cfg.Subscribe.Execute(r.Context(), inport.SubscribeInput{Actor: actor}, sink)
	if err != nil {
		h.writeError(w, operation, err)
		return
	}
	defer unsubscribe()

	// ライブラリの、別の出所の検査は、既定のまま使う。
	handshake := &handshakeWriter{w: w, header: make(http.Header)}
	conn, err := websocket.Accept(handshake, r, nil)
	if err != nil {
		h.rejectHandshake(w, operation, handshake, err)
		return
	}
	// 終わり方に依らず、接続を閉じる。
	defer func() { _ = conn.CloseNow() }()

	h.serveStream(conn, sink)
}

// rejectHandshake は、接続の受け付けに失敗した要求に、応答する。ライブラリが書こうとした応答は、使わない
// (応答の本体に、符号のほかを含めないためである。CMN-02)。
func (h *Handler) rejectHandshake(w http.ResponseWriter, operation string, handshake *handshakeWriter, err error) {
	switch {
	case handshake.upgraded:
		// 接続を切り替える応答を、書いた後の失敗である。応答は、書き直せない。
		h.log.Error("要求の処理に、失敗した", "operation", operation, "error", err.Error())
	case handshake.status == http.StatusForbidden:
		// ライブラリの検査が、別の出所からの要求として、拒否した(CMN-03)。
		h.reject(w, inport.ReasonCrossOrigin)
	case handshake.status >= http.StatusBadRequest && handshake.status < http.StatusInternalServerError:
		// 接続を切り替える要求の形が、崩れている(CMN-10)。
		h.reject(w, inport.ReasonUnreadable)
	default:
		h.writeError(w, operation, err)
	}
}

// serveStream は、待ち行列のメッセージを、接続へ書き込む。次のいずれかで、戻る。
// 接続が閉じた。書き込みに失敗した。待ち行列があふれた。サーバーが停止する。
func (h *Handler) serveStream(conn *websocket.Conn, sink *streamSink) {
	// このスライスでは、接続を、サーバーから端末への向きにだけ使う。端末からのメッセージは、読まない。
	// 接続が閉じると、ctx が終わる。要求の ctx は、接続を受け付けた後には、使わない。
	ctx, cancel := context.WithCancel(conn.CloseRead(context.Background()))
	defer cancel()

	written := make(chan struct{})
	go func() {
		defer close(written)
		writeMessages(ctx, conn, sink.queue)
	}()

	select {
	case <-written:
	case <-sink.overflow:
		// 書き込みが進まない接続である。この端末への配信を、やめる(ADR-0005)。
		h.log.Warn("配信の待ち行列が、あふれたため、接続を閉じる")
	case <-h.done:
	}
	// 書き込みの途中であっても、やめさせる。
	cancel()
	_ = conn.CloseNow()
	<-written
}

// writeMessages は、待ち行列のメッセージを、1件ずつ、テキストで書き込む。ctx が終わるか、書き込みに失敗すると、戻る。
func writeMessages(ctx context.Context, conn *websocket.Conn, queue <-chan inport.MessageOutput) {
	for {
		select {
		case <-ctx.Done():
			return
		case out := <-queue:
			data, err := json.Marshal(toMessageJSON(out))
			if err != nil {
				return
			}
			if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
				return
			}
		}
	}
}

// streamSink は、inport.DeliverySink を実装する。配信の接続ごとに、1つ作る。
//
// 接続への書き込みを待つ仕組み(待ち行列)を持ち、呼び出した側を、待たせない。待ち行列が、いっぱいの場合は、
// そのメッセージと、以後のメッセージを捨てて、あふれたことを知らせる。接続は、閉じられる。
type streamSink struct {
	queue chan inport.MessageOutput
	// overflow は、待ち行列が、あふれた時に、閉じる。
	overflow chan struct{}

	mu         sync.Mutex
	overflowed bool
}

var _ inport.DeliverySink = (*streamSink)(nil)

func newStreamSink() *streamSink {
	return &streamSink{
		queue:    make(chan inport.MessageOutput, streamQueueSize),
		overflow: make(chan struct{}),
	}
}

// Deliver は、メッセージを、待ち行列に入れる。待たない。
func (s *streamSink) Deliver(out inport.MessageOutput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.overflowed {
		return
	}
	select {
	case s.queue <- out:
	default:
		s.overflowed = true
		close(s.overflow)
	}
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
