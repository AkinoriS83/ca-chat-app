package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// wantCacheControl は、応答を保たせるかどうかの指定が、want だけであることを確かめる。want が空の場合は、指定がないことを確かめる。
func wantCacheControl(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	got := rec.Result().Header.Values("Cache-Control")
	if want == "" && len(got) == 0 {
		return
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("Cache-Control が違う(状態コード %d): got %q, want %q", rec.Code, got, want)
	}
}

// failAllPorts は、どの口にも、err を返させる。
func (f *fixture) failAllPorts(err error) {
	f.failConversationPorts(err)
	f.apply.err, f.complete.err, f.login.err, f.logout.err, f.reset.err, f.finish.err = err, err, err, err, err, err
	f.change.err, f.current.err, f.edit.err, f.contact.err, f.confirm.err = err, err, err, err, err
	f.failBlockPorts(err)
}

// CMN-16: 要求への応答を、保たせない。どの経路でも、成功、拒否、処理の失敗の、どの応答にも及ぶ。
func TestResponsesAreNotStored(t *testing.T) {
	for name, newRequest := range apiRequests() {
		for _, c := range []struct {
			name   string
			err    error
			status int
		}{
			{name: "成功"},
			{name: "拒否", err: inport.Rejection{Reason: inport.ReasonRateLimited}, status: http.StatusTooManyRequests},
			{name: "処理の失敗", err: fmt.Errorf("包んだ: %w", errInjected), status: http.StatusInternalServerError},
		} {
			t.Run(name+" "+c.name, func(t *testing.T) {
				f := newFixture(t)
				f.failAllPorts(c.err)
				rec := f.do(newRequest())
				wantCacheControl(t, rec, "no-store")
				switch {
				case name == "定めていない経路":
					// 口を、呼ばない。
				case c.err != nil && rec.Code != c.status:
					t.Errorf("状態コードが違う: got %d, want %d", rec.Code, c.status)
				// 配信の接続は、接続を切り替えない要求のため、口を呼んだ後に、拒否になる。
				case c.err == nil && name != "配信の接続" && rec.Code >= http.StatusBadRequest:
					t.Errorf("成功していない: %d", rec.Code)
				}
			})
		}
		t.Run(name+" 受け付ける名前による拒否", func(t *testing.T) {
			r := newRequest()
			r.Host = "evil.example"
			rec := newFixture(t).do(r)
			wantError(t, rec, http.StatusForbidden, "forbidden")
			wantCacheControl(t, rec, "no-store")
		})
		t.Run(name+" 送信元の情報による拒否", func(t *testing.T) {
			r := newRequest()
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			rec := newFixture(t).do(r)
			wantError(t, rec, http.StatusForbidden, "forbidden")
			wantCacheControl(t, rec, "no-store")
		})
	}

	f := newFixture(t)
	// 読み取れない要求。
	rec := f.do(as(request("POST", "/api/messages", `{`), "alice"))
	wantError(t, rec, http.StatusBadRequest, "unreadable")
	wantCacheControl(t, rec, "no-store")
	// 標準ライブラリが、経路の振り分けの中で作る、転送の応答。
	rec = f.do(request("GET", "/api", ""))
	if rec.Code < 300 || rec.Code >= 400 {
		t.Errorf("/api が、転送にならない: %d", rec.Code)
	}
	wantCacheControl(t, rec, "no-store")
}

// CMN-15: 画面の入り口を、保たせない。更新の日時が、より古いファイルに戻した場合も、そのファイルを返す。
func TestEntryIsNotStored(t *testing.T) {
	f := newFixture(t)
	rec := f.do(request("GET", "/", ""))
	if rec.Code != http.StatusOK || rec.Body.String() != indexContent {
		t.Fatalf("/ を、取得できない: %d %q", rec.Code, rec.Body.String())
	}
	wantCacheControl(t, rec, "no-store")

	const older = "<!doctype html><title>older</title>"
	index := filepath.Join(f.static, "index.html")
	writeFile(t, index, older)
	past := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(index, past, past); err != nil {
		t.Fatal(err)
	}
	rec = f.do(request("GET", "/", ""))
	if rec.Code != http.StatusOK || rec.Body.String() != older {
		t.Errorf("戻したファイルを、返さない: %d %q", rec.Code, rec.Body.String())
	}
	wantCacheControl(t, rec, "no-store")
}

// CMN-15: プログラムと見た目は、渡せた場合に限って、確かめずに使ってよい期間を、1年とする。
func TestAssetsAreStored(t *testing.T) {
	const stored = "max-age=31536000"
	f := newFixture(t)
	writeFile(t, filepath.Join(f.static, "assets", "index.html"), indexContent)
	rec := f.do(request("GET", "/assets/app.js", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("ファイルを、取得できない: %d", rec.Code)
	}
	modified := rec.Header().Get("Last-Modified")

	for _, c := range []struct {
		name, method, target, header, value string
		status                              int
		want                                string
	}{
		{name: "全体", method: "GET", target: "/assets/app.js", status: http.StatusOK, want: stored},
		{name: "本体なし", method: "HEAD", target: "/assets/app.js", status: http.StatusOK, want: stored},
		{name: "一部", method: "GET", target: "/assets/app.js", header: "Range", value: "bytes=0-3", status: http.StatusPartialContent, want: stored},
		{name: "変わっていない", method: "GET", target: "/assets/app.js", header: "If-Modified-Since", value: modified, status: http.StatusNotModified, want: stored},
		{name: "範囲の外", method: "GET", target: "/assets/app.js", header: "Range", value: "bytes=1000-", status: http.StatusRequestedRangeNotSatisfiable},
		{name: "見つからない", method: "GET", target: "/assets/missing.js", status: http.StatusNotFound},
		{name: "転送", method: "GET", target: "/assets/index.html", status: http.StatusMovedPermanently, want: "no-store"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := request(c.method, c.target, "")
			if c.header != "" {
				r.Header.Set(c.header, c.value)
			}
			rec := f.do(r)
			if rec.Code != c.status {
				t.Errorf("状態コードが違う: got %d, want %d", rec.Code, c.status)
			}
			wantCacheControl(t, rec, c.want)
		})
	}
}
