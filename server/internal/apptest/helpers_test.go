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
// 利用者は、テストごとに、要求で登録し、ログインする。連絡先と、識別名は、実行ごとに異なる値とし、ほかのテストが書いた
// 保管データに、依らない。案内を送る出力ポート Notifier だけを、偽の実装に替え、行き先を、そこから読む。
// 頻度の上限と、連続した失敗の計数は、サーバーごと(テストごと)に、分かれる。

// fakeNotifier は、出力ポート Notifier の、偽の実装。送られた案内を、連絡先ごとに覚える。
type fakeNotifier struct {
	mu   sync.Mutex
	sent map[string][]notice
	err  error
}

var _ outport.Notifier = (*fakeNotifier)(nil)

func (f *fakeNotifier) SendReset(_ context.Context, _ time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return f.add(to, notice{lang: lang, link: link, expiresAt: expiresAt})
}

func (f *fakeNotifier) SendResetCompleted(_ context.Context, _ time.Time, to domain.Contact, lang domain.Language) error {
	return f.add(to, notice{lang: lang})
}

func (f *fakeNotifier) SendContactChange(_ context.Context, _ time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return f.add(to, notice{lang: lang, link: link, expiresAt: expiresAt})
}

// notice は、送られた案内。登録済みの案内と、再設定の完了の案内では、行き先が、空である。
type notice struct {
	lang      domain.Language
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

func (f *fakeNotifier) SendConfirmation(_ context.Context, _ time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return f.add(to, notice{lang: lang, link: link, expiresAt: expiresAt})
}

func (f *fakeNotifier) SendAlreadyRegistered(_ context.Context, _ time.Time, to domain.Contact, lang domain.Language) error {
	return f.add(to, notice{lang: lang})
}

// count は、連絡先に送られた、案内の数を返す。
func (f *fakeNotifier) count(contact string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent[contact])
}

// fail は、以後の案内を、err で失敗させる。
func (f *fakeNotifier) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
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

func (s *syncBuffer) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf.Reset()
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
	// waitDetached は、切り離した処理(再設定の案内の送信)の終わりを待つ。
	waitDetached func()

	// alice、bob、carol は、登録し、ログインしている利用者(newChatEnv)。
	alice, bob, carol user
}

// user は、登録した利用者と、その端末が持つ資格。ゼロ値は、ログイン状態を伴わない要求を表す。
type user struct {
	id, handle, name, contact string
	// token は、ログイン状態を示す資格。
	token string
}

// nobody は、ログイン状態を伴わない。
var nobody user

// with は、同じ利用者の、別の資格を持つ端末を返す。
func (u user) with(token string) user {
	u.token = token
	return u
}

// newChatEnv は、alice、bob、carol が、登録し、ログインしているサーバーを用意する。
func newChatEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.alice, e.bob, e.carol = e.join("alice"), e.join("bob"), e.join("carol")
	return e
}

// newEnv は、利用者の居ないサーバーを用意する。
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

	e := &env{
		t: t, store: store, notifier: &fakeNotifier{sent: map[string][]notice{}}, log: &syncBuffer{},
	}
	// 時間で消す部品は、動かさない。
	handler, closeStreams, _, waitDetached := app.New(app.Config{
		Accounts:    store,
		Sessions:    store,
		Messages:    store,
		Blocks:      store,
		Notifier:    e.notifier,
		AppURL:      "http://localhost:8080/",
		StaticDir:   t.TempDir(),
		AllowedHost: "127.0.0.1",
		Log:         e.log,
	})
	e.waitDetached = waitDetached
	// 切り離した処理は、サーバーを閉じた後、保管先を閉じる前に、終わりを待つ。
	t.Cleanup(waitDetached)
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

// delivery は、配信で届く内容。メッセージか、プレゼンスの変化の、どちらか一方である。
type delivery struct {
	ParticipantIDs []string  `json:"participantIds"`
	Message        message   `json:"message"`
	Presence       *presence `json:"presence"`
}

// presence は、配信で届く、プレゼンスの変化。
type presence struct {
	UserID   string `json:"userId"`
	Online   bool   `json:"online"`
	Revision uint64 `json:"revision"`
}

// message は、端末へ渡されるメッセージ。送信の完了、履歴、配信で、同じ形である。
type message struct {
	ConversationID string `json:"conversationId"`
	Position       int64  `json:"position"`
	SenderID       string `json:"senderId"`
	SentAt         string `json:"sentAt"`
	Body           string `json:"body"`
}

// do は、要求を送る。端末と同じく、固定のヘッダーと、資格(あれば)を添える。
func (e *env) do(method, target string, actor user, body string) response {
	e.t.Helper()
	resp, _ := e.send(method, target, actor, body, http.Header{"X-Chat-Client": {"1"}})
	return resp
}

// send は、header を添えて、要求を送り、応答と、そのヘッダーを返す。
//
// 資格は、Cookie のヘッダーとして、直接添える。1つのテストで、複数の端末の資格と、無効になった資格を、使い分けるためである。
func (e *env) send(method, target string, actor user, body string, header http.Header) (response, http.Header) {
	e.t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.srv.URL+target, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header = header.Clone()
	if actor.token != "" {
		req.Header.Set("Cookie", sessionCookie+"="+actor.token)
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
	return response{status: resp.StatusCode, body: string(data)}, resp.Header
}

// sendBody は、送信の本体を作る。値が空の項目は、含めない。
func sendBody(t *testing.T, conversationID string, partner user, sendID, body string) string {
	t.Helper()
	fields := map[string]string{}
	for name, value := range map[string]string{"conversationId": conversationID, "partner": partner.handle, "partnerId": partner.id, "sendId": sendID} {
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

// sendTo は、相手を、識別名と、識別する値で指定する形で、送信する。
func (e *env) sendTo(actor, partner user, sendID, body string) response {
	e.t.Helper()
	return e.do("POST", "/api/messages", actor, sendBody(e.t, "", partner, sendID, body))
}

// sendIn は、会話を指定する形で、送信する。
func (e *env) sendIn(actor user, conversationID, sendID, body string) response {
	e.t.Helper()
	return e.do("POST", "/api/messages", actor, sendBody(e.t, conversationID, nobody, sendID, body))
}

// mustSendTo は、相手を指定する形の送信が、完了することを確かめて、メッセージを返す。
func (e *env) mustSendTo(actor, partner user, body string) message {
	e.t.Helper()
	return mustMessage(e.t, e.sendTo(actor, partner, newUUID(e.t), body))
}

// mustSendIn は、会話を指定する形の送信が、完了することを確かめて、メッセージを返す。
func (e *env) mustSendIn(actor user, conversationID, body string) message {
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

// findConversation は、識別名で指定した相手との会話を求めて、会話の識別子を返す。成立していない場合は、空である。
func (e *env) findConversation(actor user, partner string) string {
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
func (e *env) history(actor user, conversationID, before string) (msgs []message, hasMore bool) {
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
// ブラウザと同じく、固定のヘッダーを添えない。
func (e *env) stream(actor user) *websocket.Conn {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, e.srv.URL+"/api/stream", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": {sessionCookie + "=" + actor.token}},
	})
	if err != nil {
		e.t.Fatalf("配信の接続を、開けない: %v", err)
	}
	e.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

// receive は、配信の接続から、1件読んで、メッセージを返す。
func receive(t *testing.T, conn *websocket.Conn) message {
	t.Helper()
	return receiveDelivery(t, conn).Message
}

// readStream は、配信の接続から、合図(ADR-0018)のほかの内容を、1件読む。合図は、読み飛ばす。
func readStream(conn *websocket.Conn) (websocket.MessageType, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil || string(data) != "{}" {
			return typ, data, err
		}
	}
}

// receiveDelivery は、配信の接続から、届いたメッセージの配信を、1件読む。プレゼンスの変化は、合図と同じく、読み飛ばす。
// 相手が、接続を開いた時の変化が、メッセージより先に届くためである。
func receiveDelivery(t *testing.T, conn *websocket.Conn) delivery {
	t.Helper()
	out, _ := receiveWithPresences(t, conn)
	return out
}

// receiveWithPresences は、配信の接続から、メッセージの配信を、1件読み、それより前に届いた、プレゼンスの変化とともに返す。
func receiveWithPresences(t *testing.T, conn *websocket.Conn) (out delivery, before []presence) {
	t.Helper()
	for {
		out = receiveAny(t, conn)
		if out.Presence == nil {
			return out, before
		}
		before = append(before, *out.Presence)
	}
}

// receivePresence は、配信の接続から、プレゼンスの変化を、1件読む。
func receivePresence(t *testing.T, conn *websocket.Conn) presence {
	t.Helper()
	out := receiveAny(t, conn)
	if out.Presence == nil {
		t.Fatalf("プレゼンスの変化ではなく、メッセージが届いた: %+v", out.Message)
	}
	return *out.Presence
}

// receiveAny は、配信の接続から、届いた内容を、1件読む。
func receiveAny(t *testing.T, conn *websocket.Conn) delivery {
	t.Helper()
	typ, data, err := readStream(conn)
	if err != nil {
		t.Fatalf("配信を、受け取れない: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("テキストでない: %v", typ)
	}
	var out delivery
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("配信を、読めない: %v: %s", err, data)
	}
	return out
}

// wantSessionEnded は、合図のほかに、何も届かずに、ログイン状態の終わりの符号(4001)で、配信の接続が閉じることを確かめる(AUTH-26)。
func wantSessionEnded(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if _, data, err := readStream(conn); err == nil || websocket.CloseStatus(err) != 4001 {
		t.Errorf("符号 4001 で、閉じていない: %v %s", err, data)
	}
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
