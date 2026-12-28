package apptest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore"
	"github.com/AkinoriS83/ca-chat-app/server/internal/app"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ハンドラーから保管までを、成果物と同じつなぎ方(app.New)で通す。
//
// 保管は、テストのための PostgreSQL(compose.yaml の postgres-test)である。保管データは、消さない。
// テストごとに、実行ごとに異なる、利用者の識別子を使い、ほかのテストが書いた保管データに、依らない。
// 出力ポート Users は、テストが渡した識別子だけが居るとする、偽の実装に替える。
// 固定ユーザーを通る確認は、固定ユーザーのアダプターのテストと、E2Eテストで行う。

// fakeUsers は、出力ポート Users の、偽の実装。渡した識別子だけが、居る。空の識別子と、渡していない識別子は、居ない。
type fakeUsers map[domain.UserID]bool

var _ outport.Users = fakeUsers{}

func (f fakeUsers) Exists(id domain.UserID) bool { return f[id] }

// fakeNotifier は、出力ポート Notifier の、偽の実装。送られた案内を、連絡先ごとに覚える。
type fakeNotifier struct {
	mu   sync.Mutex
	sent map[string][]notice
	err  error
}

// notice は、送られた案内。登録済みの案内では、行き先が、空である。
type notice struct {
	link      string
	expiresAt time.Time
}

func (f *fakeNotifier) add(to domain.Contact, n notice) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent[to.String()] = append(f.sent[to.String()], n)
	return nil
}

func (f *fakeNotifier) SendConfirmation(_ context.Context, _ time.Time, to domain.Contact, link string, expiresAt time.Time) error {
	return f.add(to, notice{link: link, expiresAt: expiresAt})
}

func (f *fakeNotifier) SendAlreadyRegistered(_ context.Context, _ time.Time, to domain.Contact) error {
	return f.add(to, notice{})
}

// last は、連絡先に送られた、最後の案内を返す。
func (f *fakeNotifier) last(t *testing.T, contact string) notice {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	sent := f.sent[contact]
	if len(sent) == 0 {
		t.Fatalf("案内が、送られていない")
	}
	return sent[len(sent)-1]
}

// syncBuffer は、同時に書き込める、記録の書き込み先。
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// env は、テストごとの、サーバーと、利用者。
type env struct {
	t        *testing.T
	srv      *httptest.Server
	store    *pgstore.Store
	notifier *fakeNotifier
	log      *syncBuffer

	// alice、bob、carol は、居る利用者。stranger は、居ない利用者。どれも、実行ごとに異なる。
	alice, bob, carol, stranger string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pgURL := os.Getenv("CHAT_TEST_PG_URL")
	file := os.Getenv("CHAT_TEST_PG_PASSWORD_FILE")
	if pgURL == "" || file == "" {
		t.Fatal("CHAT_TEST_PG_URL と、CHAT_TEST_PG_PASSWORD_FILE が、指定されていない。make server-test で実行する")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("パスワードのファイルを、読めない: %v", err)
	}
	store, err := pgstore.Open(context.Background(), pgURL, strings.TrimRight(string(raw), "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	suffix := "-" + randomHex(t, 8)
	e := &env{
		t: t, store: store, notifier: &fakeNotifier{sent: map[string][]notice{}}, log: &syncBuffer{},
		alice: "alice" + suffix, bob: "bob" + suffix, carol: "carol" + suffix, stranger: "stranger" + suffix,
	}
	// 時間で消す部品は、動かさない。
	handler, closeStreams, _ := app.New(app.Config{
		Users:       fakeUsers{domain.UserID(e.alice): true, domain.UserID(e.bob): true, domain.UserID(e.carol): true},
		Accounts:    store,
		Sessions:    store,
		Messages:    store,
		Notifier:    e.notifier,
		AppURL:      "http://localhost:8080/",
		StaticDir:   t.TempDir(),
		AllowedHost: "127.0.0.1",
		Log:         e.log,
	})
	e.srv = httptest.NewServer(handler)
	t.Cleanup(e.srv.Close)
	// 配信の接続を、先に閉じさせる(後から登録した処理が、先に動く)。
	t.Cleanup(closeStreams)
	return e
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(buf)
}

// newUUID は、乱数から作った、UUID の文字列の形の値を返す。
func newUUID(t *testing.T) string {
	t.Helper()
	h := randomHex(t, 16)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// response は、応答の、状態コードと、本体。
type response struct {
	status int
	body   string
}

// message は、端末へ渡されるメッセージ。送信の完了、履歴、配信で、同じ形である。
type message struct {
	ConversationID string `json:"conversationId"`
	Position       int64  `json:"position"`
	SenderID       string `json:"senderId"`
	SentAt         string `json:"sentAt"`
	Body           string `json:"body"`
}

// do は、要求を送る。actor が空でなければ、名乗りを添える。
func (e *env) do(method, target, actor, body string) response {
	e.t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.srv.URL+target, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	if actor != "" {
		req.Header.Set("X-Chat-User", actor)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return response{status: resp.StatusCode, body: string(data)}
}

// sendBody は、送信の本体を作る。値が空の項目は、含めない。
func sendBody(t *testing.T, conversationID, partner, sendID, body string) string {
	t.Helper()
	fields := map[string]string{}
	for name, value := range map[string]string{"conversationId": conversationID, "partnerId": partner, "sendId": sendID} {
		if value != "" {
			fields[name] = value
		}
	}
	fields["body"] = body
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// sendTo は、相手を指定する形で、送信する。
func (e *env) sendTo(actor, partner, sendID, body string) response {
	e.t.Helper()
	return e.do("POST", "/api/messages", actor, sendBody(e.t, "", partner, sendID, body))
}

// sendIn は、会話を指定する形で、送信する。
func (e *env) sendIn(actor, conversationID, sendID, body string) response {
	e.t.Helper()
	return e.do("POST", "/api/messages", actor, sendBody(e.t, conversationID, "", sendID, body))
}

// mustSendTo は、相手を指定する形の送信が、完了することを確かめて、メッセージを返す。
func (e *env) mustSendTo(actor, partner, body string) message {
	e.t.Helper()
	return mustMessage(e.t, e.sendTo(actor, partner, newUUID(e.t), body))
}

// mustSendIn は、会話を指定する形の送信が、完了することを確かめて、メッセージを返す。
func (e *env) mustSendIn(actor, conversationID, body string) message {
	e.t.Helper()
	return mustMessage(e.t, e.sendIn(actor, conversationID, newUUID(e.t), body))
}

func mustMessage(t *testing.T, resp response) message {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("送信が、完了しない: %d %s", resp.status, resp.body)
	}
	var msg message
	if err := json.Unmarshal([]byte(resp.body), &msg); err != nil {
		t.Fatalf("応答を、読めない: %v: %s", err, resp.body)
	}
	return msg
}

// findConversation は、相手との会話を求めて、会話の識別子を返す。成立していない場合は、空である。
func (e *env) findConversation(actor, partner string) string {
	e.t.Helper()
	resp := e.do("GET", "/api/conversations?partner="+url.QueryEscape(partner), actor, "")
	if resp.status != http.StatusOK {
		e.t.Fatalf("会話を、求められない: %d %s", resp.status, resp.body)
	}
	var out struct {
		ConversationID *string `json:"conversationId"`
	}
	if err := json.Unmarshal([]byte(resp.body), &out); err != nil {
		e.t.Fatalf("応答を、読めない: %v: %s", err, resp.body)
	}
	if out.ConversationID == nil {
		return ""
	}
	return *out.ConversationID
}

// history は、履歴を求める。before が空でなければ、起点として添える。
func (e *env) history(actor, conversationID, before string) (msgs []message, hasMore bool) {
	e.t.Helper()
	target := "/api/conversations/" + conversationID + "/messages"
	if before != "" {
		target += "?before=" + url.QueryEscape(before)
	}
	resp := e.do("GET", target, actor, "")
	if resp.status != http.StatusOK {
		e.t.Fatalf("履歴を、取得できない: %d %s", resp.status, resp.body)
	}
	var out struct {
		Messages []message `json:"messages"`
		HasMore  bool      `json:"hasMore"`
	}
	if err := json.Unmarshal([]byte(resp.body), &out); err != nil {
		e.t.Fatalf("応答を、読めない: %v: %s", err, resp.body)
	}
	return out.Messages, out.HasMore
}

// stream は、配信の接続を開く。接続が成り立った時点で、サーバーは、宛先として登録している。
func (e *env) stream(actor string) *websocket.Conn {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, e.srv.URL+"/api/stream?user="+url.QueryEscape(actor), nil)
	if err != nil {
		e.t.Fatalf("配信の接続を、開けない: %v", err)
	}
	e.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// receive は、配信の接続から、メッセージを、1件読む。
func receive(t *testing.T, conn *websocket.Conn) message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("配信を、受け取れない: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("テキストでない: %v", typ)
	}
	var msg message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("配信を、読めない: %v: %s", err, data)
	}
	return msg
}

// wantError は、拒否と失敗の応答が、状態コードと、符号だけであることを確かめる(CMN-02)。
func wantError(t *testing.T, resp response, status int, code string) {
	t.Helper()
	if want := `{"error":"` + code + `"}`; resp.status != status || resp.body != want {
		t.Errorf("応答が違う: got %d %s, want %d %s", resp.status, resp.body, status, want)
	}
}

// wantPositions は、メッセージの順序が、from から、1ずつ増えていることを確かめる。
func wantPositions(t *testing.T, msgs []message, from, count int) {
	t.Helper()
	if len(msgs) != count {
		t.Fatalf("メッセージの数が違う: got %d, want %d", len(msgs), count)
	}
	for i, msg := range msgs {
		if want := int64(from + i); msg.Position != want {
			t.Fatalf("%d 番目の順序が違う: got %d, want %d", i, msg.Position, want)
		}
	}
}
