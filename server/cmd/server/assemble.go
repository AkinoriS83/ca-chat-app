package main

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/httpapi"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/wsaccept"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ports は、組み立てに使う、ポートの実装である。
// テストは、差し替えた実装を渡す(WS-31、WS-33、RL-10、RL-23)。
type ports struct {
	Users          port.UserDirectory
	Reader         port.ConversationReader
	Tx             port.Transactor
	Sessions       port.SessionStore
	Signups        port.SignupStore
	SecretResets   port.SecretResetStore
	ContactChanges port.ContactChangeStore
	Delivery       port.MessageDelivery
	Registry       port.ConnectionRegistry
	Connections    port.SessionConnections
	Tracker        port.PresenceTracker
	Presence       port.PresenceDelivery
	Profiles       port.ProfileDelivery
	Credentials    port.CredentialSource
	Hasher         port.SecretHasher
	CommonSecrets  port.CommonSecretList
	Notices        port.NoticeSender
	PendingNotices port.PendingNotices
	Limiter        port.AttemptLimiter
	Clock          port.Clock
	Events         port.EventRecorder
}

// assembled は、組み立てた結果である。
type assembled struct {
	// Handler は、サーバーの http.Handler である。
	Handler http.Handler
	// Housekeeper は、片付けのユースケースである。main は、一定の間隔で呼ぶ adapter に渡す。
	// テストは、直接に呼ぶ。
	Housekeeper *usecase.Housekeeper
	// PresenceWatcher は、猶予を確かめるユースケースである。main は、一定の間隔で呼ぶ adapter に渡す。
	// テストは、時刻の源を進めて、直接に呼ぶ(片付けと同じ)。
	PresenceWatcher *usecase.PresenceWatcher
	// NoticeDispatcher は、案内を送るユースケースである(ADR-043)。main は、一定の間隔で呼ぶ adapter に渡す。
	// テストは、案内を確かめる前に、直接に呼ぶ。
	NoticeDispatcher *usecase.NoticeDispatcher
}

// assemble は、ポートの実装、上限の値、ログの出力先を受け取って、ユースケースと、サーバーの http.Handler を組み立てる。
//
// main は、組み立てだけを行う。adapter には、そのパッケージが import してよい層のものだけを渡す(ADR-005)。
// ユースケースを呼ぶ adapter(httpapi、wsaccept、schedule)には、ユースケースだけを渡し、ポートの実装を渡さない。
// logger は、接続への書き込みの失敗を出力する、接続の受け付けの adapter だけが受け取る(ADR-021)。
// timings は、定期の知らせの間隔、ping の間隔、pong を待つ時間である(ADR-034、ADR-038)。main は、
// wsaccept.DefaultTimings() を渡す。サーバーの振る舞いのテストは、定期の知らせと、途絶えた接続の検知を確かめる
// ものだけが、短い値を渡す(定めた時間を待たずに、確かめるためである)。
func assemble(p ports, limits domain.LimitRules, appOrigin string, timings wsaccept.Timings, logger *slog.Logger) (assembled, error) {
	// ログイン状態の確認は、1つにまとめ、認証を要するユースケースに渡す(ADR-019)。
	gate := usecase.NewSessionGate(p.Sessions, p.Clock)
	// プレゼンスの変化を届ける手順も、1つにまとめ、ログアウト、ログインし直し、猶予の確認に渡す。
	announcer := usecase.NewPresenceAnnouncer(p.Reader, p.Presence, p.Clock)
	// 確かめ直しも、1つにまとめ、秘密の変更と、連絡先の変更の申し込みに渡す。2つの操作は、同じ計数を使う(SC-14)。
	reauth := usecase.NewReauthenticator(p.Users, p.Hasher, p.Limiter, limits, p.Clock)

	usecases := httpapi.Usecases{
		SignupRequester: usecase.NewSignupRequester(p.Users, p.Signups, p.Credentials, p.Notices, p.Limiter, limits, p.Clock, p.Events),
		SignupCompleter: usecase.NewSignupCompleter(p.Signups, p.CommonSecrets, p.Hasher, p.Tx, p.Limiter, limits, p.Clock, p.Events),
		Authenticator:   usecase.NewAuthenticator(p.Users, p.Hasher, p.Sessions, p.Connections, announcer, p.Credentials, p.Limiter, limits, p.Clock, p.Events),
		SessionKeeper:   usecase.NewSessionKeeper(gate, p.Sessions, p.Connections, announcer, p.Clock, p.Events),
		PeerFinder:      usecase.NewPeerFinder(gate, p.Users, p.Reader, p.Limiter, limits, p.Clock, p.Events),
		MessageSender:   usecase.NewMessageSender(gate, p.Users, p.Reader, p.Tx, p.Delivery, p.Presence, p.Limiter, limits, p.Clock, p.Events),
		HistoryReader:   usecase.NewHistoryReader(gate, p.Users, p.Reader, p.Limiter, limits, p.Clock, p.Events),
		ProfileEditor:   usecase.NewProfileEditor(gate, p.Users, p.Reader, p.Profiles, p.Limiter, limits, p.Clock, p.Events),

		ConversationLister: usecase.NewConversationLister(gate, p.Reader, p.Events),

		SecretResetRequester:   usecase.NewSecretResetRequester(p.PendingNotices, p.Limiter, limits, p.Clock, p.Events),
		SecretResetCompleter:   usecase.NewSecretResetCompleter(p.SecretResets, p.Users, p.CommonSecrets, p.Hasher, p.Tx, p.Connections, announcer, p.Limiter, limits, p.Clock, p.Events),
		SecretChanger:          usecase.NewSecretChanger(gate, reauth, p.CommonSecrets, p.Hasher, p.Tx, p.Connections, announcer, p.Clock, p.Events),
		OwnContactReader:       usecase.NewOwnContactReader(gate, p.Users, p.Events),
		ContactChangeRequester: usecase.NewContactChangeRequester(gate, reauth, p.ContactChanges, p.PendingNotices, p.Limiter, limits, p.Clock, p.Events),
		ContactChangeCompleter: usecase.NewContactChangeCompleter(gate, p.Tx, p.Clock, p.Events),
	}
	keeper := usecase.NewConnectionKeeper(gate, p.Registry, p.Reader, p.Tracker, p.Presence, p.Clock, p.Events)
	housekeeper := usecase.NewHousekeeper(p.Connections, p.Sessions, p.Signups, p.SecretResets, p.ContactChanges, p.Clock, p.Events)
	watcher := usecase.NewPresenceWatcher(p.Tracker, announcer, p.Clock, p.Events)
	dispatcher := usecase.NewNoticeDispatcher(p.Users, p.SecretResets, p.ContactChanges, p.PendingNotices, p.Credentials, p.Notices, p.Events)

	realtime, err := wsaccept.NewHandler(keeper, appOrigin, timings, logger)
	if err != nil {
		return assembled{}, err
	}

	mux := http.NewServeMux()
	httpapi.NewHandler(usecases).Register(mux)
	mux.Handle(http.MethodGet+" "+wsaccept.Path, realtime)
	// 定義されていないパスと方法の、受け皿。
	mux.Handle("/", httpapi.NotFoundHandler())

	// Host と Origin の検証で、HTTP の操作と、WebSocket の接続先の両方を包む。
	// 正規の形でないパスは、ServeMux より前で拒否する。
	requireAppHost, err := httpapi.RequireAppHost(appOrigin)
	if err != nil {
		return assembled{}, err
	}
	handler := requireAppHost(httpapi.RequireAppOrigin(appOrigin)(httpapi.RequireCanonicalPath(mux)))
	return assembled{Handler: handler, Housekeeper: housekeeper, PresenceWatcher: watcher, NoticeDispatcher: dispatcher}, nil
}

// newHTTPServer は、handler を使う http.Server を作る。
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// "OPTIONS *" にも、Go の既定の応答ではなく、handler の応答を返す。
		DisableGeneralOptionsHandler: true,
	}
}
