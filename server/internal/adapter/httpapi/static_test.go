package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// 端末の配布物を渡す。ディレクトリの一覧は、返さない。
func TestStaticFiles(t *testing.T) {
	f := newFixture(t)

	rec := f.do(request("GET", "/", ""))
	if rec.Code != http.StatusOK || rec.Body.String() != indexContent {
		t.Errorf("/ を、取得できない: %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("/ の Content-Type が違う: %q", got)
	}

	rec = f.do(request("GET", "/assets/app.js", ""))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("ファイルを、取得できない: %d %q", rec.Code, rec.Body.String())
	}

	// index.html のないディレクトリは、ないものとして扱う。
	for _, target := range []string{"/assets/", "/assets", "/missing", "/missing/"} {
		rec := f.do(request("GET", target, ""))
		if rec.Code == http.StatusMovedPermanently {
			rec = f.do(request("GET", rec.Header().Get("Location"), ""))
		}
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s の状態コードが違う: %d", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "app.js") {
			t.Errorf("%s が、ディレクトリの一覧を返した: %s", target, rec.Body.String())
		}
	}

	// 配布物の置き場所の外は、取得できない。
	rec = f.do(request("GET", "/../fakes_test.go", ""))
	if rec.Code == http.StatusOK {
		t.Errorf("置き場所の外を、取得できた")
	}

	if f.portCalls() != 0 {
		t.Errorf("口を呼んだ: %d回", f.portCalls())
	}
}
