package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// CMN-10: 形が崩れていて、内容を取り出せない送信を、拒否する。文字列でない値と、同じ名前の項目の重なりを含む。
func TestUnreadableSendBody(t *testing.T) {
	cases := map[string]string{
		"本体がない":            ``,
		"空白だけ":             ` `,
		"JSON でない":         `body=a`,
		"途中で終わる":           `{"body":"a"`,
		"閉じていない文字列":        `{"body":"a}`,
		"値の後に、続きがある":       `{"body":"a"} x`,
		"値が、2つ並ぶ":          `{"body":"a"}{"body":"b"}`,
		"配列":               `[]`,
		"文字列":              `"body"`,
		"数":                `1`,
		"末尾のコンマ":           `{"body":"a",}`,
		"引用符のない名前":         `{body:"a"}`,
		"本文が数":             `{"body":123}`,
		"本文が真偽":            `{"body":true}`,
		"本文が配列":            `{"body":["a"]}`,
		"本文がオブジェクト":        `{"body":{"text":"a"}}`,
		"送信の識別子が数":         `{"sendId":1,"body":"a"}`,
		"会話の識別子が配列":        `{"conversationId":[],"body":"a"}`,
		"相手がオブジェクト":        `{"partner":{},"body":"a"}`,
		"相手を識別する値が数":       `{"partner":"bob","partnerId":1,"body":"a"}`,
		"本文の項目の重なり":        `{"body":"a","body":"b"}`,
		"送信の識別子の重なり":       `{"sendId":"` + sendID + `","sendId":"` + sendID + `","body":"a"}`,
		"知らない項目の重なり":       `{"x":1,"x":2,"body":"a"}`,
		"正しくないエスケープ":       `{"sendId":"\q","body":"a"}`,
		"エスケープのない制御文字":     "{\"body\":\"a\nb\"}",
		"本文の中の、途切れ":        `{"body":"abc`,
		"本文の中の、正しくないエスケープ": `{"body":"a\qb"}`,
		"本文の中の、途切れたエスケープ":  `{"body":"a\u12"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantError(t, f.do(as(request("POST", "/api/messages", body), "alice")), http.StatusBadRequest, "unreadable")
			if f.send.calls != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}
}

// MSG-01: 本文が、Unicode のスカラー値の列として、正しくない送信を、使えない文字があることを示して、拒否する。
func TestBodyInvalidSequence(t *testing.T) {
	cases := map[string]string{
		"正しくない UTF-8":         "{\"body\":\"a\xffb\"}",
		"途切れた UTF-8":          "{\"body\":\"a\xe3\x81\"}",
		"UTF-8 で表したサロゲート":     "{\"body\":\"\xed\xa0\x80\"}",
		"対にならない、上位のサロゲート":     `{"body":"a\ud83db"}`,
		"対にならない、下位のサロゲート":     `{"body":"\ude00"}`,
		"逆の順のサロゲート":           `{"body":"\ude00\ud83d"}`,
		"本文が、最初の項目でない":        `{"sendId":"` + sendID + `","partner":"bob","body":"\ud800"}`,
		"本文の後の項目も、正しくない並びである": "{\"body\":\"\\ud800\",\"sendId\":\"\xff\"}",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantError(t, f.do(as(request("POST", "/api/messages", body), "alice")), http.StatusUnprocessableEntity, "body_invalid_char")
			if f.send.calls != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}
}

// CMN-10: 本文を除く、要求の内容が、正しくない並びである要求を、拒否する。
func TestInvalidSequenceOutsideBody(t *testing.T) {
	bodies := map[string]string{
		"送信の識別子":           "{\"sendId\":\"\xff\",\"body\":\"a\"}",
		"相手":               "{\"partner\":\"\\ud800\",\"body\":\"a\"}",
		"会話の識別子":           "{\"conversationId\":\"\xff\",\"body\":\"a\"}",
		"知らない項目":           "{\"extra\":\"\xff\",\"body\":\"a\"}",
		"項目の名前":            "{\"bo\xffdy\":\"a\"}",
		"本文より前の項目と、本文":     "{\"sendId\":\"\xff\",\"body\":\"\xff\"}",
		"本文と、本文の後の、形の崩れ":   "{\"body\":\"\xff\",\"sendId\":1}",
		"本文の中の、オブジェクトの中の値": "{\"body\":{\"x\":\"\xff\"}}",
	}
	for name, body := range bodies {
		t.Run("送信の本体: "+name, func(t *testing.T) {
			f := newFixture(t)
			wantError(t, f.do(as(request("POST", "/api/messages", body), "alice")), http.StatusBadRequest, "unreadable")
			if f.portCalls() != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}

	requests := map[string]func() *http.Request{
		"相手":     func() *http.Request { return as(request("GET", "/api/conversations?partner=%ff", ""), "alice") },
		"会話の識別子": func() *http.Request { return as(request("GET", "/api/conversations/%ff/messages", ""), "alice") },
		"起点": func() *http.Request {
			return as(request("GET", "/api/conversations/"+convID+"/messages?before=%ed%a0%80", ""), "alice")
		},
		"続きの位置":             func() *http.Request { return as(request("GET", "/api/conversation-list?after=%ff", ""), "alice") },
		"解除の、相手を識別する値":      func() *http.Request { return as(request("DELETE", "/api/blocks?partnerId=%ff", ""), "alice") },
		"ブロックしている相手の、続きの位置": func() *http.Request { return as(request("GET", "/api/blocks?after=1_%ff", ""), "alice") },
		"一覧の1件分の、会話の識別子":    func() *http.Request { return as(request("GET", "/api/conversation-list/%ff", ""), "alice") },
	}
	for name, newRequest := range requests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantError(t, f.do(newRequest()), http.StatusBadRequest, "unreadable")
			if f.portCalls() != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}
}

// CMN-10: 問い合わせの引数の形が、崩れている要求を、拒否する。
func TestMalformedQuery(t *testing.T) {
	for _, target := range []string{
		"/api/conversations?partner=%zz",
		"/api/conversations?partner=bob&x=%",
		"/api/conversations/" + convID + "/messages?before=%2",
		"/api/conversation-list?after=%zz",
		"/api/conversation-list/" + convID + "?x=%",
		"/api/blocks?after=%zz",
		"/api/stream?x=%zz",
		"/api/conversations?partner=bob;x=1",
	} {
		f := newFixture(t)
		wantError(t, f.do(as(request("GET", target, ""), "alice")), http.StatusBadRequest, "unreadable")
		if f.portCalls() != 0 {
			t.Errorf("%s: 口を呼んだ", target)
		}
	}
}

// CMN-10: 読み取る大きさの上限。32,768 バイトは読み、32,769 バイトは拒否する。
func TestBodySizeLimit(t *testing.T) {
	const prefix, suffix = `{"body":"a"`, `}`
	// 空白で、大きさを揃える。
	sized := func(size int) string {
		return prefix + strings.Repeat(" ", size-len(prefix)-len(suffix)) + suffix
	}

	f := newFixture(t)
	body := sized(32768)
	if len(body) != 32768 {
		t.Fatalf("本体の大きさが違う: %d", len(body))
	}
	if rec := f.do(as(request("POST", "/api/messages", body), "alice")); rec.Code != http.StatusOK || f.send.calls != 1 {
		t.Errorf("32,768 バイトの本体を、読めない: %d", rec.Code)
	}

	f = newFixture(t)
	body = sized(32769)
	wantError(t, f.do(as(request("POST", "/api/messages", body), "alice")), http.StatusBadRequest, "unreadable")
	if f.send.calls != 0 {
		t.Errorf("32,769 バイトの本体で、口を呼んだ")
	}

	// 大きさを、あらかじめ示さない要求でも、同じである。
	f = newFixture(t)
	r := as(request("POST", "/api/messages", ""), "alice")
	r.ContentLength = -1
	r.Body = readCloser{strings.NewReader(sized(32769))}
	wantError(t, f.do(r), http.StatusBadRequest, "unreadable")
	if f.send.calls != 0 {
		t.Errorf("大きさを示さない、32,769 バイトの本体で、口を呼んだ")
	}
}

type readCloser struct{ *strings.Reader }

func (readCloser) Close() error { return nil }

// CMN-10: 上限ちょうどの本文(2,000 個)を、すべて、基本多言語面の外の文字とし、すべて、エスケープの形で表した送信を、読める。
func TestReadsFullyEscapedLongestBody(t *testing.T) {
	f := newFixture(t)
	body := `{"conversationId":"` + convID + `","partner":null,"sendId":"` + sendID + `","body":"` +
		strings.Repeat(`\ud83d\ude00`, 2000) + `"}`
	if len(body) > maxBodyBytes {
		t.Fatalf("本体が、上限を超えている: %d", len(body))
	}
	rec := f.do(as(request("POST", "/api/messages", body), "alice"))
	if rec.Code != http.StatusOK || f.send.calls != 1 {
		t.Fatalf("読めない: %d %s", rec.Code, rec.Body.String())
	}
	if got := *f.send.in.Body; got != strings.Repeat("😀", 2000) {
		t.Errorf("本文が違う: 長さ %d", len(got))
	}
}

// 判定の順序: 読み取れない要求は、資格がなくても、読み取れないことを示して、拒否する(CMN-10 は、AUTH-03 より先である)。
func TestUnreadableBeforeLogin(t *testing.T) {
	f := newFixture(t)
	wantError(t, f.do(request("POST", "/api/messages", `{"body":`)), http.StatusBadRequest, "unreadable")
	wantError(t, f.do(request("POST", "/api/messages", `{"body":"\ud800"}`)), http.StatusUnprocessableEntity, "body_invalid_char")
	wantError(t, f.do(request("GET", "/api/conversations?partner=%zz", "")), http.StatusBadRequest, "unreadable")
	wantError(t, f.do(request("GET", "/api/stream?x=%zz", "")), http.StatusBadRequest, "unreadable")
	if f.portCalls() != 0 {
		t.Errorf("口を呼んだ: %d回", f.portCalls())
	}
}
