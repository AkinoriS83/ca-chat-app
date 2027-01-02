package httpapi

import (
	"net/http"
	"testing"
)

// apiRequests は、/api/ の要求の、それぞれ。状態を変えない要求と、配信の接続を含む。
func apiRequests() map[string]func() *http.Request {
	return map[string]func() *http.Request{
		"登録の申し込み":       func() *http.Request { return request("POST", "/api/registrations", `{}`) },
		"登録の完了":         func() *http.Request { return request("POST", "/api/users", `{}`) },
		"ログイン":          func() *http.Request { return request("POST", "/api/session", `{}`) },
		"ログアウト":         func() *http.Request { return as(request("DELETE", "/api/session", ""), "alice") },
		"ログイン状態を確かめる":   func() *http.Request { return as(request("GET", "/api/session", ""), "alice") },
		"再設定の申し込み":      func() *http.Request { return request("POST", "/api/secret-resets", `{}`) },
		"再設定の完了":        func() *http.Request { return request("POST", "/api/secret-resets/completion", `{}`) },
		"秘密の変更":         func() *http.Request { return as(request("PUT", "/api/secret", `{}`), "alice") },
		"プロフィールの編集":     func() *http.Request { return as(request("PATCH", "/api/profile", `{}`), "alice") },
		"連絡先の変更の申し込み":   func() *http.Request { return as(request("POST", "/api/contact-changes", `{}`), "alice") },
		"連絡先の確認の完了":     func() *http.Request { return as(request("POST", "/api/contact-changes/completion", `{}`), "alice") },
		"会話を求める":        func() *http.Request { return as(request("GET", "/api/conversations?partner=bob", ""), "alice") },
		"送信":            func() *http.Request { return as(request("POST", "/api/messages", `{"body":"a"}`), "alice") },
		"履歴":            func() *http.Request { return as(request("GET", "/api/conversations/"+convID+"/messages", ""), "alice") },
		"ブロック":          func() *http.Request { return as(request("POST", "/api/blocks", `{}`), "alice") },
		"ブロックの解除":       func() *http.Request { return as(request("DELETE", "/api/blocks?partnerId=x", ""), "alice") },
		"ブロックしている相手の一覧": func() *http.Request { return as(request("GET", "/api/blocks", ""), "alice") },
		"配信の接続":         func() *http.Request { return as(request("GET", "/api/stream", ""), "alice") },
		"定めていない経路":      func() *http.Request { return request("GET", "/api/unknown", "") },
	}
}

// CMN-03: 要求が宛てた名前が、受け付ける名前でない要求を、拒否する。端末の配布物にも、当てる。
func TestRejectsOtherHost(t *testing.T) {
	requests := apiRequests()
	requests["配布物"] = func() *http.Request { return request("GET", "/", "") }
	for _, host := range []string{
		"evil.example", "evil.example:8080", "localhost.evil.example:8080", "127.0.0.1:8080", "[::1]:8080",
		"localhost.:8080", "xlocalhost", "",
	} {
		for name, newRequest := range requests {
			t.Run(host+" "+name, func(t *testing.T) {
				f := newFixture(t)
				r := newRequest()
				r.Host = host
				wantError(t, f.do(r), http.StatusForbidden, "forbidden")
				if f.portCalls() != 0 {
					t.Errorf("口を呼んだ: %d回", f.portCalls())
				}
			})
		}
	}
}

// CMN-03: 受け付ける名前は、ポートを除いて、大文字と小文字を区別せずに比べる。
func TestAcceptsAllowedHost(t *testing.T) {
	for _, host := range []string{"localhost:8080", "localhost", "LOCALHOST:8080", "localhost:80", "Localhost:12345"} {
		f := newFixture(t)
		r := request("GET", "/", "")
		r.Host = host
		if rec := f.do(r); rec.Code != http.StatusOK || rec.Body.String() != indexContent {
			t.Errorf("%s: 配布物を、取得できない: %d", host, rec.Code)
		}
		r = as(request("GET", "/api/conversations?partner=bob", ""), "alice")
		r.Host = host
		if rec := f.do(r); rec.Code != http.StatusOK || f.find.calls != 1 {
			t.Errorf("%s: 要求が、通らない: %d", host, rec.Code)
		}
	}
}

// IPv6 のアドレスを、受け付ける名前にした場合は、括弧と、ポートを除いて比べる。
func TestHostName(t *testing.T) {
	for host, want := range map[string]string{
		"localhost:8080": "localhost", "localhost": "localhost", "[::1]:8080": "::1", "[::1]": "::1", "": "",
	} {
		if got := hostName(host); got != want {
			t.Errorf("hostName(%q) = %q, want %q", host, got, want)
		}
	}
}

// CMN-03: 送信元の情報(Sec-Fetch-Site、Origin)が、別の出所を示す要求を、要求の方式に依らずに、拒否する。
func TestRejectsCrossOrigin(t *testing.T) {
	headers := []struct{ name, site, origin string }{
		{name: "Sec-Fetch-Site が cross-site", site: "cross-site"},
		{name: "Sec-Fetch-Site が same-site", site: "same-site"},
		{name: "Sec-Fetch-Site が、知らない値", site: "unknown"},
		{name: "Sec-Fetch-Site が cross-site で、Origin が一致する", site: "cross-site", origin: "http://localhost:8080"},
		{name: "Origin の名前が違う", origin: "http://evil.example:8080"},
		{name: "Origin のポートが違う", origin: "http://localhost:3000"},
		{name: "Origin に、ポートがない", origin: "http://localhost"},
		{name: "Origin が null", origin: "null"},
		{name: "Origin が、読めない", origin: "http://[::1"},
	}
	for _, h := range headers {
		for name, newRequest := range apiRequests() {
			t.Run(h.name+" "+name, func(t *testing.T) {
				f := newFixture(t)
				r := newRequest()
				if h.site != "" {
					r.Header.Set("Sec-Fetch-Site", h.site)
				}
				if h.origin != "" {
					r.Header.Set("Origin", h.origin)
				}
				wantError(t, f.do(r), http.StatusForbidden, "forbidden")
				if f.portCalls() != 0 {
					t.Errorf("口を呼んだ: %d回", f.portCalls())
				}
			})
		}
	}

	// 長さが 0 の Sec-Fetch-Site も、あるものとして扱い、拒否する。
	f := newFixture(t)
	r := as(request("GET", "/api/conversations?partner=bob", ""), "alice")
	r.Header["Sec-Fetch-Site"] = []string{""}
	wantError(t, f.do(r), http.StatusForbidden, "forbidden")
	// 複数ある場合は、どれか1つでも、別の出所を示せば、拒否する。
	r = as(request("GET", "/api/conversations?partner=bob", ""), "alice")
	r.Header["Sec-Fetch-Site"] = []string{"same-origin", "cross-site"}
	wantError(t, f.do(r), http.StatusForbidden, "forbidden")
	r = as(request("GET", "/api/conversations?partner=bob", ""), "alice")
	r.Header["Origin"] = []string{"http://localhost:8080", "http://evil.example"}
	wantError(t, f.do(r), http.StatusForbidden, "forbidden")
	if f.portCalls() != 0 {
		t.Errorf("口を呼んだ: %d回", f.portCalls())
	}
}

// CMN-03: 固定のヘッダーがない要求を、どの経路でも、同じ応答で拒否する。読み取りより先に判定する。値は、見ない。
// 配信の接続だけは、ヘッダーを要さない。
func TestRequiresClientHeader(t *testing.T) {
	requests := apiRequests()
	requests["読み取れない送信"] = func() *http.Request { return request("POST", "/api/messages", `{`) }
	requests["読み取れない問い合わせ"] = func() *http.Request { return request("GET", "/api/conversations?partner=%zz", "") }
	for name, newRequest := range requests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			r := newRequest()
			r.Header.Del("X-Chat-Client")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			rec := f.do(r)
			if name == "配信の接続" {
				if f.subscribe.callCount() != 1 {
					t.Errorf("配信の接続が、ヘッダーなしで、通らない: %d", rec.Code)
				}
				return
			}
			wantError(t, rec, http.StatusForbidden, "forbidden")
			if f.portCalls() != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}
	f := newFixture(t)
	r := as(request("GET", "/api/session", ""), "alice")
	r.Header["X-Chat-Client"] = []string{""}
	if rec := f.do(r); rec.Code != http.StatusOK {
		t.Errorf("値が空のヘッダーの要求が、通らない: %d", rec.Code)
	}
}

// CMN-03: 同じ出所を示す要求と、送信元の情報がない要求は、固定のヘッダーがあれば、通る。
func TestAcceptsSameOrigin(t *testing.T) {
	headers := []struct{ name, site, origin string }{
		{name: "送信元の情報がない"},
		{name: "Sec-Fetch-Site が same-origin", site: "same-origin"},
		{name: "Sec-Fetch-Site が none", site: "none"},
		{name: "Sec-Fetch-Site が same-origin で、Origin が一致する", site: "same-origin", origin: "http://localhost:8080"},
		{name: "Origin が一致する", origin: "http://localhost:8080"},
		{name: "Origin の、大文字と小文字が違う", origin: "http://LOCALHOST:8080"},
	}
	for _, h := range headers {
		t.Run(h.name, func(t *testing.T) {
			f := newFixture(t)
			for _, r := range []*http.Request{
				as(request("GET", "/api/conversations?partner=bob", ""), "alice"),
				as(request("POST", "/api/messages", `{"body":"a"}`), "alice"),
				as(request("GET", "/api/conversations/"+convID+"/messages", ""), "alice"),
			} {
				if h.site != "" {
					r.Header.Set("Sec-Fetch-Site", h.site)
				}
				if h.origin != "" {
					r.Header.Set("Origin", h.origin)
				}
				if rec := f.do(r); rec.Code != http.StatusOK {
					t.Errorf("%s %s が、通らない: %d", r.Method, r.URL.Path, rec.Code)
				}
			}
			if f.portCalls() != 3 {
				t.Errorf("口を呼んだ回数が違う: %d", f.portCalls())
			}
		})
	}
}

// CMN-03: 端末の配布物の取得には、受け付ける名前の確認だけを当てる。ほかのサイトのリンクから、アプリを開けるようにするためである。
func TestStaticIgnoresOriginHeaders(t *testing.T) {
	f := newFixture(t)
	r := request("GET", "/", "")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Origin", "http://evil.example")
	if rec := f.do(r); rec.Code != http.StatusOK || rec.Body.String() != indexContent {
		t.Errorf("配布物を、取得できない: %d", rec.Code)
	}
}
