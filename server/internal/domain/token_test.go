package domain

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// 資格は、乱数の32バイトを、小文字の16進の、64文字で表す。
func TestNewToken(t *testing.T) {
	random := bytes.NewReader(append(bytes.Repeat([]byte{0xAB}, 32), bytes.Repeat([]byte{0x01}, 32)...))
	first, err := NewToken(random)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat("ab", 32); first.Reveal() != want {
		t.Errorf("got %q, want %q", first.Reveal(), want)
	}
	second, err := NewToken(random)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat("01", 32); second.Reveal() != want {
		t.Errorf("続きを読んでいない: got %q, want %q", second.Reveal(), want)
	}
	// 作った資格は、形式の検証を通り、同じ値になる。
	if parsed, err := ParseToken(first.Reveal()); err != nil || parsed != first {
		t.Errorf("作った資格を、読めない: %v", err)
	}
}

// 乱数を、必要な分だけ読めない場合は、短い資格を作らずに、失敗する。
func TestNewTokenFailsOnShortRandom(t *testing.T) {
	for _, n := range []int{0, 31} {
		token, err := NewToken(bytes.NewReader(make([]byte, n)))
		if err == nil || token != (Token{}) {
			t.Errorf("%d バイトで、失敗しなかった", n)
		}
	}
}

func TestParseToken(t *testing.T) {
	valid := strings.Repeat("09af", 16)
	if token, err := ParseToken(valid); err != nil || token.Reveal() != valid {
		t.Fatalf("受け付けなかった: %v", err)
	}
	for name, raw := range map[string]string{
		"空":           "",
		"63文字":        valid[:63],
		"65文字":        valid + "0",
		"大文字":         strings.ToUpper(valid),
		"16進でない文字":    "g" + valid[1:],
		"「/」":         "/" + valid[1:],
		"「:」":         ":" + valid[1:],
		"前の空白":        " " + valid[1:],
		"ASCII でない文字": "あ" + valid[3:],
	} {
		if _, err := ParseToken(raw); !errors.Is(err, ErrTokenInvalid) {
			t.Errorf("%s: 拒否しなかった: %v", name, err)
		}
	}
}

func TestTokenHash(t *testing.T) {
	raw := strings.Repeat("0a", 32)
	token, err := ParseToken(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := token.Hash(), TokenHash(sha256.Sum256([]byte(raw))); got != want {
		t.Errorf("got %x, want %x", got, want)
	}
	other, err := ParseToken(strings.Repeat("0b", 32))
	if err != nil {
		t.Fatal(err)
	}
	if other.Hash() == token.Hash() {
		t.Error("異なる資格の、計算した値が、同じである")
	}
}

// 秘密と、資格は、どの書式の指定でも、値を出さない(CMN-04)。
func TestSecretAndTokenAreNotFormatted(t *testing.T) {
	const mark = "0123456789abcdef"
	secret, err := NewSecret(mark)
	if err != nil {
		t.Fatal(err)
	}
	token, err := ParseToken(strings.Repeat(mark, 4))
	if err != nil {
		t.Fatal(err)
	}
	hexMark := fmt.Sprintf("%x", mark)
	type holder struct {
		Secret Secret
		Token  *Token
	}
	for _, v := range []any{secret, &secret, token, &token, holder{secret, &token}, []Token{token}} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
			out := strings.ToLower(fmt.Sprintf(verb, v))
			if strings.Contains(out, mark) || strings.Contains(out, hexMark) {
				t.Errorf("%T の %s が、値を出した", v, verb)
			}
		}
	}
}
