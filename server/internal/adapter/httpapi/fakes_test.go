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

type fakeListConversations struct {
	calls int
	in    inport.ListConversationsInput
	out   inport.ListConversationsOutput
	err   error
}

func (f *fakeListConversations) Execute(_ context.Context, in inport.ListConversationsInput) (inport.ListConversationsOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeReadListedConversation struct {
	calls int
	in    inport.ReadListedConversationInput
	out   inport.ListedConversationOutput
	err   error
}

func (f *fakeReadListedConversation) Execute(_ context.Context, in inport.ReadListedConversationInput) (inport.ListedConversationOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeBlockPartner struct {
	calls int
	in    inport.BlockPartnerInput
	err   error
}

func (f *fakeBlockPartner) Execute(_ context.Context, in inport.BlockPartnerInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeUnblockPartner struct {
	calls int
	in    inport.UnblockPartnerInput
	err   error
}

func (f *fakeUnblockPartner) Execute(_ context.Context, in inport.UnblockPartnerInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeListBlockedPartners struct {
	calls int
	in    inport.ListBlockedPartnersInput
	out   inport.ListBlockedPartnersOutput
	err   error
}

func (f *fakeListBlockedPartners) Execute(_ context.Context, in inport.ListBlockedPartnersInput) (inport.ListBlockedPartnersOutput, error) {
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

type fakeLogin struct {
	calls int
	in    inport.LoginInput
	out   inport.LoginOutput
	err   error
}

func (f *fakeLogin) Execute(_ context.Context, in inport.LoginInput) (inport.LoginOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeLogout struct {
	calls int
	in    inport.LogoutInput
	err   error
}

func (f *fakeLogout) Execute(_ context.Context, in inport.LogoutInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeApplyReset struct {
	calls int
	in    inport.ApplyResetInput
	err   error
}

func (f *fakeApplyReset) Execute(_ context.Context, in inport.ApplyResetInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeCompleteReset struct {
	calls int
	in    inport.CompleteResetInput
	err   error
}

func (f *fakeCompleteReset) Execute(_ context.Context, in inport.CompleteResetInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeChangeSecret struct {
	calls int
	in    inport.ChangeSecretInput
	err   error
}

func (f *fakeChangeSecret) Execute(_ context.Context, in inport.ChangeSecretInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeEditProfile struct {
	calls int
	in    inport.EditProfileInput
	out   inport.ProfileOutput
	err   error
}

func (f *fakeEditProfile) Execute(_ context.Context, in inport.EditProfileInput) (inport.ProfileOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

type fakeApplyContactChange struct {
	calls int
	in    inport.ApplyContactChangeInput
	err   error
}

func (f *fakeApplyContactChange) Execute(_ context.Context, in inport.ApplyContactChangeInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeConfirmContactChange struct {
	calls int
	in    inport.ConfirmContactChangeInput
	err   error
}

func (f *fakeConfirmContactChange) Execute(_ context.Context, in inport.ConfirmContactChangeInput) error {
	f.calls++
	f.in = in
	return f.err
}

type fakeCurrentUser struct {
	calls int
	in    inport.CurrentUserInput
	out   inport.ProfileOutput
	err   error
}

func (f *fakeCurrentUser) Execute(_ context.Context, in inport.CurrentUserInput) (inport.ProfileOutput, error) {
	f.calls++
	f.in = in
	return f.out, f.err
}

// fakeSubscribe は、配信を受け始める口の、偽の実装。渡された口を、sinks に流し、接続についての知らせを、伴う資格とともに、
// 種類ごとのチャネルに流す。
type fakeSubscribe struct {
	err error
	// expiresAt は、結果の期限。ゼロ値の場合は、1時間の後である。
	expiresAt time.Time
	// releaseAfter は、切れたことの知らせに返す時点までの時間。ゼロ値の場合は、待たせない。
	releaseAfter time.Duration
	sinks        chan inport.DeliverySink
	established  chan notification
	disconnected chan notification
	released     chan notification

	mu    sync.Mutex
	calls int
	in    inport.SubscribeInput
}

// notification は、接続についての知らせ。
type notification struct {
	// token は、配信の接続を求めた要求が、伴った資格。
	token string
	at    time.Time
	// releaseAt は、切れたことの知らせに、返した時点。
	releaseAt time.Time
	ctx       context.Context
}

func (f *fakeSubscribe) Execute(_ context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (inport.SubscribeOutput, inport.Subscription, error) {
	f.mu.Lock()
	f.calls++
	f.in = in
	f.mu.Unlock()
	if f.err != nil {
		return inport.SubscribeOutput{}, inport.Subscription{}, f.err
	}
	f.sinks <- sink
	expiresAt := f.expiresAt
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(time.Hour)
	}
	return inport.SubscribeOutput{ExpiresAt: expiresAt}, inport.Subscription{
		Established: func(ctx context.Context) {
			f.established <- notification{token: in.Token, at: time.Now(), ctx: ctx}
		},
		Disconnected: func(ctx context.Context) time.Time {
			now := time.Now()
			releaseAt := now.Add(f.releaseAfter)
			f.disconnected <- notification{token: in.Token, at: now, releaseAt: releaseAt, ctx: ctx}
			return releaseAt
		},
		Released: func(ctx context.Context) {
			f.released <- notification{token: in.Token, at: time.Now(), ctx: ctx}
		},
	}, nil
}

// waitReleased は、切れたことと、待ち終えたことが、この順に知らされるのを待ち、その接続の資格を返す。
func (f *fakeSubscribe) waitReleased(t *testing.T) string {
	t.Helper()
	disconnected := waitFor(t, f.disconnected, "切れたことの知らせ")
	released := waitFor(t, f.released, "待ち終えたことの知らせ")
	if released.token != disconnected.token || released.at.Before(disconnected.at) {
		t.Errorf("知らせの順が違う: %+v %+v", disconnected, released)
	}
	return released.token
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
	handler *Handler
	// static は、配布物の置き場所。
	static    string
	apply     *fakeApplyRegistration
	complete  *fakeCompleteRegistration
	login     *fakeLogin
	logout    *fakeLogout
	reset     *fakeApplyReset
	finish    *fakeCompleteReset
	change    *fakeChangeSecret
	current   *fakeCurrentUser
	edit      *fakeEditProfile
	contact   *fakeApplyContactChange
	confirm   *fakeConfirmContactChange
	find      *fakeFindConversation
	send      *fakeSendMessage
	history   *fakeReadHistory
	list      *fakeListConversations
	listed    *fakeReadListedConversation
	block     *fakeBlockPartner
	unblock   *fakeUnblockPartner
	blocked   *fakeListBlockedPartners
	subscribe *fakeSubscribe
	log       *syncBuffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	static := t.TempDir()
	writeFile(t, filepath.Join(static, "index.html"), indexContent)
	writeFile(t, filepath.Join(static, "assets", "app.js"), "console.log(1)")
	f := &fixture{
		static:   static,
		apply:    &fakeApplyRegistration{},
		complete: &fakeCompleteRegistration{},
		login:    &fakeLogin{},
		logout:   &fakeLogout{},
		reset:    &fakeApplyReset{},
		finish:   &fakeCompleteReset{},
		change:   &fakeChangeSecret{},
		current:  &fakeCurrentUser{},
		edit:     &fakeEditProfile{},
		contact:  &fakeApplyContactChange{},
		confirm:  &fakeConfirmContactChange{},
		find:     &fakeFindConversation{},
		send:     &fakeSendMessage{},
		history:  &fakeReadHistory{},
		list:     &fakeListConversations{},
		listed:   &fakeReadListedConversation{},
		block:    &fakeBlockPartner{},
		unblock:  &fakeUnblockPartner{},
		blocked:  &fakeListBlockedPartners{},
		subscribe: &fakeSubscribe{
			sinks:        make(chan inport.DeliverySink, 16),
			established:  make(chan notification, 16),
			disconnected: make(chan notification, 16),
			released:     make(chan notification, 16),
		},
		log: &syncBuffer{},
	}
	f.handler = New(Config{
		ApplyRegistration:      f.apply,
		CompleteRegistration:   f.complete,
		Login:                  f.login,
		Logout:                 f.logout,
		ApplyReset:             f.reset,
		CompleteReset:          f.finish,
		ChangeSecret:           f.change,
		CurrentUser:            f.current,
		EditProfile:            f.edit,
		ApplyContactChange:     f.contact,
		ConfirmContactChange:   f.confirm,
		FindConversation:       f.find,
		SendMessage:            f.send,
		ReadHistory:            f.history,
		ListConversations:      f.list,
		ReadListedConversation: f.listed,
		BlockPartner:           f.block,
		UnblockPartner:         f.unblock,
		ListBlockedPartners:    f.blocked,
		Subscribe:              f.subscribe,
		StaticDir:              static,
		AllowedHost:            testAllowed,
		Log:                    f.log,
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
	return f.apply.calls + f.complete.calls + f.login.calls + f.logout.calls + f.reset.calls + f.finish.calls + f.change.calls +
		f.current.calls + f.edit.calls + f.contact.calls + f.confirm.calls + f.find.calls + f.send.calls + f.history.calls +
		f.list.calls + f.listed.calls + f.block.calls + f.unblock.calls + f.blocked.calls + f.subscribe.callCount()
}

// request は、要求を作る。宛てた名前は、受け付ける名前であり、固定のヘッダーを添える。
func request(method, target, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, reader)
	r.Host = testHost
	r.Header.Set("X-Chat-Client", "1")
	return r
}

// as は、ログイン状態を示す資格を添える。
func as(r *http.Request, token string) *http.Request {
	r.Header.Set("Cookie", "__Host-chat-session="+token)
	return r
}

// callerOf は、as が添えた資格を持つ要求の、要求に伴うものを返す。
func callerOf(token string) inport.Caller { return inport.Caller{Token: token, Source: testSource} }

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
