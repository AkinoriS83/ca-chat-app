package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const fixture = "testdata/server"

// located は、エラーが、モジュールの直下からの位置で始まることを確かめる。
var located = regexp.MustCompile(`^internal/[^:]+\.go:\d+: `)

// 見本のソースコードから、決まった内容を作る。繰り返しても、置き場所を変えても、変わらない。
// 書き出しを意図して変えた場合は、次で作り直し、差分を読んで確かめる。
//
//	go run . testdata/server > testdata/want.md
func TestRenderIsStable(t *testing.T) {
	want, err := os.ReadFile("testdata/want.md")
	if err != nil {
		t.Fatal(err)
	}
	moved := t.TempDir()
	if err := os.CopyFS(moved, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{fixture, fixture, moved} {
		doc, err := extract(root)
		if err != nil {
			t.Fatal(err)
		}
		if got := render(doc); got != string(want) {
			t.Errorf("%s: testdata/want.md と、異なる:\n%s", root, got)
		}
	}
}

// 対応していない書き方では、省かずに、位置を示して、失敗する。
func TestExtractStops(t *testing.T) {
	const api, usecase = "internal/adapter/httpapi/httpapi.go", "internal/usecase/usecase.go"
	tests := map[string]struct{ file, old, new, want string }{
		"HandleFunc による登録": {
			api, `mux.Handle("GET /api/names", h.api(h.search))`, `mux.HandleFunc("GET /api/names", h.search)`, "ServeMux の Handle だけ",
		},
		"New の外での登録": {
			api, "func (h *Handler) unknownPath(", "func other(m *http.ServeMux, h http.Handler) { m.Handle(\"GET /api/x\", h) }\n\nfunc (h *Handler) unknownPath(", "New の中の",
		},
		"確認を通さない経路": {
			api, "h.api(h.search)", "http.HandlerFunc(h.search)", "h.確認(h.ハンドラー)",
		},
		"ヘッダーを読むハンドラー": {
			api, "query := r.URL.Query()", "query := r.URL.Query()\n\t_ = r.Header.Get(\"X-Other\")", "要求の Header",
		},
		"定数でない、問い合わせの引数": {
			api, `query.Get("word")`, `query.Get(operation + r.URL.Path)`, "文字列の定数だけ",
		},
		"操作の名前がない": {
			api, `const operation = "検索"`, `operation := "検索"`, "操作の名前",
		},
		"応答の定めがない理由": {
			api, "\tcase inport.ReasonNameTaken:\n\t\treturn http.StatusConflict, \"name_taken\", true\n", "", "応答の定めがない理由である: ReasonNameTaken",
		},
		"タグのない項目": {
			api, "Count int64     `json:\"count\"`", "Count int64", "名前を指定した項目だけ",
		},
		"対応していない型": {
			api, "Count int64 ", "Count map[string]int64 ", "対応していない型の項目",
		},
		"どの操作からも届かない理由": {
			usecase, "type Search struct{}", "var fallback = inport.ReasonNotFound\n\ntype Search struct{}", "どの操作からも届かない",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, tt.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(data), tt.old) != 1 {
				t.Fatalf("置き換える箇所が、1つでない: %s", tt.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), tt.old, tt.new, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = extract(root)
			if err == nil {
				t.Fatal("失敗しなかった")
			}
			if !strings.Contains(err.Error(), tt.want) || !located.MatchString(err.Error()) {
				t.Errorf("エラー %q に、位置か、%q がない", err, tt.want)
			}
		})
	}
}
