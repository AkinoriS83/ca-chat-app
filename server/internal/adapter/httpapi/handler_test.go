package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// このパッケージのテストは、ユースケースを組み立てずに確かめられるものに限る。
// ユースケースを通る振る舞いは、cmd/server のテストで確かめる。

func decodeRequest(body string) (sendID, decoded string, ok bool) {
	r := httptest.NewRequest(http.MethodPost, "/api/direct-conversations/bob/messages", strings.NewReader(body))
	fields, ok := decodeStringFields(httptest.NewRecorder(), r, maxRequestBodyBytes, "sendId", "body")
	return fields["sendId"], fields["body"], ok
}

func TestDecodeStringFields_Valid(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantSendID string
		wantBody   string
	}{
		{"通常の要求", `{"sendId":"abc","body":"hello"}`, "abc", "hello"},
		{"項目の順が逆で、空白がある", " {\n \"body\" : \"hello\" ,\n \"sendId\" : \"abc\" }\n", "abc", "hello"},
		{"未知の項目は、無視する", `{"sendId":"abc","body":"hello","extra":{"a":[1,2]}}`, "abc", "hello"},
		{"空の文字列は、形式には合う(値は、内側の層が判定する)", `{"sendId":"","body":""}`, "", ""},
		{"本文のエスケープを解く", `{"sendId":"abc","body":"a\nb\t\"c\""}`, "abc", "a\nb\t\"c\""},
		{"本文の改行の表現を、変えない", `{"sendId":"abc","body":"a\r\nb\rc"}`, "abc", "a\r\nb\rc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sendID, body, ok := decodeRequest(tt.body)
			if !ok {
				t.Fatal("形式に合わないと判定した")
			}
			if sendID != tt.wantSendID || body != tt.wantBody {
				t.Fatalf("got (%q, %q), want (%q, %q)", sendID, body, tt.wantSendID, tt.wantBody)
			}
		})
	}
}

// 本文の中の、文字列として正しくない並びは、形式の誤りとして拒否せず、そのまま内側へ渡す。
func TestDecodeStringFields_KeepsInvalidBodySequences(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"対にならないサロゲートのエスケープ", `{"sendId":"abc","body":"a` + esc("d83d") + `b"}`},
		{"正しくない UTF-8 のバイト", "{\"sendId\":\"abc\",\"body\":\"a\xFFb\"}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, body, ok := decodeRequest(tt.body)
			if !ok {
				t.Fatal("形式に合わないと判定した")
			}
			if utf8.ValidString(body) {
				t.Fatalf("正しい UTF-8 の並びに置き換わった: %q", body)
			}
			if strings.Contains(body, "\xEF\xBF\xBD") {
				t.Fatalf("U+FFFD に置き換わった: %q", body)
			}
		})
	}
}

func TestDecodeStringFields_Malformed(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"空", ""},
		{"JSON として壊れている", `{"sendId":"abc","body":"hello"`},
		{"JSON ではない", `hello`},
		{"オブジェクトではない(配列)", `["abc","hello"]`},
		{"オブジェクトではない(文字列)", `"hello"`},
		{"null", `null`},
		{"sendId がない", `{"body":"hello"}`},
		{"body がない", `{"sendId":"abc"}`},
		{"sendId が null", `{"sendId":null,"body":"hello"}`},
		{"body が null", `{"sendId":"abc","body":null}`},
		{"sendId が数値", `{"sendId":123,"body":"hello"}`},
		{"body が数値", `{"sendId":"abc","body":123}`},
		{"body がオブジェクト", `{"sendId":"abc","body":{"text":"hello"}}`},
		{"body が配列", `{"sendId":"abc","body":["hello"]}`},
		{"JSON の値の後ろに、余分な内容がある", `{"sendId":"abc","body":"hello"} {"sendId":"abc","body":"hello"}`},
		{"JSON の値の後ろに、余分な文字がある", `{"sendId":"abc","body":"hello"}x`},
		{"本文に、エスケープされていない制御文字がある", "{\"sendId\":\"abc\",\"body\":\"a\x01b\"}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, ok := decodeRequest(tt.body); ok {
				t.Fatal("形式に合うと判定した")
			}
		})
	}
}

func TestDecodeStringFields_SizeLimit(t *testing.T) {
	const overhead = len(`{"sendId":"abc","body":""}`)

	atLimit := `{"sendId":"abc","body":"` + strings.Repeat("a", maxRequestBodyBytes-overhead) + `"}`
	if len(atLimit) != maxRequestBodyBytes {
		t.Fatalf("テストの前提が違う: %d", len(atLimit))
	}
	if _, _, ok := decodeRequest(atLimit); !ok {
		t.Fatal("上限と同じ大きさの要求を、形式に合わないと判定した")
	}

	overLimit := `{"sendId":"abc","body":"` + strings.Repeat("a", maxRequestBodyBytes-overhead+1) + `"}`
	if _, _, ok := decodeRequest(overLimit); ok {
		t.Fatal("上限を超える要求を、形式に合うと判定した")
	}
}

// 登録とログインの要求の文字列も、どの項目も、置き換えずに復号する(ADR-015)。大きさの上限は、16 KiB である。
func TestDecodeStringFields_AccountRequests(t *testing.T) {
	decode := func(body string) (map[string]string, bool) {
		r := httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(body))
		return decodeStringFields(httptest.NewRecorder(), r, maxAccountBodyBytes, "signupCredential", "handle", "displayName", "secret")
	}

	fields, ok := decode(`{"signupCredential":"c","handle":"h","displayName":"d` + esc("d83d") + `","secret":"s` + "\xFF" + `"}`)
	if !ok {
		t.Fatal("形式に合わないと判定した")
	}
	if fields["signupCredential"] != "c" || fields["handle"] != "h" {
		t.Fatalf("項目が違う: %q", fields)
	}
	for _, name := range []string{"displayName", "secret"} {
		if utf8.ValidString(fields[name]) || strings.Contains(fields[name], "\xEF\xBF\xBD") {
			t.Fatalf("%s が、置き換わった: %q", name, fields[name])
		}
	}

	for _, body := range []string{
		`{"signupCredential":"c","handle":"h","displayName":"d"}`,
		`{"signupCredential":"c","handle":"h","displayName":"d","secret":null}`,
		`{"signupCredential":"c","handle":1,"displayName":"d","secret":"s"}`,
	} {
		if _, ok := decode(body); ok {
			t.Fatalf("形式に合うと判定した: %s", body)
		}
	}

	const overhead = len(`{"signupCredential":"","handle":"h","displayName":"d","secret":"s"}`)
	atLimit := `{"signupCredential":"` + strings.Repeat("a", maxAccountBodyBytes-overhead) + `","handle":"h","displayName":"d","secret":"s"}`
	if _, ok := decode(atLimit); !ok || len(atLimit) != 16*1024 {
		t.Fatalf("上限と同じ大きさの要求を、形式に合わないと判定した(%d バイト)", len(atLimit))
	}
	if _, ok := decode(strings.Replace(atLimit, `"handle":"h"`, `"handle":"hh"`, 1)); ok {
		t.Fatal("上限を超える要求を、形式に合うと判定した")
	}
}

// ML-18、ADR-027: 省いてよい項目(端末の表示言語の指定)は、項目がない場合と、値が、JSON の文字列でない
// 場合に、空の文字列として取り出す。形式の誤りとしない。必須の項目の扱いは、変わらない。
func TestLenientStringField(t *testing.T) {
	decode := func(body string) (contact, designation string, ok bool) {
		r := httptest.NewRequest(http.MethodPost, "/api/signups", strings.NewReader(body))
		raw, ok := decodeJSONObject(httptest.NewRecorder(), r, maxAccountBodyBytes)
		if !ok {
			return "", "", false
		}
		fields, ok := requiredStringFields(raw, "contact")
		if !ok {
			return "", "", false
		}
		return fields["contact"], lenientStringField(raw, "displayLanguage"), true
	}

	tests := []struct {
		name string
		body string
		want string
	}{
		{"文字列", `{"contact":"c","displayLanguage":"ja"}`, "ja"},
		{"空白がある", `{"contact":"c", "displayLanguage" :  "en" }`, "en"},
		{"対応する言語であるかは、判定しない", `{"contact":"c","displayLanguage":"fr-CA"}`, "fr-CA"},
		{"エスケープを解く", `{"contact":"c","displayLanguage":"j` + esc("0061") + `"}`, "ja"},
		{"項目がない", `{"contact":"c"}`, ""},
		{"空の文字列", `{"contact":"c","displayLanguage":""}`, ""},
		{"数値", `{"contact":"c","displayLanguage":1}`, ""},
		{"真偽値", `{"contact":"c","displayLanguage":true}`, ""},
		{"null", `{"contact":"c","displayLanguage":null}`, ""},
		{"配列", `{"contact":"c","displayLanguage":["ja"]}`, ""},
		{"オブジェクト", `{"contact":"c","displayLanguage":{"value":"ja"}}`, ""},
		{"項目の名前の、大文字と小文字が異なる", `{"contact":"c","DisplayLanguage":"ja"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			contact, designation, ok := decode(tt.body)
			if !ok || contact != "c" {
				t.Fatalf("形式に合わないと判定したか、連絡先が違う: %q, %v", contact, ok)
			}
			if designation != tt.want {
				t.Fatalf("指定が違う: got %q, want %q", designation, tt.want)
			}
		})
	}

	// 文字列は、置き換えずに復号する。正しくない並びを、正しくないまま渡す。
	_, designation, ok := decode("{\"contact\":\"c\",\"displayLanguage\":\"ja\xFF\"}")
	if !ok || utf8.ValidString(designation) || strings.Contains(designation, "\xEF\xBF\xBD") {
		t.Fatalf("指定が、置き換わった: %q, %v", designation, ok)
	}

	// 本文の全体が、形式に合わない場合は、これまで通り、形式に合わないと判定する。
	for _, body := range []string{
		``,
		`{"contact":"c","displayLanguage":"ja"`,
		`{"displayLanguage":"ja"}`,
		`{"contact":null,"displayLanguage":"ja"}`,
		`["c","ja"]`,
		`{"contact":"c","displayLanguage":"` + strings.Repeat("a", maxAccountBodyBytes) + `"}`,
	} {
		if _, _, ok := decode(body); ok {
			t.Fatalf("形式に合うと判定した: %.40s", body)
		}
	}
}
