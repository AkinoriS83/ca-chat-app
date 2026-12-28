package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// テストで使う値。
const (
	testHost     = "localhost:8080"
	testAllowed  = "localhost"
	convID       = "11111111-1111-4111-8111-111111111111"
	sendID       = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	indexContent = "<!doctype html><title>index</title>"
)

var errInjected = errors.New("注入した失敗")

// fakeFindConversation は、入力ポートの口の、偽の実装。渡された入力を覚える。
type fakeFindConversation struct {
	calls int
	in    inport.FindConversationInput
	out   inport.FindConversationOutput
	err   error
}

func (f *fakeFindConversation) Execute(_ context.Context, in inport.FindConversationInput) (inport.FindConversationOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeSendMessage struct {
	calls int
	in    inport.SendMessageInput
	out   inport.MessageOutput
	err   error
}

func (f *fakeSendMessage) Execute(_ context.Context, in inport.SendMessageInput) (inport.MessageOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeReadHistory struct {
	calls int
	in    inport.ReadHistoryInput
	out   inport.ReadHistoryOutput
	err   error
}

func (f *fakeReadHistory) Execute(_ context.Context, in inport.ReadHistoryInput) (inport.ReadHistoryOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeApplyRegistration struct {
	calls int
	in    inport.ApplyRegistrationInput
	err   error
}

func (f *fakeApplyRegistration) Execute(_ context.Context, in inport.ApplyRegistrationInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeCompleteRegistration struct {
	calls int
	in    inport.CompleteRegistrationInput
	err   error
}

func (f *fakeCompleteRegistration) Execute(_ context.Context, in inport.CompleteRegistrationInput) error {
	f.calls++
	f.in = in
	return f.err
}

// fakeSubscribe は、配信を受け始める口の、偽の実装。渡された口を、sinks に流し、登録の解除を、unsubscribed に流す。
type fakeSubscribe struct {
	err          error
	sinks        chan inport.DeliverySink
	unsubscribed chan string

	mu    sync.Mutex
	calls int
	in    inport.SubscribeInput
}

func (f *fakeSubscribe) Execute(_ context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (func(), error) {
	f.mu.Lock()
	f.calls++
	f.in = in
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	f.sinks <- sink
	return func() { f.unsubscribed <- in.Actor }, nil
}

func (f *fakeSubscribe) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeSubscribe) lastInput() inport.SubscribeInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.in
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

// fixture は、偽の口をつないだ、ハンドラー。
type fixture struct {
	handler   *Handler
	apply     *fakeApplyRegistration
	complete  *fakeCompleteRegistration
	find      *fakeFindConversation
	send      *fakeSendMessage
	history   *fakeReadHistory
	subscribe *fakeSubscribe
	log       *syncBuffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	static := t.TempDir()
	writeFile(t, filepath.Join(static, "index.html"), indexContent)
	writeFile(t, filepath.Join(static, "assets", "app.js"), "console.log(1)")
	f := &fixture{
		apply:    &fakeApplyRegistration{},
		complete: &fakeCompleteRegistration{},
		find:     &fakeFindConversation{},
		send:     &fakeSendMessage{},
		history:  &fakeReadHistory{},
		subscribe: &fakeSubscribe{
			sinks:        make(chan inport.DeliverySink, 16),
			unsubscribed: make(chan string, 16),
		},
		log: &syncBuffer{},
	}
	f.handler = New(Config{
		ApplyRegistration:    f.apply,
		CompleteRegistration: f.complete,
		FindConversation:     f.find,
		SendMessage:          f.send,
		ReadHistory:          f.history,
		Subscribe:            f.subscribe,
		StaticDir:            static,
		AllowedHost:          testAllowed,
		Log:                  f.log,
	})
	t.Cleanup(f.handler.Close)
	return f
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// portCalls は、口が呼ばれた回数の合計を返す。
func (f *fixture) portCalls() int {
	return f.apply.calls + f.complete.calls + f.find.calls + f.send.calls + f.history.calls + f.subscribe.callCount()
}

// request は、要求を作る。宛てた名前は、受け付ける名前である。
func request(method, target, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, reader)
	r.Host = testHost
	return r
}

// as は、名乗りを添える。
func as(r *http.Request, actor string) *http.Request {
	r.Header.Set(actorHeader, actor)
	return r
}

// do は、要求を、ハンドラーに渡して、応答を返す。
func (f *fixture) do(r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, r)
	return rec
}

// wantJSON は、状態コードと、本体の全体を確かめる。
func wantJSON(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("状態コードが違う: got %d, want %d(本体 %s)", rec.Code, status, rec.Body.String())
	}
	if got := rec.Body.String(); got != body {
		t.Errorf("本体が違う:\n got  %s\n want %s", got, body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type が違う: %q", got)
	}
}

// wantError は、拒否と失敗の応答が、状態コードと、符号だけであることを確かめる(CMN-02)。
func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantJSON(t, rec, status, `{"error":"`+code+`"}`)
}

func ptr(s string) *string { return &s }

// wantPtr は、指定がないこと(nil)と、値を、見分けて確かめる。
func wantPtr(t *testing.T, name string, got, want *string) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil:
		t.Errorf("%s の、指定の有無が違う: got %v, want %v", name, got != nil, want != nil)
	case *got != *want:
		t.Errorf("%s が違う: got %q, want %q", name, *got, *want)
	}
}

// waitFor は、ch から、値を受け取る。時間のうちに届かなければ、失敗する。
func waitFor[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("%sが、起きない", what)
		panic("unreachable")
	}
}
