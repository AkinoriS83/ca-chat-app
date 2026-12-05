package main

// サーバーの振る舞いのテストの道具立て。
//
// 実際の adapter を使うサーバーを、main と同じ関数で組み立て、httptest.Server で起動する。
// 差し替えるのは、時刻の源(テストから進める)と、案内の送信(送った案内を、覚える)である。
// 接続の登録と解除は、配信の adapter を、そのまま呼び、接続の終わりの回数だけを数える(observedRegistry)。
// 秘密の計算は、実際に行う(ADR-015)。上限は、既定では、当たらない値にする。
// 保管先は、テストごとに、雛形から複製したデータベースである(make test-server)。
// 要求と接続は、クライアントを介さずに、サーバーへ直接に行う(WS-12、WS-26)。

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/argon2id"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/commonsecrets"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/eventlog"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/noticequeue"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres/pgtest"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/ratelimit"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/system"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/wsaccept"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/wsdelivery"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

const (
	// testAppOrigin は、テストのサーバーに与える、アプリのオリジンである。
	testAppOrigin = "http://app.test"
	// eventTimeout は、次のイベントを待つ時間の上限である。失敗を検出するためのものであり、
	// 成功する場合の所要時間には、影響しない。
	eventTimeout = 5 * time.Second
)

// syncBuffer は、複数の goroutine から書き込める、ログの出力先である。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testClock は、テストから進める、時刻の源である。時刻は、保管先の精度(マイクロ秒)で扱う。
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

// testStart は、テストの時刻の始まりである。
var testStart = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// advance は、時刻を進める。
func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// sentNotice は、送った案内である。
type sentNotice struct {
	Kind       noticeKind
	Registered bool // 登録済みであることを伝える案内
	To         string
	Language   domain.DisplayLanguage // 案内の言語
	Credential string                 // 確認のための資格。登録済みであることを伝える案内では、空
	ExpiresAt  time.Time
}

// noticeKind は、案内の種類である。登録の案内(登録済みであることを伝える案内を含む)は、ゼロ値である。
type noticeKind int

const (
	signupNotice noticeKind = iota
	secretResetNotice
	contactChangeNotice
)

// recordingNotices は、送った案内を、受けた言語とともに覚える、port.NoticeSender の実装である。
// fail に、エラーを置くと、送れなかった場合になる(RL-10)。
type recordingNotices struct {
	mu   sync.Mutex
	sent []sentNotice
	fail error
}

func (n *recordingNotices) SendSignupNotice(_ context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fail != nil {
		return n.fail
	}
	n.sent = append(n.sent, sentNotice{To: to.String(), Language: language, Credential: credential, ExpiresAt: expiresAt})
	return nil
}

func (n *recordingNotices) SendAlreadyRegisteredNotice(_ context.Context, to domain.Contact, language domain.DisplayLanguage) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fail != nil {
		return n.fail
	}
	n.sent = append(n.sent, sentNotice{Registered: true, To: to.String(), Language: language})
	return nil
}

func (n *recordingNotices) SendSecretResetNotice(_ context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	return n.record(sentNotice{Kind: secretResetNotice, To: to.String(), Language: language, Credential: credential, ExpiresAt: expiresAt})
}

func (n *recordingNotices) SendContactChangeNotice(_ context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	return n.record(sentNotice{Kind: contactChangeNotice, To: to.String(), Language: language, Credential: credential, ExpiresAt: expiresAt})
}

func (n *recordingNotices) record(notice sentNotice) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.fail != nil {
		return n.fail
	}
	n.sent = append(n.sent, notice)
	return nil
}

func (n *recordingNotices) setFailure(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.fail = err
}

// all は、送った案内を、送った順に返す。
func (n *recordingNotices) all() []sentNotice {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]sentNotice(nil), n.sent...)
}

// to は、宛先に送った案内を、送った順に返す。
func (n *recordingNotices) to(contact string) []sentNotice {
	var out []sentNotice
	for _, notice := range n.all() {
		if notice.To == contact {
			out = append(out, notice)
		}
	}
	return out
}

type testServer struct {
	t           *testing.T
	url         string
	pool        *pgxpool.Pool
	logs        *syncBuffer
	http        *http.Client
	clock       *testClock
	notices     *recordingNotices
	dispatcher  *usecase.NoticeDispatcher
	housekeeper *usecase.Housekeeper
	watcher     *usecase.PresenceWatcher
	registry    *observedRegistry
	options     serverOptions

	mu       sync.Mutex
	browsers map[string]*browser // あらかじめ置く利用者(alice、bob、carol)ごとの、既定のブラウザ
}

type serverOption func(*serverOptions)

type serverOptions struct {
	wrapTx       func(port.Transactor) port.Transactor
	wrapSessions func(port.SessionStore) port.SessionStore
	wrapReader   func(port.ConversationReader) port.ConversationReader
	wrapUsers    func(port.UserDirectory) port.UserDirectory
	limits       domain.LimitRules
	timings      wsaccept.Timings // 定期の知らせ、ping の間隔、pong を待つ時間(ADR-034、ADR-038)
}

// withTransactor は、トランザクションのポートを、差し替えた実装で包む(WS-31)。
func withTransactor(wrap func(port.Transactor) port.Transactor) serverOption {
	return func(o *serverOptions) { o.wrapTx = wrap }
}

// withSessionStore は、ログイン状態を保持するポートを、差し替えた実装で包む(RL-23)。
func withSessionStore(wrap func(port.SessionStore) port.SessionStore) serverOption {
	return func(o *serverOptions) { o.wrapSessions = wrap }
}

// withReader は、保管先を読むポートを、差し替えた実装で包む(PS-09)。
func withReader(wrap func(port.ConversationReader) port.ConversationReader) serverOption {
	return func(o *serverOptions) { o.wrapReader = wrap }
}

// withUsers は、利用者を調べるポートを、差し替えた実装で包む(PS-09)。
func withUsers(wrap func(port.UserDirectory) port.UserDirectory) serverOption {
	return func(o *serverOptions) { o.wrapUsers = wrap }
}

// withKeepalive は、定期の知らせの間隔を変える。定期の知らせを確かめるテストだけが使う(10秒を待たずに、確かめるためである)。
func withKeepalive(interval time.Duration) serverOption {
	return func(o *serverOptions) { o.timings.Keepalive = interval }
}

// withPing は、ping の間隔と、pong を待つ時間を変える。途絶えた接続の検知を確かめるテストだけが使う
// (定めた時間を待たずに、確かめるためである)。
func withPing(interval, wait time.Duration) serverOption {
	return func(o *serverOptions) { o.timings.Ping, o.timings.PongWait = interval, wait }
}

// withLimits は、上限の値を変える(RL-28)。
func withLimits(change func(rules *domain.LimitRules)) serverOption {
	return func(o *serverOptions) { change(&o.limits) }
}

// unlimited は、テストが当たらない、上限の値である。上限のテストだけが、小さな値を与える。
func unlimited() domain.LimitRules {
	rule := domain.LimitRule{Count: 1_000_000, Window: time.Hour}
	return domain.LimitRules{
		SignupRequestPerSource:    rule,
		SignupRequestPerContact:   rule,
		SignupCompletionPerSource: rule,
		LoginFailurePerContact:    rule,
		LoginFailurePerSource:     rule,
		PeerLookupPerUser:         rule,
		MessageSendPerUser:        rule,

		SecretResetRequestPerSource:    rule,
		SecretResetRequestPerContact:   rule,
		SecretResetCompletionPerSource: rule,
		ReauthenticationFailurePerUser: rule,
		ContactChangeRequestPerUser:    rule,
		ContactChangeRequestPerContact: rule,
		ProfileSavePerUser:             rule,
	}
}

// startServer は、実際の adapter を使うサーバーを、main と同じ関数で組み立てて、起動する。
func startServer(t *testing.T, opts ...serverOption) *testServer {
	t.Helper()
	options := serverOptions{limits: unlimited(), timings: wsaccept.DefaultTimings()}
	for _, opt := range opts {
		opt(&options)
	}
	return startServerOn(t, pgtest.NewDatabase(t), &testClock{now: testStart}, options)
}

// restart は、同じ保管先と、同じ時刻の源で、サーバーを組み立て直す(RL-21)。
// サーバーのメモリの上の状態(接続、上限の計数)は、引き継がれない。
func (s *testServer) restart() *testServer {
	s.t.Helper()
	return startServerOn(s.t, s.pool, s.clock, s.options)
}

func startServerOn(t *testing.T, pool *pgxpool.Pool, clock *testClock, options serverOptions) *testServer {
	t.Helper()
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	store := postgres.NewStore(pool)
	hub := wsdelivery.NewHub(logger)
	var tx port.Transactor = store
	if options.wrapTx != nil {
		tx = options.wrapTx(store)
	}
	var sessions port.SessionStore = store.Sessions()
	if options.wrapSessions != nil {
		sessions = options.wrapSessions(sessions)
	}
	var reader port.ConversationReader = store
	if options.wrapReader != nil {
		reader = options.wrapReader(store)
	}
	var users port.UserDirectory = store
	if options.wrapUsers != nil {
		users = options.wrapUsers(store)
	}
	notices := &recordingNotices{}

	registry := &observedRegistry{ConnectionRegistry: hub}

	app, err := assemble(ports{
		Users:          users,
		Reader:         reader,
		Tx:             tx,
		Sessions:       sessions,
		Signups:        store.Signups(),
		SecretResets:   store.SecretResets(),
		ContactChanges: store.ContactChanges(),
		Delivery:       hub,
		Registry:       registry,
		Connections:    hub,
		Tracker:        hub,
		Presence:       hub,
		Profiles:       hub,
		Credentials:    system.CredentialSource{},
		Hasher:         testHasher,
		CommonSecrets:  commonsecrets.NewList(),
		Notices:        notices,
		PendingNotices: noticequeue.NewQueue(),
		Limiter:        ratelimit.NewLimiter(),
		Clock:          clock,
		Events:         eventlog.NewRecorder(logger),
	}, options.limits, testAppOrigin, options.timings, logger)
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewUnstartedServer(app.Handler)
	ts.Config = newHTTPServer("", app.Handler)
	ts.Start()
	t.Cleanup(ts.Close)

	client := ts.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	s := &testServer{
		t: t, url: ts.URL, pool: pool, logs: logs, http: client,
		clock: clock, notices: notices, dispatcher: app.NoticeDispatcher, housekeeper: app.Housekeeper, watcher: app.PresenceWatcher, registry: registry, options: options,
		browsers: map[string]*browser{},
	}
	// あらかじめ置く利用者の行は、最初から置く。相手として指定されるためである。
	for name := range presetAccounts {
		s.ensurePreset(name)
	}
	return s
}

// presetUserCount は、あらかじめ置く利用者の数である。
const presetUserCount = 3

// testHasher は、秘密の計算を、実際に行う。同時に行う計算の数の上限を、テストのプロセスの全体で
// 共有するために、1つだけ作る(メモリを、約76 MiB に限る)。
var testHasher = argon2id.NewHasher()

// sweep は、片付けを、1回行う。
func (s *testServer) sweep() {
	s.t.Helper()
	if err := s.housekeeper.Sweep(context.Background()); err != nil {
		s.t.Fatalf("片付けが、完了しなかった: %v", err)
	}
}

// checkPresence は、猶予の確認を、1回行う(テストは、時刻の源を進めて、直接に呼ぶ)。エラーは、返す(PS-09 のテストが、失敗を確かめる)。
func (s *testServer) checkPresence() error {
	return s.watcher.Check(context.Background())
}

// mustCheckPresence は、猶予の確認を、1回行う。
func (s *testServer) mustCheckPresence() {
	s.t.Helper()
	if err := s.checkPresence(); err != nil {
		s.t.Fatalf("猶予の確認が、完了しなかった: %v", err)
	}
}

// observedRegistry は、配信の adapter の、接続の登録と解除を、そのまま呼び、接続の終わりの回数を数える。
// 端末が閉じた接続の終わりは、サーバーの中で、非同期に処理される。テストが、その処理を待ってから、時刻を進めるため
// である(PS-03)。振る舞いは、変えない。
type observedRegistry struct {
	port.ConnectionRegistry
	ends atomic.Int64
}

func (r *observedRegistry) Unregister(ctx context.Context, sink port.ConnectionSink, now time.Time) {
	r.ConnectionRegistry.Unregister(ctx, sink, now)
	r.ends.Add(1)
}

// closeAndWait は、端末の側から、接続を閉じ、サーバーが、接続の終わりを処理するまで待つ。
func (s *testServer) closeAndWait(c *wsClient) {
	s.t.Helper()
	before := s.registry.ends.Load()
	c.close()
	s.waitConnectionEnd(before)
}

// waitConnectionEnd は、接続の終わりの回数が、before を超えるまで待つ。
func (s *testServer) waitConnectionEnd(before int64) {
	s.t.Helper()
	deadline := time.Now().Add(eventTimeout)
	for s.registry.ends.Load() <= before {
		if time.Now().After(deadline) {
			s.t.Fatal("接続の終わりが、処理されない")
		}
		time.Sleep(time.Millisecond)
	}
}

// ---- 利用者と、ブラウザ ----

// account は、テストの利用者である。
type account struct {
	ID          string // 識別子を指定して、行を直接に作る場合だけ
	Contact     string
	Handle      string
	DisplayName string
	Secret      string
}

// あらかじめ置く利用者。ウォーキングスケルトンから引き継いだテスト(RL-41)が、名前で指定する。
// 識別子の順は、識別名の順と、わざと変えてある(WS-37)。通信の形式の participants は、識別名の昇順であり、
// domain.DirectPair は、識別子の昇順である。2つの順が同じだと、participants を DirectPair の順のまま
// 返す誤りを、テストで検出できない。登録の操作は、識別子を指定できないため、行を、直接に作る。
var presetAccounts = map[string]account{
	"alice": {ID: "00000000-0000-4000-8000-000000000003", Contact: "alice@example.com", Handle: "alice", DisplayName: "Alice", Secret: "alice passphrase for tests"},
	"bob":   {ID: "00000000-0000-4000-8000-000000000001", Contact: "bob@example.com", Handle: "bob", DisplayName: "Bob", Secret: "bob passphrase for tests"},
	"carol": {ID: "00000000-0000-4000-8000-000000000002", Contact: "carol@example.com", Handle: "carol", DisplayName: "Carol", Secret: "carol passphrase for tests"},
}

var (
	presetHashesOnce sync.Once
	presetHashes     map[string]domain.SecretHash
	presetHashesErr  error
)

// presetHash は、あらかじめ置く利用者の、保管する形の秘密を返す。計算は、テストのプロセスで、1回だけ行う。
func presetHash(t *testing.T, name string) domain.SecretHash {
	t.Helper()
	presetHashesOnce.Do(func() {
		presetHashes = map[string]domain.SecretHash{}
		for name, a := range presetAccounts {
			secret, err := domain.NewSecret(a.Secret, domain.RestoreContact(a.Contact), a.Handle)
			if err != nil {
				presetHashesErr = err
				return
			}
			hash, err := testHasher.Hash(context.Background(), secret)
			if err != nil {
				presetHashesErr = err
				return
			}
			presetHashes[name] = hash
		}
	})
	if presetHashesErr != nil {
		t.Fatal(presetHashesErr)
	}
	return presetHashes[name]
}

// ensurePreset は、あらかじめ置く利用者の行が、保管先にあるようにする。
func (s *testServer) ensurePreset(name string) account {
	s.t.Helper()
	a, ok := presetAccounts[name]
	if !ok {
		s.t.Fatalf("あらかじめ置く利用者ではない: %q", name)
	}
	_, err := s.pool.Exec(context.Background(),
		`INSERT INTO users (id, contact, handle, display_name, secret_hash) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO NOTHING`,
		a.ID, a.Contact, a.Handle, a.DisplayName, string(presetHash(s.t, name)))
	if err != nil {
		s.t.Fatal(err)
	}
	return a
}

// browser は、1つのブラウザが持つ、ログイン状態である。Cookie(資格)と、ログイン状態の識別子を持つ。
// 値を持たない browser は、何も添えない要求を送る。
type browser struct {
	Cookie    string // 資格(Cookie chat_session の値)
	SessionID string
}

// header は、要求に添えるヘッダーを返す。
func (b *browser) header() map[string]string {
	h := map[string]string{"Content-Type": "application/json"}
	if b.Cookie != "" {
		h["Cookie"] = sessionCookieName + "=" + b.Cookie
	}
	if b.SessionID != "" {
		h["X-Session-Id"] = b.SessionID
	}
	return h
}

// sessionCookieName は、資格を載せる Cookie の名前である。
const sessionCookieName = "chat_session"

// loginResponse は、ログインの要求を送り、応答を返す。cookie が空でなければ、要求に付ける
// (ログイン状態を持つブラウザでのログイン)。
func (s *testServer) loginResponse(contact, secret, cookie string) response {
	s.t.Helper()
	body, err := json.Marshal(map[string]string{"contact": contact, "secret": secret})
	if err != nil {
		s.t.Fatal(err)
	}
	header := map[string]string{"Content-Type": "application/json"}
	if cookie != "" {
		header["Cookie"] = sessionCookieName + "=" + cookie
	}
	return s.do(http.MethodPost, "/api/session", header, body)
}

// sessionCookieOf は、応答が与えた、資格の Cookie を返す。なければ、nil を返す。
func sessionCookieOf(resp response) *http.Cookie {
	for _, c := range (&http.Response{Header: resp.Header}).Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	return nil
}

// mustLogin は、ログインが完了することを確かめ、新しいブラウザを返す。
func (s *testServer) mustLogin(contact, secret string) *browser {
	s.t.Helper()
	return s.mustLoginIn(contact, secret, "")
}

// mustLoginIn は、cookie を持つブラウザで、ログインする。
func (s *testServer) mustLoginIn(contact, secret, cookie string) *browser {
	s.t.Helper()
	resp := s.loginResponse(contact, secret, cookie)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("ログインが完了しなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.Session
	decodeStrict(s.t, resp.Body, &out)
	c := sessionCookieOf(resp)
	if c == nil || c.Value == "" || out.SessionId == "" {
		s.t.Fatalf("資格か、ログイン状態の識別子が、与えられていない: %v %s", resp.Header, resp.Body)
	}
	return &browser{Cookie: c.Value, SessionID: out.SessionId}
}

// newBrowser は、あらかじめ置く利用者として、新しいブラウザで、ログインする。
func (s *testServer) newBrowser(name string) *browser {
	s.t.Helper()
	a := s.ensurePreset(name)
	return s.mustLogin(a.Contact, a.Secret)
}

// as は、名前に当たる、既定のブラウザを返す。あらかじめ置く利用者(alice、bob、carol)は、最初に使うときに、
// 行を作って、ログインする。そのほかの名前(空を含む)は、何も添えないブラウザになる
// (ログイン状態がない要求を送るために使う)。
func (s *testServer) as(name string) *browser {
	s.t.Helper()
	if _, ok := presetAccounts[name]; !ok {
		return &browser{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.browsers[name]; ok {
		return b
	}
	b := s.newBrowser(name)
	s.browsers[name] = b
	return b
}

// auth は、名前に当たる、既定のブラウザの、要求に添えるヘッダーを返す。
func (s *testServer) auth(name string) map[string]string {
	s.t.Helper()
	return s.as(name).header()
}

// requestSignup は、登録の申し込みの要求を送る。端末の表示言語の指定は、添えない(既定の言語になる)。
func (s *testServer) requestSignup(contact string) response {
	s.t.Helper()
	body, err := json.Marshal(map[string]string{"contact": contact})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.requestSignupRaw(body)
}

// requestSignupIn は、端末の表示言語の指定を添えて、登録の申し込みの要求を送る。
// designationJSON は、指定の、JSON の値である(文字列でない値も、与えられる)。
func (s *testServer) requestSignupIn(contact, designationJSON string) response {
	s.t.Helper()
	body, err := json.Marshal(map[string]any{"contact": contact, "displayLanguage": json.RawMessage(designationJSON)})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.requestSignupRaw(body)
}

// requestSignupRaw は、登録の申し込みの要求を、本文をそのまま送る。
func (s *testServer) requestSignupRaw(body []byte) response {
	s.t.Helper()
	return s.do(http.MethodPost, "/api/signups", map[string]string{"Content-Type": "application/json"}, body)
}

// mustRequestSignup は、申し込みが完了することを確かめ、その連絡先に送った、最新の案内の資格を返す。
// normalized は、揃えた後の連絡先である。
func (s *testServer) mustRequestSignup(contact, normalized string) string {
	s.t.Helper()
	resp := s.requestSignup(contact)
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		s.t.Fatalf("申し込みが完了しなかった: %d %s", resp.Status, resp.Body)
	}
	notices := s.notices.to(normalized)
	if len(notices) == 0 || notices[len(notices)-1].Credential == "" {
		s.t.Fatalf("登録を続けるための案内が、送られていない: %+v", s.notices.all())
	}
	return notices[len(notices)-1].Credential
}

// completeSignup は、登録の完了の要求を送る。
func (s *testServer) completeSignup(credential, handle, displayName, secret string) response {
	s.t.Helper()
	body, err := json.Marshal(map[string]string{"signupCredential": credential, "handle": handle, "displayName": displayName, "secret": secret})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.do(http.MethodPost, "/api/users", map[string]string{"Content-Type": "application/json"}, body)
}

// mustRegister は、申し込みから、案内の資格での完了までを行う。連絡先は、揃えた後の形で指定する。
func (s *testServer) mustRegister(a account) {
	s.t.Helper()
	credential := s.mustRequestSignup(a.Contact, a.Contact)
	resp := s.completeSignup(credential, a.Handle, a.DisplayName, a.Secret)
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		s.t.Fatalf("登録が完了しなかった: %d %s", resp.Status, resp.Body)
	}
}

// findUser は、b として、相手を特定する要求を送る。
func (s *testServer) findUser(b *browser, handle string) response {
	s.t.Helper()
	return s.do(http.MethodGet, "/api/users/"+handle, b.header(), nil)
}

// logout は、b として、ログアウトの要求を送る。
func (s *testServer) logout(b *browser) response {
	s.t.Helper()
	return s.do(http.MethodDelete, "/api/session", b.header(), nil)
}

// getSession は、cookie だけを添えて、現在のログイン状態を確かめる要求を送る。
func (s *testServer) getSession(cookie string) response {
	s.t.Helper()
	header := map[string]string{}
	if cookie != "" {
		header["Cookie"] = sessionCookieName + "=" + cookie
	}
	return s.do(http.MethodGet, "/api/session", header, nil)
}

// response は、HTTP の応答である。
type response struct {
	Status int
	Header http.Header
	Body   []byte
}

// do は、サーバーへ、HTTP の要求を送る。
func (s *testServer) do(method, path string, header map[string]string, body []byte) response {
	s.t.Helper()
	req, err := http.NewRequest(method, s.url+path, bytes.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	for name, value := range header {
		req.Header.Set(name, value)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return response{Status: resp.StatusCode, Header: resp.Header, Body: data}
}

func messagesPath(peer string) string {
	return "/api/direct-conversations/" + peer + "/messages"
}

// conversationMessagesPath は、会話を、会話の識別子で指定する操作のパスである(ADR-048)。
func conversationMessagesPath(conversation string) string {
	return "/api/conversations/" + conversation + "/messages"
}

// unknownConversation は、形式は正しく、存在しない会話の識別子である。
const unknownConversation = "c0000000-0000-4000-8000-00000000abcd"

// profilePath は、プロフィールを保存する操作のパスである。
const profilePath = "/api/account/profile"

// saveProfileRaw は、b として、要求の本文をそのまま送って、プロフィールを保存する。
func (s *testServer) saveProfileRaw(b *browser, body string) response {
	s.t.Helper()
	return s.do(http.MethodPatch, profilePath, b.header(), []byte(body))
}

// saveProfile は、b として、fields(handle、displayName の、一方か両方)を送って、プロフィールを保存する。
func (s *testServer) saveProfile(b *browser, fields map[string]string) response {
	s.t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.saveProfileRaw(b, string(raw))
}

// mustSaveProfile は、保存が完了することを確かめ、応答のプロフィールを、定めた項目だけを許して読む。
func (s *testServer) mustSaveProfile(b *browser, fields map[string]string) openapi.Profile {
	s.t.Helper()
	resp := s.saveProfile(b, fields)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("保存が完了しなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.Profile
	decodeStrict(s.t, resp.Body, &out)
	return out
}

// sendToConversationFrom は、b として、会話の識別子で指定して、メッセージを送る。
func (s *testServer) sendToConversationFrom(b *browser, conversation, body string) response {
	s.t.Helper()
	raw, err := json.Marshal(map[string]string{"sendId": newSendID(s.t), "body": body})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.do(http.MethodPost, conversationMessagesPath(conversation), b.header(), raw)
}

// conversationHistoryFrom は、b として、会話の識別子で指定して、履歴を取得する。query は、? から始まるクエリ
// (空でもよい)である。
func (s *testServer) conversationHistoryFrom(b *browser, conversation, query string) response {
	s.t.Helper()
	return s.do(http.MethodGet, conversationMessagesPath(conversation)+query, b.header(), nil)
}

// sendRaw は、actor として、peer へ、要求の本文をそのまま送る。
func (s *testServer) sendRaw(actor, peer string, rawBody []byte) response {
	s.t.Helper()
	return s.do(http.MethodPost, messagesPath(peer), s.auth(actor), rawBody)
}

// sendFrom は、b として、peer へ、メッセージを送る。
func (s *testServer) sendFrom(b *browser, peer, body string) response {
	s.t.Helper()
	raw, err := json.Marshal(map[string]string{"sendId": newSendID(s.t), "body": body})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.do(http.MethodPost, messagesPath(peer), b.header(), raw)
}

// historyFrom は、b として、peer との会話の履歴を取得する。
func (s *testServer) historyFrom(b *browser, peer string) response {
	s.t.Helper()
	return s.do(http.MethodGet, messagesPath(peer), b.header(), nil)
}

// conversationsPath は、会話の一覧を取得する操作のパスである。
const conversationsPath = "/api/direct-conversations"

// listFrom は、b として、会話の一覧を取得する。query は、? から始まるクエリ(空でもよい)である。
func (s *testServer) listFrom(b *browser, query string) response {
	s.t.Helper()
	return s.do(http.MethodGet, conversationsPath+query, b.header(), nil)
}

// mustListFrom は、一覧の取得が完了することを確かめ、応答を、定めた項目だけを許して読む。
func (s *testServer) mustListFrom(b *browser, query string) openapi.ConversationList {
	s.t.Helper()
	resp := s.listFrom(b, query)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("一覧を取得できなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.ConversationList
	decodeStrict(s.t, resp.Body, &out)
	if out.Conversations == nil {
		s.t.Fatalf("conversations が、配列ではない: %s", resp.Body)
	}
	return out
}

// mustListAll は、一覧を、続きがなくなるまで取得し、取得した順に返す。取得の回数も返す。
func (s *testServer) mustListAll(b *browser) ([]openapi.ConversationSummary, int) {
	s.t.Helper()
	var all []openapi.ConversationSummary
	query := ""
	for pages := 1; ; pages++ {
		page := s.mustListFrom(b, query)
		all = append(all, page.Conversations...)
		if page.NextCursor == nil {
			return all, pages
		}
		if *page.NextCursor == "" {
			s.t.Fatal("nextCursor が、空の文字列である")
		}
		query = "?cursor=" + url.QueryEscape(*page.NextCursor)
	}
}

// historyPageFrom は、b として、peer との会話の履歴を、クエリを添えて取得し、応答を読む。
func (s *testServer) historyPageFrom(b *browser, peer, query string) openapi.MessageList {
	s.t.Helper()
	resp := s.do(http.MethodGet, messagesPath(peer)+query, b.header(), nil)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("履歴を取得できなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.MessageList
	decodeStrict(s.t, resp.Body, &out)
	if out.Messages == nil {
		s.t.Fatalf("messages が、配列ではない: %s", resp.Body)
	}
	return out
}

// mustSendMany は、actor から peer へ、n 通を送る(件数を満たすデータは、操作で用意する。ADR-033。送信の頻度の上限は、当たらない値である)。
func (s *testServer) mustSendMany(actor, peer string, n int) []openapi.Message {
	s.t.Helper()
	sent := make([]openapi.Message, 0, n)
	for i := 0; i < n; i++ {
		sent = append(sent, s.mustSend(actor, peer, fmt.Sprintf("message %03d", i+1)))
	}
	return sent
}

// mustSeedPeers は、相手になるだけの利用者 n 人の行を、保管先に直接作り、識別名を返す(あらかじめ置く利用者と、同じ手段である)。
// 識別名は、prefix に、2桁の番号を付けたものである。保管する形の秘密は、あらかじめ置く利用者(bob)のものを使う。
// この利用者では、ログインしない。
func (s *testServer) mustSeedPeers(prefix string, n int) []string {
	s.t.Helper()
	hash := string(presetHash(s.t, "bob"))
	handles := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		handle := fmt.Sprintf("%s%02d", prefix, i)
		if _, err := s.pool.Exec(context.Background(),
			"INSERT INTO users (contact, handle, display_name, secret_hash) VALUES ($1, $2, $3, $4)",
			handle+"@example.com", handle, "Peer "+handle, hash); err != nil {
			s.t.Fatal(err)
		}
		handles = append(handles, handle)
	}
	return handles
}

// sendBodyJSON は、本文の項目を、JSON の表現のまま指定して送る。
// 対にならないサロゲートのエスケープなど、文字列として正しくない本文を送るために使う。
func (s *testServer) sendBodyJSON(actor, peer, sendID, bodyJSON string) response {
	s.t.Helper()
	return s.sendRaw(actor, peer, []byte(`{"sendId":"`+sendID+`","body":`+bodyJSON+`}`))
}

// send は、actor として、peer へ、メッセージを送る。
func (s *testServer) send(actor, peer, sendID, body string) response {
	s.t.Helper()
	raw, err := json.Marshal(map[string]string{"sendId": sendID, "body": body})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.sendRaw(actor, peer, raw)
}

// mustSend は、送信が完了することを確かめ、保管されたメッセージを返す。
func (s *testServer) mustSend(actor, peer, body string) openapi.Message {
	s.t.Helper()
	return s.mustSendWithID(actor, peer, newSendID(s.t), body)
}

func (s *testServer) mustSendWithID(actor, peer, sendID, body string) openapi.Message {
	s.t.Helper()
	resp := s.send(actor, peer, sendID, body)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("送信が完了しなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.SendMessageResponse
	decodeStrict(s.t, resp.Body, &out)
	return out.Message
}

// history は、actor として、peer との会話の履歴を取得する。
func (s *testServer) history(actor, peer string) response {
	s.t.Helper()
	return s.do(http.MethodGet, messagesPath(peer), s.auth(actor), nil)
}

// mustHistory は、履歴の取得が完了することを確かめ、メッセージの一覧を返す。
func (s *testServer) mustHistory(actor, peer string) []openapi.Message {
	s.t.Helper()
	resp := s.history(actor, peer)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("履歴を取得できなかった: %d %s", resp.Status, resp.Body)
	}
	var out openapi.MessageList
	decodeStrict(s.t, resp.Body, &out)
	if out.Messages == nil {
		s.t.Fatalf("messages が、配列ではない: %s", resp.Body)
	}
	return out.Messages
}

// count は、保管先の表の行の数を、直接に調べる。
func (s *testServer) count(table string) int {
	s.t.Helper()
	var n int
	if err := s.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

// requireStored は、保管先の、会話とメッセージの行の数を確かめる。
func (s *testServer) requireStored(conversations, messages int) {
	s.t.Helper()
	if got := s.count("conversations"); got != conversations {
		s.t.Fatalf("会話の行の数が違う: got %d, want %d", got, conversations)
	}
	if got := s.count("messages"); got != messages {
		s.t.Fatalf("メッセージの行の数が違う: got %d, want %d", got, messages)
	}
}

// decodeStrict は、JSON を、未知の項目を許さずに復号する。
func decodeStrict(t *testing.T, data []byte, v any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("応答を復号できない: %v: %s", err, data)
	}
}

// requireError は、応答が、指定した状態と code の、拒否またはエラーの応答であることを確かめる。
// 応答は、code だけを持つ(WS-30)。
func requireError(t *testing.T, resp response, status int, code string) {
	t.Helper()
	if resp.Status != status {
		t.Fatalf("状態が違う: got %d, want %d (%s)", resp.Status, status, resp.Body)
	}
	if got, want := string(resp.Body), `{"code":"`+code+`"}`; got != want {
		t.Fatalf("応答の本文が違う: got %s, want %s", got, want)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type が違う: %q", got)
	}
}

// newSendID は、送信の識別子(UUID の形の文字列)を作る。
func newSendID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// wsClient は、WebSocket の接続(端末)である。
type wsClient struct {
	t    *testing.T
	s    *testServer
	conn *websocket.Conn
	// ready は、受信を開始できたことの知らせが運んだ、プレゼンスの一覧である(ADR-040)。
	ready []openapi.Presence
	// self は、知らせが運んだ、本人のプロフィールである(ADR-049)。
	self openapi.Profile
}

// wsEvent は、端末が受け取ったイベントである。
type wsEvent struct {
	Type      string
	Message   openapi.Message
	Peer      openapi.Profile      // メッセージの配信の、届けた相手から見た相手のプロフィール(peer)
	Profile   openapi.ProfileEvent // プロフィールの配信(profile)
	Presence  openapi.Presence     // プレゼンスの配信(presence)
	Presences []openapi.Presence   // 知らせ(ready)の、プレゼンスの一覧
	Self      openapi.Profile      // 知らせ(ready)の、本人のプロフィール
	Raw       []byte               // イベントの全体
	RawMsg    json.RawMessage      // message の項目
}

// realtimeURLOf は、b の、WebSocket の接続先を返す。ログイン状態の識別子を、クエリで添える。
func (s *testServer) realtimeURLOf(b *browser) string {
	u := "ws" + strings.TrimPrefix(s.url, "http") + "/api/realtime"
	if b.SessionID != "" {
		u += "?session=" + b.SessionID
	}
	return u
}

// realtimeURL は、名前に当たる、既定のブラウザの、接続先を返す。
func (s *testServer) realtimeURL(user string) string {
	return s.realtimeURLOf(s.as(user))
}

// dialAs は、b として、WebSocket の接続を確立する要求を送る。資格は、Cookie で添える。
// origin が空でなければ、Origin ヘッダーを付ける。
func (s *testServer) dialAs(b *browser, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
	defer cancel()
	header := http.Header{}
	if origin != "" {
		header.Set("Origin", origin)
	}
	if b.Cookie != "" {
		header.Set("Cookie", sessionCookieName+"="+b.Cookie)
	}
	return websocket.Dial(ctx, s.realtimeURLOf(b), &websocket.DialOptions{HTTPClient: s.http, HTTPHeader: header})
}

// dial は、名前に当たる、既定のブラウザとして、接続を確立する要求を送る。
func (s *testServer) dial(user, origin string) (*websocket.Conn, *http.Response, error) {
	return s.dialAs(s.as(user), origin)
}

// connect は、user として接続を確立し、受信を開始できたことの知らせ(ready)を受けるまで待つ。
// 戻った時点で、この接続は、配信の宛先として登録されている(ADR-010)。
func (s *testServer) connect(user string) *wsClient {
	s.t.Helper()
	return s.connectAs(s.as(user))
}

// connectAs は、b として接続を確立する。同じ b での複数の接続は、同じブラウザの、複数のタブに当たる。
func (s *testServer) connectAs(b *browser) *wsClient {
	s.t.Helper()
	conn, _, err := s.dialAs(b, testAppOrigin)
	if err != nil {
		s.t.Fatalf("接続できない: %v", err)
	}
	conn.SetReadLimit(1 << 20)
	c := &wsClient{t: s.t, s: s, conn: conn}
	s.t.Cleanup(func() { _ = conn.CloseNow() })

	first := c.nextIncludingKeepalive()
	if first.Type != "ready" {
		s.t.Fatalf("最初のイベントが、ready ではない: %s", first.Raw)
	}
	c.ready = first.Presences
	c.self = first.Self
	return c
}

// requireRejectedDial は、b としての接続の確立が、指定した状態と code で、拒否されることを確かめる。
func (s *testServer) requireRejectedDial(b *browser, status int, code string) {
	s.t.Helper()
	conn, resp, err := s.dialAs(b, testAppOrigin)
	if err == nil {
		_ = conn.CloseNow()
		s.t.Fatal("接続が、確立された")
	}
	if resp == nil || resp.StatusCode != status {
		s.t.Fatalf("接続の確立の応答が違う: %v", resp)
	}
	data, _ := io.ReadAll(resp.Body)
	if string(data) != `{"code":"`+code+`"}` {
		s.t.Fatalf("接続の確立の応答の本文が違う: %s", data)
	}
}

// statusSessionEnded は、ログイン状態が無効になった接続を閉じる、終了コードである(ADR-014)。
const statusSessionEnded websocket.StatusCode = 4401

// requireSessionEnded は、接続が、次に、ログイン状態が無効になったことを示す終了コードで
// 閉じられることを確かめる。閉じられる前に、メッセージが届いた場合は、失敗とする。
func (c *wsClient) requireSessionEnded() {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
	defer cancel()
	_, data, err := c.conn.Read(ctx)
	for err == nil && skippedBeforeClose(data) {
		// 定期の知らせと、プレゼンスの配信は、読み飛ばす。
		_, data, err = c.conn.Read(ctx)
	}
	if err == nil {
		c.t.Fatalf("接続が閉じられる前に、イベントが届いた: %s", data)
	}
	var closeErr websocket.CloseError
	if !errors.As(err, &closeErr) || closeErr.Code != statusSessionEnded {
		c.t.Fatalf("終了コードが違う: %v", err)
	}
}

// skippedBeforeClose は、イベントが、定期の知らせか、プレゼンスの配信であるかを返す。種類は、復号して見分ける。
func skippedBeforeClose(data []byte) bool {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return false
	}
	return head.Type == "keepalive" || head.Type == "presence"
}

// next は、次のイベントを待って返す。定期の知らせ(ADR-034)と、プレゼンスの配信(ADR-040)は、読み飛ばす。
// 定期の知らせを確かめるテストは、nextIncludingKeepalive を、プレゼンスを確かめるテストは、nextIncludingPresence を使う。
func (c *wsClient) next() wsEvent {
	c.t.Helper()
	for {
		ev := c.nextIncludingPresence()
		if ev.Type != "presence" {
			return ev
		}
	}
}

// nextIncludingPresence は、定期の知らせだけを読み飛ばして、次のイベントを待って返す。
func (c *wsClient) nextIncludingPresence() wsEvent {
	c.t.Helper()
	for {
		ev := c.nextIncludingKeepalive()
		if ev.Type != "keepalive" {
			return ev
		}
	}
}

// nextIncludingKeepalive は、定期の知らせを含めて、次のイベントを待って返す。
func (c *wsClient) nextIncludingKeepalive() wsEvent {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
	defer cancel()

	typ, data, err := c.conn.Read(ctx)
	if err != nil {
		c.t.Fatalf("次のイベントを受け取れない: %v", err)
	}
	if typ != websocket.MessageText {
		c.t.Fatalf("テキストのメッセージではない: %v", typ)
	}

	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		c.t.Fatalf("イベントを復号できない: %v: %s", err, data)
	}
	ev := wsEvent{Type: head.Type, Raw: data}
	if head.Type == "message" {
		var body struct {
			Type    string          `json:"type"`
			Message json.RawMessage `json:"message"`
			Peer    openapi.Profile `json:"peer"`
		}
		decodeStrict(c.t, data, &body)
		ev.Peer = body.Peer
		ev.RawMsg = body.Message
		decodeStrict(c.t, body.Message, &ev.Message)
	}
	// PS-13: 知らせと、プレゼンスの配信は、厳密に復号する。定めた項目だけを持つ。
	if head.Type == "ready" {
		var body openapi.ReadyEvent
		decodeStrict(c.t, data, &body)
		if body.Presences == nil {
			c.t.Fatalf("知らせが、プレゼンスの一覧を持たない: %s", data)
		}
		ev.Presences = body.Presences
		ev.Self = body.Self
	}
	// PF-12: プロフィールの配信は、厳密に復号する。
	if head.Type == "profile" {
		decodeStrict(c.t, data, &ev.Profile)
	}
	if head.Type == "presence" {
		var body openapi.PresenceEvent
		decodeStrict(c.t, data, &body)
		ev.Presence = body.Presence
	}
	return ev
}

// requireNext は、端末が次に受け取るイベントが、want のメッセージであることを確かめる。
//
// 「配信されない」ことの判定に使う(番兵)。Deliver は、送信待ちの列に加えるまでを、送信の完了の
// 応答より前に終える。列は、加えた順に届く。そこで、届かないはずのメッセージMの後に、届くはずの
// 番兵Sを送り、次に受け取るのがSであることを確かめる。Mが届いていれば、Sより先に現れる。
func (c *wsClient) requireNext(want openapi.Message) wsEvent {
	c.t.Helper()
	ev := c.next()
	if ev.Type != "message" {
		c.t.Fatalf("メッセージのイベントではない: %s", ev.Raw)
	}
	if !sameMessage(ev.Message, want) {
		c.t.Fatalf("次に受け取ったイベントが違う:\n got %s\nwant %+v", ev.Raw, want)
	}
	return ev
}

// requirePresence は、端末が次に受け取るイベント(定期の知らせを除く)が、端末の利用者と handle の間の会話の
// 識別子を運ぶ、online のプレゼンスの配信であることを確かめる(ADR-048)。
func (c *wsClient) requirePresence(handle string, online bool) {
	c.t.Helper()
	want := openapi.Presence{ConversationId: c.s.conversationID(c.self.Handle, handle), Online: online}
	ev := c.nextIncludingPresence()
	if ev.Type != "presence" || ev.Presence != want {
		c.t.Fatalf("プレゼンスの配信が違う: %s, want %s %v", ev.Raw, handle, online)
	}
}

// requireNextIncludingPresence は、端末が次に受け取るイベント(定期の知らせを除く)が、want のメッセージである
// ことを確かめる。プレゼンスが届かないことの判定に使う(番兵。requireNext と同じ考え方である)。
// プレゼンスの配信は、送信待ちの列に加えるまでを、変化を起こした操作か、猶予の確認の中で終える。
func (c *wsClient) requireNextIncludingPresence(want openapi.Message) {
	c.t.Helper()
	ev := c.nextIncludingPresence()
	if ev.Type != "message" || !sameMessage(ev.Message, want) {
		c.t.Fatalf("次に受け取ったイベントが違う:\n got %s\nwant %+v", ev.Raw, want)
	}
}

// requireReady は、知らせが運んだ、プレゼンスの一覧が、want(識別名から、オンラインかどうか)と一致することを確かめる。
func (c *wsClient) requireReady(want map[string]bool) {
	c.t.Helper()
	got := map[string]bool{}
	for _, p := range c.ready {
		handle := c.s.peerHandleIn(p.ConversationId, c.self.Handle)
		if _, dup := got[handle]; dup {
			c.t.Fatalf("プレゼンスの一覧に、同じ利用者が、重ねて含まれる: %+v", c.ready)
		}
		got[handle] = p.Online
	}
	if !maps.Equal(got, want) {
		c.t.Fatalf("プレゼンスの一覧が違う: %v, want %v", got, want)
	}
}

func (c *wsClient) close() {
	_ = c.conn.Close(websocket.StatusNormalClosure, "")
}

// sameMessage は、2つのメッセージが、すべての項目で一致するかを返す。
// flag は、応答の、省いてよい真偽の項目を読む。省かれていれば、偽とする。
func flag(p *bool) bool {
	return p != nil && *p
}

// 送信者が、受け取った利用者自身か(own)は、受け取った利用者ごとに異なるため、比べない(PF-15)。own は、
// 確かめるテストが、受け取った利用者ごとに比べる。
func sameMessage(a, b openapi.Message) bool {
	a.Own, b.Own = false, false
	return canonicalJSON(a) == canonicalJSON(b)
}

func canonicalJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// forbiddenInResponses は、応答に含まれてはならない文字列である(WS-30)。
// 呼び出しの経路、保管先の構造や問い合わせの内容、ファイルの場所、使用しているソフトウェアを表す。
var forbiddenInResponses = []string{
	"goroutine", "panic", "runtime.", ".go:", ".go ", "github.com", "golang", "net/http",
	"internal/", "usecase", "adapter", "pgx", "pgconn", "postgres", "PostgreSQL", "SQLSTATE",
	"SELECT", "INSERT", "conversations", "messages_", "/home/", "/usr/", "coder", "oapi", "openapi",
	"json:", "unmarshal", "Unmarshal",
}

// requireNoInternals は、応答が、内部の構造が分かる情報を含まないことを確かめる。
func requireNoInternals(t *testing.T, resp response) {
	t.Helper()
	for _, s := range forbiddenInResponses {
		if bytes.Contains(resp.Body, []byte(s)) {
			t.Fatalf("応答の本文が、内部の情報(%q)を含む: %s", s, resp.Body)
		}
	}
	for _, name := range []string{"Server", "X-Powered-By", "Via"} {
		if values := resp.Header.Values(name); len(values) != 0 {
			t.Fatalf("応答のヘッダーに、ソフトウェアの情報がある: %s: %v", name, values)
		}
	}
	requireNoCORS(t, resp)
}

// requireNoCORS は、応答に、CORS のヘッダーがないことを確かめる(WS-29)。
func requireNoCORS(t *testing.T, resp response) {
	t.Helper()
	for name := range resp.Header {
		if strings.HasPrefix(strings.ToLower(name), "access-control-") {
			t.Fatalf("応答に、CORS のヘッダーがある: %s", name)
		}
	}
}

// logLines は、ログの出力を、行ごとに復号して返す。
func (s *testServer) logLines() []map[string]any {
	s.t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(s.logs.String()), "\n") {
		if line == "" {
			continue
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			s.t.Fatalf("ログの行を、復号できない: %v: %s", err, line)
		}
		lines = append(lines, v)
	}
	return lines
}

// eventsOf は、指定した種類の、出来事の記録を、記録された順に返す。
func (s *testServer) eventsOf(kind string) []map[string]any {
	s.t.Helper()
	var events []map[string]any
	for _, line := range s.logLines() {
		if line["msg"] == eventlog.Message && line["event"] == kind {
			events = append(events, line)
		}
	}
	return events
}

// userID は、連絡先に当たる利用者の、識別子を、保管先から、直接に調べる。
// conversationID は、識別名が a と b(大文字と小文字を区別しない)の利用者の間の会話の識別子を、保管先から
// 読む。会話がなければ、テストを失敗にする。
func (s *testServer) conversationID(a, b string) string {
	s.t.Helper()
	var id string
	err := s.pool.QueryRow(context.Background(), `
		SELECT c.id::text FROM conversations c
		JOIN users x ON x.id IN (c.user_low, c.user_high)
		JOIN users y ON y.id IN (c.user_low, c.user_high)
		WHERE lower(x.handle) = lower($1) AND lower(y.handle) = lower($2) AND x.id <> y.id`, a, b).Scan(&id)
	if err != nil {
		s.t.Fatalf("%s と %s の会話を読めない: %v", a, b, err)
	}
	return id
}

// peerHandleIn は、会話 conversation の参加者のうち、識別名が self でない利用者の識別名を、保管先から読む。
// self が参加者でなければ、テストを失敗にする。
func (s *testServer) peerHandleIn(conversation, self string) string {
	s.t.Helper()
	var handle string
	err := s.pool.QueryRow(context.Background(), `
		SELECT y.handle FROM conversations c
		JOIN users x ON x.id IN (c.user_low, c.user_high)
		JOIN users y ON y.id IN (c.user_low, c.user_high)
		WHERE c.id::text = $1 AND x.handle = $2 AND y.id <> x.id`, conversation, self).Scan(&handle)
	if err != nil {
		s.t.Fatalf("会話 %s の、%s の相手を読めない: %v", conversation, self, err)
	}
	return handle
}

func (s *testServer) userID(contact string) string {
	s.t.Helper()
	var id string
	if err := s.pool.QueryRow(context.Background(), "SELECT id::text FROM users WHERE contact = $1", contact).Scan(&id); err != nil {
		s.t.Fatal(err)
	}
	return id
}
