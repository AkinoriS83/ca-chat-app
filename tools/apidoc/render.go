package main

import (
	"fmt"
	"strings"
	"unicode"
)

// marker は、この道具が作ったファイルであることを示す行。Makefile が、上書きしてよいファイルかどうかを、この行で見分ける。
const marker = "<!-- make api-doc が作った -->"

// render は、ドキュメントを、Markdown にする。
func render(doc document) string {
	w := &writer{}
	w.line(marker)
	w.line("# Web API")
	w.line("")
	w.line("> サーバーのソースコードから、`make api-doc` で作ったドキュメントです。手で直さず、ソースコードを直して、作り直します。作った後の変更は、反映されていません。")
	w.line("")
	w.line("説明の文は、ソースコードのコメントです。`AUTH-08` のような識別子は、仕様(`docs/spec.md`)の項目を、`ADR-0003` のような識別子は、設計の判断の記録(`docs/adr/`)を指します。")
	w.line("")

	w.line("## 操作の一覧")
	w.line("")
	w.table("操作", "方式", "パス", "ログイン")
	for _, op := range doc.operations {
		w.row(link(op.title), code(op.method), code(op.path), loginText(op.login))
	}
	w.line("")

	w.line("## 共通の決まり")
	w.line("")
	w.line("- 要求の本体、応答、配信の内容は、JSON で表します。")
	w.line("- 要求の項目の「か null」は、値が null の場合と、項目がない場合を、区別せずに受け取ることを表します。省いた要求が受け付けられるかどうかと、値の条件(長さ、使える文字など)は、ソースコードの型からは分からないため、このドキュメントには書きません。仕様の項目を見てください。")
	w.line("- 問い合わせの引数と、パスの引数は、文字列です。")
	w.line(fmt.Sprintf("- 拒否と失敗の応答は、どれも、%s の形です。操作ごとの表は、ソースコードの上で、その操作から届く符号を、すべて挙げたものです。", link(doc.errorType)))
	if len(doc.unknown) > 0 {
		var codes []string
		for _, f := range doc.unknown {
			codes = append(codes, f.statusText()+" "+code(f.code))
		}
		w.line(fmt.Sprintf("- 一覧にない、`/api/` の下の要求(方式が違うものを含む)への応答は、%s のどれかです。", strings.Join(codes, "、")))
	}
	w.line("")
	w.table("共通の値", "値", "説明")
	for _, c := range doc.constants {
		w.row(c.label, code(c.value), c.note)
	}
	w.line("")

	w.line("## 操作")
	w.line("")
	for _, op := range doc.operations {
		w.operation(op)
	}

	w.line("## データの形")
	w.line("")
	for _, t := range doc.types {
		w.line("### " + t.name)
		w.line("")
		if t.note != "" {
			w.line(t.note)
			w.line("")
		}
		w.fields(t)
	}

	w.line("## エラーの符号")
	w.line("")
	w.table("状態コード", "符号", "意味")
	for _, f := range doc.failures {
		w.row(f.statusText(), code(f.code), f.note)
	}
	w.line("")
	w.line("### 項目ごとの理由の符号")
	w.line("")
	w.table("符号", "意味")
	for _, f := range doc.fieldCodes {
		w.row(code(f.code), f.note)
	}
	return w.String()
}

type writer struct{ strings.Builder }

func (w *writer) line(s string) { w.WriteString(s + "\n") }

func (w *writer) row(cells ...string) {
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(c, "|", `\|`)
	}
	w.line("| " + strings.Join(cells, " | ") + " |")
}

func (w *writer) table(heads ...string) {
	w.row(heads...)
	w.line(strings.Repeat("|---", len(heads)) + "|")
}

func (w *writer) operation(op operation) {
	w.line("### " + op.title)
	w.line("")
	w.line("```http")
	w.line(op.method + " " + op.path)
	w.line("```")
	w.line("")
	w.line(op.note)
	w.line("")
	w.line("- ログイン: " + loginText(op.login))
	if op.header != "" {
		w.line("- 要るヘッダー: " + code(op.header) + "(値は、問わない)")
	}
	if op.cookie != "" {
		w.line("- Cookie: 成功の応答が、ログイン状態を示す Cookie を、" + op.cookie)
	}
	w.line("")

	if len(op.pathParams)+len(op.queryParams) > 0 {
		w.table("引数", "場所", "指定がない場合")
		for _, name := range op.pathParams {
			w.row(code(name), "パス", "—")
		}
		for _, p := range op.queryParams {
			missing := "空の文字列として扱う"
			if p.optional {
				missing = "指定がないものとして扱う"
			}
			w.row(code(p.name), "問い合わせ", missing)
		}
		w.line("")
	}
	if op.body != nil {
		w.line("**要求の本体**")
		w.line("")
		w.fields(*op.body)
	}

	if op.stream != nil {
		w.line("**成功の応答**: 101。WebSocket の接続に切り替わります。")
		w.line("")
		var names []string
		for _, name := range op.stream.messages {
			names = append(names, link(name))
		}
		w.line("**サーバーから届く内容**: " + strings.Join(names, "、"))
		w.line("")
		if len(op.stream.closeCodes) > 0 {
			w.table("接続を閉じる符号", "意味")
			for _, c := range op.stream.closeCodes {
				w.row(code(c.code), c.note)
			}
			w.line("")
		}
	} else {
		w.line(fmt.Sprintf("**成功の応答**: %d、%s", op.status, link(op.response)))
		w.line("")
	}

	w.line("**拒否と失敗の応答**")
	w.line("")
	w.table("状態コード", "符号", "意味")
	for _, f := range op.failures {
		w.row(f.statusText(), code(f.code), summary(f.note))
	}
	w.line("")
}

func (w *writer) fields(t structType) {
	if len(t.fields) == 0 {
		w.line("項目は、ありません(`{}`)。")
		w.line("")
		return
	}
	w.table("項目", "型", "説明")
	for _, f := range t.fields {
		typ := f.typ
		if f.ref != "" {
			typ = fmt.Sprintf(typ, link(f.ref))
		}
		if f.omitted {
			typ += "(値がない場合は、項目を省く)"
		}
		w.row(code(f.name), typ, f.note)
	}
	w.line("")
}

func loginText(login bool) string {
	if login {
		return "要る"
	}
	return "要らない"
}

func code(s string) string { return "`" + s + "`" }

// link は、同じ文書の中の、見出しへのリンクを作る。行き先は、GitHub が、見出しから作る名前に合わせる。
func link(heading string) string {
	anchor := strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), r == '-', r == '_':
			return unicode.ToLower(r)
		}
		return -1
	}, heading)
	return "[" + heading + "](#" + anchor + ")"
}

// summary は、説明の最初の文から、仕様の項目の識別子を示す括弧を除く。理由の説明が挙げる項目は、ほかの操作のものを含み、
// 2つ目からの文は、サーバーの中の事情を含むためである。説明の全体は、「エラーの符号」の表にある。
func summary(s string) string {
	if start, end := strings.Index(s, "("), strings.LastIndex(s, ")"); start >= 0 && start < end && strings.Contains(s[start:end], "-") {
		s = s[:start] + s[end+len(")"):]
	}
	if first, _, ok := strings.Cut(s, "。"); ok {
		return first + "。"
	}
	return s
}
