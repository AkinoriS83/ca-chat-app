package domain

import (
	"errors"
	"strings"
	"testing"
)

// 本文の検証の、仕様の境界の値(MSG-01〜04)。
func TestNewBody(t *testing.T) {
	const emoji = "\U0001F600" // 基本多言語面の外の文字
	tests := []struct {
		name string
		raw  string
		want error // nil は、受け付けることを表す
	}{
		// MSG-01
		{"MSG-01 対にならないサロゲート", "a\xed\xa0\x80b", ErrBodyInvalidChar},
		{"MSG-01 途切れた並び", "a\xe3\x81", ErrBodyInvalidChar},
		{"MSG-01 現れない値のバイト", "\xff", ErrBodyInvalidChar},
		// MSG-02
		{"MSG-02 2,000 は受け付ける", strings.Repeat("a", 2000), nil},
		{"MSG-02 2,001 は拒否する", strings.Repeat("a", 2001), ErrBodyTooLong},
		{"MSG-02 基本多言語面の外の文字 2,000 個は受け付ける", strings.Repeat(emoji, 2000), nil},
		{"MSG-02 基本多言語面の外の文字 2,001 個は拒否する", strings.Repeat(emoji, 2001), ErrBodyTooLong},
		// MSG-03
		{"MSG-03 U+000A は受け付ける", "a\nb", nil},
		{"MSG-03 U+0009 は受け付ける", "a\tb", nil},
		{"MSG-03 U+000D は拒否する", "a\rb", ErrBodyInvalidChar},
		{"MSG-03 U+000D U+000A は、揃えずに、拒否する", "a\r\nb", ErrBodyInvalidChar},
		{"MSG-03 U+0000 は拒否する", "a\x00b", ErrBodyInvalidChar},
		{"MSG-03 U+007F は拒否する", "a\u007fb", ErrBodyInvalidChar},
		{"MSG-03 U+009F は拒否する", "a\u009fb", ErrBodyInvalidChar},
		// MSG-04
		{"MSG-04 長さが 0", "", ErrBodyEmpty},
		{"MSG-04 空白と改行だけ", " \n\t ", ErrBodyEmpty},
		{"MSG-04 U+3000 だけ", "\u3000", ErrBodyEmpty},
		{"MSG-04 空白のほかに1文字を含む", "  a ", nil},
		{"MSG-04 U+200B だけは受け付ける", "\u200b", nil},
		// 上のほかの文字は、受け付ける
		{"書式文字(U+202E)は受け付ける", "a\u202eb", nil},
		{"絵文字の合成(U+200D)は受け付ける", "\U0001F468\u200d\U0001F469\u200d\U0001F467", nil},
		{"U+FFFD は受け付ける", "\ufffd", nil},
		// 複数に当たる本文は、表の上から順に判定する
		{"順序 MSG-01 と MSG-02 に当たれば MSG-01", strings.Repeat("a", 2001) + "\xff", ErrBodyInvalidChar},
		{"順序 MSG-02 と MSG-03 に当たれば MSG-02", strings.Repeat("a", 2000) + "\x00", ErrBodyTooLong},
		{"順序 MSG-02 と MSG-04 に当たれば MSG-02", strings.Repeat(" ", 2001), ErrBodyTooLong},
		{"順序 MSG-03 と MSG-04 に当たれば MSG-03", " \r ", ErrBodyInvalidChar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := NewBody(tt.raw)
			if !errors.Is(err, tt.want) {
				t.Fatalf("エラーが、期待と違う: got %v, want %v", err, tt.want)
			}
			if tt.want == nil && body.String() != tt.raw {
				t.Fatalf("本文を、受け取った通りに持っていない")
			}
		})
	}
}

// エラーの文面に、本文を含めない(CMN-04)。
func TestNewBodyErrorDoesNotContainBody(t *testing.T) {
	const secret = "himitsu-no-honbun"
	for _, raw := range []string{secret + "\x00", secret + "\xff", strings.Repeat(secret, 200)} {
		_, err := NewBody(raw)
		if err == nil {
			t.Fatalf("拒否されなかった")
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("エラーの文面が、本文を含む: %q", err.Error())
		}
	}
}

// 再現は、検証を、やり直さない。
func TestRestoreBody(t *testing.T) {
	const stored = "a\x00b"
	if got := RestoreBody(stored).String(); got != stored {
		t.Fatalf("got %q, want %q", got, stored)
	}
}
