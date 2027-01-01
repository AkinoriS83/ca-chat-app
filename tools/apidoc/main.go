// apidoc は、サーバーのソースコードから、Web API のドキュメントを、Markdown で作る。
//
//	使い方: apidoc <サーバーのモジュールの置き場所>
//
// ドキュメントは、標準出力に書く。同じソースコードからは、いつも、同じ内容を作る。日付、コミットの識別子、実行した環境に
// 依るものを、書かない。文言は、ソースコードのコメントと、この道具が持つ、決まった文言だけである。
//
// 対応していない書き方を見つけた場合は、省かずに、位置を示して、失敗で終わる。
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "使い方: apidoc <サーバーのモジュールの置き場所>")
		os.Exit(2)
	}
	doc, err := extract(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "apidoc:", err)
		os.Exit(1)
	}
	if _, err := os.Stdout.WriteString(render(doc)); err != nil {
		fmt.Fprintln(os.Stderr, "apidoc:", err)
		os.Exit(1)
	}
}
