package domain

// DisplayLanguage は、対応する言語(日本語と英語)の、どちらであるかを表す。ゼロ値は、どちらでもない。
//
// 文字列にする操作は、置かない。表示言語は、記録に出力しない(ML-21)。
// 復元用の関数も、置かない。保管しないためである(ML-20)。
type DisplayLanguage int

const (
	// DisplayLanguageJapanese は、日本語である。
	DisplayLanguageJapanese DisplayLanguage = iota + 1
	// DisplayLanguageEnglish は、英語である。
	DisplayLanguageEnglish
)

// DefaultDisplayLanguage は、既定の言語である(ML-D1)。
const DefaultDisplayLanguage = DisplayLanguageEnglish

// ParseDisplayLanguage は、サーバーへ伝えられた指定を、対応する言語にする。
// "ja" と "en" に、完全に一致する指定だけを、その言語とする。ほかの指定は、既定の言語とする。失敗しない(ML-D5)。
//
// 大文字と小文字が異なる指定と、地域を伴う指定も、既定の言語になる。言語の設定を解釈する規則は、
// クライアントにだけ置く(ADR-027)。
func ParseDisplayLanguage(designation string) DisplayLanguage {
	switch designation {
	case "ja":
		return DisplayLanguageJapanese
	case "en":
		return DisplayLanguageEnglish
	default:
		return DefaultDisplayLanguage
	}
}
