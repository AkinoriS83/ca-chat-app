// Package httpapi は、端末からの要求を受けて、入力ポートを呼ぶ(入力側のアダプター。ハンドラー)。
// import してよいのは、入力ポートだけである。
//
// ハンドラーが判定するのは、別の出所からの要求かどうか(CMN-03)と、要求を読み取れるかどうか(CMN-10、MSG-01)に限る。
// 読み取れた値は、形式を確かめずに、入力のデータ構造に詰めて、口を呼ぶ(ADR-0003)。
// ログイン状態を示す資格も、同じである。形式と、有効かどうかを、判定しない(ADR-0010)。
//
// 処理の失敗は、ユースケースが記録する。ハンドラーが記録するのは、ハンドラーの中で起きた失敗だけである(CMN-12)。
// インターフェイスを、このパッケージに定義しない(ADR-0001「帰結」の、飛ばしの経路)。
package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// Config は、ハンドラーが使うもの。すべて、指定する。
type Config struct {
	ApplyRegistration      inport.ApplyRegistration
	CompleteRegistration   inport.CompleteRegistration
	Login                  inport.Login
	Logout                 inport.Logout
	ApplyReset             inport.ApplyReset
	CompleteReset          inport.CompleteReset
	ChangeSecret           inport.ChangeSecret
	CurrentUser            inport.CurrentUser
	EditProfile            inport.EditProfile
	ApplyContactChange     inport.ApplyContactChange
	ConfirmContactChange   inport.ConfirmContactChange
	FindConversation       inport.FindConversation
	SendMessage            inport.SendMessage
	ReadHistory            inport.ReadHistory
	ListConversations      inport.ListConversations
	ReadListedConversation inport.ReadListedConversation
	BlockPartner           inport.BlockPartner
	UnblockPartner         inport.UnblockPartner
	ListBlockedPartners    inport.ListBlockedPartners
	Subscribe              inport.Subscribe
	// StaticDir は、端末の配布物の置き場所。
	StaticDir string
	// AllowedHost は、受け付ける名前(CMN-03)。ポートを、含めない。
	AllowedHost string
	// Log は、記録の書き込み先。
	Log io.Writer
}

// Handler は、端末の配布物、要求、配信の接続を、1つの出所で受け付ける。
type Handler struct {
	cfg  Config
	log  *slog.Logger
	root http.Handler
	// heartbeatInterval は、合図を書く間隔。テストだけが、短くする。
	heartbeatInterval time.Duration
	// pingInterval は、Ping を送る間隔。pingTimeout は、その応答を待つ時間。テストだけが、短くする。
	pingInterval, pingTimeout time.Duration

	// running は、サーバーの停止(Close)で終わる文脈。配信の接続が、終わる合図である。
	// 接続についての知らせに渡す。要求の文脈は、接続を受け付けた後には、使えないためである。
	running context.Context
	// stop は、running を終わらせる。
	stop context.CancelFunc
}

// New は、Handler を作る。
func New(cfg Config) *Handler {
	running, stop := context.WithCancel(context.Background())
	h := &Handler{
		cfg:               cfg,
		log:               slog.New(slog.NewTextHandler(cfg.Log, nil)),
		heartbeatInterval: heartbeatInterval,
		pingInterval:      pingInterval,
		pingTimeout:       pingTimeout,
		running:           running,
		stop:              stop,
	}

	mux := http.NewServeMux()
	mux.Handle("POST /api/registrations", h.api(h.applyRegistration))
	mux.Handle("POST /api/users", h.api(h.completeRegistration))
	mux.Handle("POST /api/session", h.api(h.login))
	mux.Handle("DELETE /api/session", h.api(h.logout))
	mux.Handle("GET /api/session", h.api(h.currentUser))
	mux.Handle("POST /api/secret-resets", h.api(h.applyReset))
	mux.Handle("POST /api/secret-resets/completion", h.api(h.completeReset))
	mux.Handle("PUT /api/secret", h.api(h.changeSecret))
	mux.Handle("PATCH /api/profile", h.api(h.editProfile))
	mux.Handle("POST /api/contact-changes", h.api(h.applyContactChange))
	mux.Handle("POST /api/contact-changes/completion", h.api(h.confirmContactChange))
	mux.Handle("GET /api/conversations", h.api(h.findConversation))
	mux.Handle("POST /api/messages", h.api(h.sendMessage))
	mux.Handle("GET /api/conversations/{conversationId}/messages", h.api(h.readHistory))
	mux.Handle("GET /api/conversation-list", h.api(h.listConversations))
	mux.Handle("GET /api/conversation-list/{conversationId}", h.api(h.readListedConversation))
	mux.Handle("POST /api/blocks", h.api(h.blockPartner))
	mux.Handle("DELETE /api/blocks", h.api(h.unblockPartner))
	mux.Handle("GET /api/blocks", h.api(h.listBlockedPartners))
	// 配信の接続だけは、固定のヘッダーを要さない。ブラウザの WebSocket は、ヘッダーを加えられないためである。
	mux.Handle("GET /api/stream", h.sameOriginOnly(h.stream))
	// 上のほかの /api/ は、方式が違う要求を含めて、見つからないことを示す。
	mux.Handle("/api/", h.api(h.unknownPath))
	// 端末の配布物。仕様の「要求」に当たらず、送信元の情報の判定を、当てない(ADR-0003)。
	mux.Handle("/", staticFiles(cfg.StaticDir))
	h.root = noStore(h.allowedHostOnly(mux))
	return h
}

// noStore は、すべての応答に、ブラウザと、経路の途中に、保たせない指定を付けて、next へ渡す(CMN-15、CMN-16、ADR-0003)。
// 受け付ける名前の確認と、経路の振り分けの、外側に置く。拒否の応答と、標準ライブラリが作る応答(転送)にも、及ぼすためである。
// 経路ごとには、付けない。例外は、中身から作った名前を持つ配布物だけである(staticFiles)。
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// ServeHTTP は、http.Handler を実装する。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.root.ServeHTTP(w, r) }

// Close は、配信の接続を、すべて閉じさせ、数えるのをやめる時点を待つ処理を、やめさせる。サーバーが停止する時に呼ぶ。
// 何度呼んでもよい。
func (h *Handler) Close() { h.stop() }

// unknownPath は、経路が定められていない /api/ の要求に、応答する。
func (h *Handler) unknownPath(w http.ResponseWriter, _ *http.Request) {
	writeErrorCode(w, http.StatusNotFound, codeNotFound)
}
