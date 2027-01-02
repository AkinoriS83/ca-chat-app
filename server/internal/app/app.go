// Package app は、部品を生成して、つなぐ(組み立ての層)。判定と、要求の処理を、書かない。
// import してよいのは、出力ポート、ユースケース、入力側のアダプターと、出力側のアダプターのうち、
// 配信、秘密の計算、計数、記録である。保管と、案内の送信は、起動点が生成して渡す。
//
// 起動点(cmd/server)と、ハンドラーから保管までを通すテスト(apptest)が、同じつなぎ方を通るように、
// つなぐ関数を、このパッケージに置く。
package app

import (
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/eventlog"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/httpapi"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/memdelivery"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/memlimit"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/schedule"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/secrethash"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/usecase"
)

// purgeInterval は、期限を過ぎたものを消す間隔。1時間のうちに消す(AUTH-10)のに対して、失敗した回の、次の回を待てる値である。
const purgeInterval = 10 * time.Minute

// Config は、つなぐ部品と、指定。すべて、指定する。
//
// 出力側のアダプターは、出力ポートの型で受ける。
type Config struct {
	// Accounts は、利用者と、申し込み(登録、再設定、連絡先の変更)を保管する部品。
	Accounts outport.Accounts
	// Sessions は、ログイン状態を保管する部品。
	Sessions outport.Sessions
	// Messages は、会話と、メッセージを保管する部品。
	Messages outport.MessageStore
	// Blocks は、ブロックを保管する部品。
	Blocks outport.Blocks
	// Notifier は、連絡先へ、案内を送る部品。
	Notifier outport.Notifier
	// AppURL は、アプリを開くアドレス。案内の行き先の先頭になる。
	AppURL string
	// StaticDir は、端末の配布物の置き場所。
	StaticDir string
	// AllowedHost は、受け付ける名前(CMN-03)。ポートを、含めない。
	AllowedHost string
	// Log は、記録の書き込み先。複数の部品が、同時に書き込む。
	Log io.Writer
}

// New は、残りの出力側のアダプターと、ユースケースを生成し、ハンドラーと、時間で呼ぶ部品につないで返す。
//
// closeStreams は、配信の接続を、すべて閉じさせる。サーバーが停止する時に呼ぶ。
// runPurge は、期限を過ぎたものを、時間で消す。ctx が終わるまで、戻らない。
// waitDetached は、要求の処理から切り離した処理(案内の送信。ADR-0013)が、すべて終わるまで待つ。受け付けを止めた後、
// 保管先を閉じる前に呼ぶ。待つのは、案内の送信の期限までである。
func New(cfg Config) (handler http.Handler, closeStreams func(), runPurge func(ctx context.Context), waitDetached func()) {
	var (
		delivery outport.Delivery     = memdelivery.New()
		hasher   outport.SecretHasher = secrethash.New()
		limiter  outport.Limiter      = memlimit.New()
		log      outport.EventLog     = eventlog.New(cfg.Log)
	)
	// 時刻には、標準の時計を、資格には、暗号に使える乱数を使う。
	now, random := time.Now, rand.Reader
	detached := &usecase.Detached{}

	h := httpapi.New(httpapi.Config{
		ApplyRegistration:      usecase.NewApplyRegistration(cfg.Accounts, cfg.Notifier, limiter, log, now, random, cfg.AppURL),
		CompleteRegistration:   usecase.NewCompleteRegistration(cfg.Accounts, hasher, limiter, log, now),
		Login:                  usecase.NewLogin(cfg.Accounts, cfg.Sessions, cfg.Messages, cfg.Blocks, hasher, limiter, delivery, log, now, random),
		Logout:                 usecase.NewLogout(cfg.Sessions, cfg.Messages, cfg.Blocks, delivery, log, now),
		ApplyReset:             usecase.NewApplyReset(cfg.Accounts, cfg.Notifier, limiter, log, detached, now, random, cfg.AppURL),
		CompleteReset:          usecase.NewCompleteReset(cfg.Accounts, cfg.Messages, cfg.Blocks, hasher, limiter, delivery, cfg.Notifier, log, detached, now),
		ChangeSecret:           usecase.NewChangeSecret(cfg.Accounts, cfg.Sessions, cfg.Messages, cfg.Blocks, hasher, limiter, delivery, log, now),
		CurrentUser:            usecase.NewCurrentUser(cfg.Sessions, cfg.Accounts, log, now),
		EditProfile:            usecase.NewEditProfile(cfg.Accounts, cfg.Sessions, limiter, log, now),
		ApplyContactChange:     usecase.NewApplyContactChange(cfg.Accounts, cfg.Sessions, hasher, cfg.Notifier, limiter, log, detached, now, random, cfg.AppURL),
		ConfirmContactChange:   usecase.NewConfirmContactChange(cfg.Accounts, cfg.Sessions, limiter, log, now),
		FindConversation:       usecase.NewFindConversation(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, limiter, log, now),
		SendMessage:            usecase.NewSendMessage(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, limiter, delivery, log, now),
		ReadHistory:            usecase.NewReadHistory(cfg.Sessions, cfg.Messages, log, now),
		ListConversations:      usecase.NewListConversations(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, delivery, log, now),
		ReadListedConversation: usecase.NewReadListedConversation(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, delivery, log, now),
		BlockPartner:           usecase.NewBlockPartner(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, limiter, log, now),
		UnblockPartner:         usecase.NewUnblockPartner(cfg.Sessions, cfg.Blocks, log, now),
		ListBlockedPartners:    usecase.NewListBlockedPartners(cfg.Sessions, cfg.Accounts, cfg.Messages, cfg.Blocks, log, now),
		Subscribe:              usecase.NewSubscribe(cfg.Sessions, cfg.Messages, cfg.Blocks, delivery, log, now),
		StaticDir:              cfg.StaticDir,
		AllowedHost:            cfg.AllowedHost,
		Log:                    cfg.Log,
	})
	purger := schedule.NewPurger(schedule.Config{
		PurgeExpired: usecase.NewPurgeExpired(cfg.Accounts, cfg.Sessions, limiter, log, now),
		Interval:     purgeInterval,
	})
	return h, h.Close, purger.Run, detached.Wait
}
