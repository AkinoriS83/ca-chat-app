// Package app は、部品を生成して、つなぐ(組み立ての層)。判定と、要求の処理を、書かない。
// import してよいのは、出力ポート、ユースケース、ハンドラー、配信のアダプターである。
//
// 起動点(cmd/server)と、ハンドラーから保管までを通すテスト(apptest)が、同じつなぎ方を通るように、
// つなぐ関数を、このパッケージに置く。
package app

import (
	"io"
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/httpapi"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/memdelivery"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/usecase"
)

// Config は、つなぐ部品と、指定。すべて、指定する。
//
// 出力側のアダプターは、出力ポートの型で受ける。
type Config struct {
	// Users は、利用者が居るかを返す部品。
	Users outport.Users
	// Messages は、会話と、メッセージを保管する部品。
	Messages outport.MessageStore
	// StaticDir は、端末の配布物の置き場所。
	StaticDir string
	// AllowedHost は、受け付ける名前(CMN-03)。ポートを、含めない。
	AllowedHost string
	// Log は、記録の書き込み先。
	Log io.Writer
}

// New は、配信のアダプターと、ユースケースを生成し、ハンドラーにつないで返す。
//
// closeStreams は、配信の接続を、すべて閉じさせる。サーバーが停止する時に呼ぶ。
func New(cfg Config) (handler http.Handler, closeStreams func()) {
	var delivery outport.Delivery = memdelivery.New()
	h := httpapi.New(httpapi.Config{
		FindConversation: usecase.NewFindConversation(cfg.Users, cfg.Messages),
		// 送信の日時には、標準の時計を使う。
		SendMessage: usecase.NewSendMessage(cfg.Users, cfg.Messages, delivery, time.Now),
		ReadHistory: usecase.NewReadHistory(cfg.Users, cfg.Messages),
		Subscribe:   usecase.NewSubscribe(cfg.Users, delivery),
		StaticDir:   cfg.StaticDir,
		AllowedHost: cfg.AllowedHost,
		Log:         cfg.Log,
	})
	return h, h.Close
}
