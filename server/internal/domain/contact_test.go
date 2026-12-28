package domain

import (
	"errors"
	"strings"
	"testing"
)

// 連絡先の、仕様の境界の値(AUTH-04)。
func TestNewContact(t *testing.T) {
	l63 := strings.Repeat("a", 63)
	local64 := strings.Repeat("a", 64)
	// 64 + 1 + 189 = 254
	host189 := l63 + "." + l63 + "." + strings.Repeat("b", 61)
	accepted := []struct{ name, raw, want string }{
		{"最も短い形", "a@b.c", "a@b.c"},
		{"「.」が続く", "a..b@c.d", "a..b@c.d"},
		{"「.」で始まる", ".a@c.d", ".a@c.d"},
		{"「.」で終わる", "a.@c.d", "a.@c.d"},
		{"英大文字は、小文字に揃える", "A@B.C", "a@b.c"},
		{"英大文字の両端", "AZ@AZ.AZ", "az@az.az"},
		{"使える記号のすべて", "!#$%&'*+-/=?^_`{|}~.09az@b.c", "!#$%&'*+-/=?^_`{|}~.09az@b.c"},
		{"「@」の後の部分の、中の「-」と数字", "a@b-1.2-c", "a@b-1.2-c"},
		{"「-」が続く", "a@b--c.d", "a@b--c.d"},
		{"長さ 254", local64 + "@" + host189, local64 + "@" + host189},
		{"「@」の前が、長さ 64", local64 + "@b.c", local64 + "@b.c"},
		{"「.」で区切った部分が、長さ 63", "a@" + l63 + ".c", "a@" + l63 + ".c"},
	}
	for _, tt := range accepted {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewContact(tt.raw)
			if err != nil {
				t.Fatalf("受け付けなかった: %v", err)
			}
			if got.String() != tt.want {
				t.Fatalf("got %q, want %q", got.String(), tt.want)
			}
		})
	}

	rejected := []struct{ name, raw string }{
		{"空", ""},
		{"「@」がない", "a.b"},
		{"「@」だけ", "@"},
		{"「@」が、2つ", "a@@b.c"},
		{"「@」が、離れて2つ", "a@b@c.d"},
		{"「@」の前が、空", "@b.c"},
		{"「@」の後が、空", "a@"},
		{"「@」の後の部分が、1つ", "a@b"},
		{"「@」の後に、空の部分", "a@b..c"},
		{"「@」の後が、「.」で始まる", "a@.b.c"},
		{"「@」の後が、「.」で終わる", "a@b.c."},
		{"「-」で始まる部分", "a@-b.c"},
		{"「-」で終わる部分", "a@b-.c"},
		{"「-」だけの部分", "a@-.c"},
		{"「@」の後の「_」", "a@b_c.d"},
		{"「@」の前の空白", "a b@c.d"},
		{"前の空白", " a@b.c"},
		{"後の空白", "a@b.c "},
		{"改行", "a@b.c\n"},
		{"復帰と改行", "a\r\nb@c.d"},
		{"制御文字", "a\x00@b.c"},
		{"U+007F", "a\u007f@b.c"},
		{"「@」の前の、ASCII でない文字", "あ@b.c"},
		{"「@」の後の、ASCII でない文字", "a@あ.c"},
		{"小文字にすると ASCII になる文字(U+212A)", "\u212a@b.c"},
		{"使えない記号 \"", "\"a\"@b.c"},
		{"使えない記号 (", "a(@b.c"},
		{"使えない記号 )", "a)@b.c"},
		{"使えない記号 ,", "a,b@c.d"},
		{"使えない記号 :", "a:b@c.d"},
		{"使えない記号 ;", "a;b@c.d"},
		{"使えない記号 <", "<a@b.c"},
		{"使えない記号 >", "a>@b.c"},
		{"使えない記号 [", "a[@b.c"},
		{"使えない記号 \\", "a\\@b.c"},
		{"使えない記号 ]", "a]@b.c"},
		{"長さ 255", local64 + "@" + host189 + "b"},
		{"「@」の前が、長さ 65", local64 + "a@b.c"},
		{"「.」で区切った部分が、長さ 64", "a@" + l63 + "a.c"},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewContact(tt.raw); !errors.Is(err, ErrContactInvalid) {
				t.Fatalf("拒否しなかった: %v", err)
			}
		})
	}
}

// 揃えるのは、英大文字だけである。検証を通らない値も、揃える。
func TestNormalizeContact(t *testing.T) {
	for raw, want := range map[string]string{
		"":           "",
		"AZaz@[`{09": "azaz@[`{09",
		"Àあ\u212a":   "Àあ\u212a", // 小文字にすると、ASCII になる文字
		" A ":        " a ",
	} {
		if got := NormalizeContact(raw); got != want {
			t.Errorf("%q: got %q, want %q", raw, got, want)
		}
	}
}

// 計算した値は、決まった長さであり、元の値を含まない。同じ値からは、同じ値になる。
func TestContactDigest(t *testing.T) {
	a := ContactDigest("a@b.c")
	if a != ContactDigest("a@b.c") {
		t.Error("同じ連絡先の、計算した値が、異なる")
	}
	if a == ContactDigest("b@b.c") {
		t.Error("異なる連絡先の、計算した値が、同じである")
	}
	long := ContactDigest(strings.Repeat("x", 10000))
	if len(a) != 64 || len(long) != 64 {
		t.Errorf("長さが違う: %d、%d", len(a), len(long))
	}
	if strings.Contains(a, "a@b.c") {
		t.Error("計算した値が、連絡先を含む")
	}
}

func TestRestoreContact(t *testing.T) {
	const stored = "not a contact"
	if got := RestoreContact(stored).String(); got != stored {
		t.Fatalf("got %q, want %q", got, stored)
	}
}
