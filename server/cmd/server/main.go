// 起動点(組み立ての層)。起動時の指定を読み、保管先を開き、app をつないで、待ち受ける。
// import してよいのは、app、保管のアダプター、案内を送るアダプター、固定ユーザーのアダプターである。判定と、要求の処理を、書かない。
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/fixeduser"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/smtpnotice"
	"github.com/AkinoriS83/ca-chat-app/server/internal/app"
)

const (
	// readHeaderTimeout は、要求のヘッダーを、読み終えるまで待つ時間。ヘッダーを送り終えない接続を、持ち続けないためである。
	readHeaderTimeout = 10 * time.Second
	// shutdownTimeout は、終了の合図の後に、処理の途中の要求を待つ時間。
	shutdownTimeout = 10 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run は、サーバーを起動し、終了の合図を待って、止める。戻り値は、プロセスの終了コードである。
func run(args []string, logw io.Writer) int {
	opts, err := parseOptions(args, logw)
	if err != nil {
		// 理由と、使い方は、parseOptions が、logw に書いている。
		return 2
	}
	log := slog.New(slog.NewTextHandler(logw, nil))

	// 終了の合図(割り込み、終了の要求)で、ctx が終わる。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := serve(ctx, opts, log, logw); err != nil {
		log.Error("サーバーが、失敗して終わった", "error", err.Error())
		return 1
	}
	return 0
}

// serve は、保管先を開き、部品をつないで、ctx が終わるまで、待ち受ける。
func serve(ctx context.Context, opts options, log *slog.Logger, logw io.Writer) error {
	password, err := readPassword(opts.pgPasswordFile)
	if err != nil {
		return err
	}
	store, err := pgstore.Open(ctx, opts.pgURL, password)
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()

	handler, closeStreams, runPurge := app.New(app.Config{
		Users:       fixeduser.New(),
		Accounts:    store,
		Sessions:    store,
		Messages:    store,
		Notifier:    smtpnotice.New(opts.smtpAddr, opts.mailFrom),
		AppURL:      opts.appURL,
		StaticDir:   opts.static,
		AllowedHost: opts.allowedHost,
		Log:         logw,
	})
	// 期限を過ぎたものを、時間で消す。どの終わり方でも、終わるのを待ってから、保管先を閉じる。
	purgeCtx, stopPurge := context.WithCancel(ctx)
	purged := make(chan struct{})
	go func() {
		defer close(purged)
		runPurge(purgeCtx)
	}()
	defer func() {
		stopPurge()
		<-purged
	}()

	server := &http.Server{Addr: opts.addr, Handler: handler, ReadHeaderTimeout: readHeaderTimeout}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("待ち受けを、始める", "addr", opts.addr)

	select {
	case err := <-failed:
		return fmt.Errorf("待ち受けられなかった: %w", err)
	case <-ctx.Done():
	}

	// 受け付けをやめ、処理の途中の要求を待ってから、配信の接続を閉じる。保管先は、最後に閉じる。
	log.Info("終了の合図を、受けた")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err = server.Shutdown(shutdownCtx)
	closeStreams()
	if err != nil {
		return fmt.Errorf("待ち受けを、止められなかった: %w", err)
	}
	return nil
}

// readPassword は、パスワードのファイルを読む。末尾の改行を除く。エラーの文面に、内容を含めない(CMN-05)。
func readPassword(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("パスワードのファイルを、読めなかった: %w", err)
	}
	password := strings.TrimRight(string(raw), "\r\n")
	if password == "" {
		return "", errors.New("パスワードのファイルが、空である")
	}
	return password, nil
}
