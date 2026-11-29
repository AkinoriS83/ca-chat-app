package domain

import "testing"

// ML-18、ML-D5: 指定は、"ja" と "en" に、完全に一致する場合だけ、その言語になる。
// ほかの指定は、既定の言語(英語)になる。変換は、失敗しない。
func TestParseDisplayLanguage(t *testing.T) {
	tests := []struct {
		name        string
		designation string
		want        DisplayLanguage
	}{
		{"日本語", "ja", DisplayLanguageJapanese},
		{"英語", "en", DisplayLanguageEnglish},
		{"空", "", DisplayLanguageEnglish},
		{"対応する言語でない", "fr", DisplayLanguageEnglish},
		{"大文字", "JA", DisplayLanguageEnglish},
		{"地域を伴う", "ja-JP", DisplayLanguageEnglish},
		{"前に空白がある", " ja", DisplayLanguageEnglish},
		{"後ろに空白がある", "ja ", DisplayLanguageEnglish},
		{"後ろに改行がある", "ja\n", DisplayLanguageEnglish},
		{"文字列として正しくない並び", "ja\xff", DisplayLanguageEnglish},
		{"文字列として正しくない並びだけ", "\xff\xfe", DisplayLanguageEnglish},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseDisplayLanguage(tt.designation); got != tt.want {
				t.Fatalf("言語が違う: got %d, want %d", got, tt.want)
			}
		})
	}
}

// ML-D1: 既定の言語は、英語である。ゼロ値は、対応する言語の、どちらでもない。
func TestDisplayLanguage_DefaultAndZeroValue(t *testing.T) {
	if DefaultDisplayLanguage != DisplayLanguageEnglish {
		t.Fatalf("既定の言語が違う: %d", DefaultDisplayLanguage)
	}
	var zero DisplayLanguage
	if zero == DisplayLanguageJapanese || zero == DisplayLanguageEnglish {
		t.Fatal("ゼロ値が、対応する言語になっている")
	}
}
