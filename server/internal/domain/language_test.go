package domain

import "testing"

// LNG-07: 案内の言語。対応する言語を示さない値と、値がない場合は、英語である。
func TestNoticeLanguage(t *testing.T) {
	if got := NoticeLanguage(nil); got != English() {
		t.Errorf("値がない: got %+v", got)
	}
	for raw, want := range map[string]Language{
		"ja": Japanese(), "en": English(),
		"JA": English(), "ja-JP": English(), " ja": English(), "ja ": English(), "fr": English(), "": English(),
	} {
		if got := NoticeLanguage(&raw); got != want {
			t.Errorf("%q: got %+v, want %+v", raw, got, want)
		}
	}
}

// 2つの言語は、異なる値であり、ゼロ値は、英語である。
func TestLanguageValues(t *testing.T) {
	if English() == Japanese() {
		t.Error("2つの言語を、区別できない")
	}
	if (Language{}) != English() {
		t.Error("ゼロ値が、英語でない")
	}
}
