package domain

// Language は、対応する言語(日本語、英語)の、どちらかを表す。ゼロ値は、英語である。値を比べられる(==)。
//
// 取りうる値を、この2つに限るため、項目を公開しない。値は、English と Japanese で得る。
type Language struct {
	japanese bool
}

// English は、英語を返す。
func English() Language { return Language{} }

// Japanese は、日本語を返す。
func Japanese() Language { return Language{japanese: true} }

// NoticeLanguage は、要求に添えられた値から、案内の言語を決める(LNG-07)。
//
// raw が、"ja" に一致すれば、日本語を、そのほか(nil、"en"、対応する言語を示さない値)であれば、英語を返す。
// 大文字と小文字を区別し、地域を示す部分("ja-JP")と、前後の空白を、許さない。
func NoticeLanguage(raw *string) Language {
	if raw != nil && *raw == "ja" {
		return Japanese()
	}
	return English()
}
