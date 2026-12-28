package domain

import (
	"errors"
	"strings"
	"testing"
)

// 値の検証の、1つの場合。want の nil は、受け付けることを表す。
type valueCase struct {
	name string
	raw  string
	want error
}

func checkValues(t *testing.T, tests []valueCase, parse func(raw string) (got string, err error)) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(tt.raw)
			if !errors.Is(err, tt.want) {
				t.Fatalf("エラーが、期待と違う: got %v, want %v", err, tt.want)
			}
			if tt.want == nil && got != tt.raw {
				t.Fatal("値を、受け取った通りに持っていない")
			}
		})
	}
}

// 識別名の、仕様の境界の値と、理由の順(AUTH-05)。
func TestNewHandle(t *testing.T) {
	checkValues(t, []valueCase{
		{"長さ 0", "", ErrHandleTooShort},
		{"長さ 2", "ab", ErrHandleTooShort},
		{"長さ 3", "abc", nil},
		{"長さ 20", strings.Repeat("a", 20), nil},
		{"長さ 21", strings.Repeat("a", 21), ErrHandleTooLong},
		{"数字だけ", "123", nil},
		{"「_」だけ", "___", nil},
		{"使える文字の両端", "az09_", nil},
		{"英大文字", "Abc", ErrHandleInvalidChar},
		{"「-」", "a-b", ErrHandleInvalidChar},
		{"空白", "a b", ErrHandleInvalidChar},
		{"後の改行", "abc\n", ErrHandleInvalidChar},
		{"ASCII でない文字", "あいう", ErrHandleInvalidChar},
		{"ASCII でない文字も、1文字と数える(長さ 2)", "あい", ErrHandleTooShort},
		{"ASCII でない文字も、1文字と数える(長さ 20)", strings.Repeat("あ", 20), ErrHandleInvalidChar},
		{"順序 短すぎる値の、使えない文字", "A", ErrHandleTooShort},
		{"順序 長すぎる値の、使えない文字", strings.Repeat("A", 21), ErrHandleTooLong},
	}, func(raw string) (string, error) {
		v, err := NewHandle(raw)
		return v.String(), err
	})
}

// 表示名の、仕様の境界の値と、理由の順(AUTH-06)。
func TestNewDisplayName(t *testing.T) {
	const emoji = "\U0001F600" // 基本多言語面の外の文字
	checkValues(t, []valueCase{
		{"長さ 0", "", ErrDisplayNameEmpty},
		{"長さ 1", "a", nil},
		{"長さ 50", strings.Repeat("あ", 50), nil},
		{"長さ 51", strings.Repeat("あ", 51), ErrDisplayNameTooLong},
		{"基本多言語面の外の文字 50 個", strings.Repeat(emoji, 50), nil},
		{"基本多言語面の外の文字 51 個", strings.Repeat(emoji, 51), ErrDisplayNameTooLong},
		{"U+000A", "a\nb", ErrDisplayNameInvalidChar},
		{"U+0009", "a\tb", ErrDisplayNameInvalidChar},
		{"U+0000", "a\x00b", ErrDisplayNameInvalidChar},
		{"U+007F", "a\u007fb", ErrDisplayNameInvalidChar},
		{"U+009F", "a\u009fb", ErrDisplayNameInvalidChar},
		{"正しくない文字の並び", "a\xff", ErrDisplayNameInvalidChar},
		{"空白だけ", "   ", ErrDisplayNameEmpty},
		{"U+3000 だけ", "\u3000", ErrDisplayNameEmpty},
		{"U+200B だけ", "\u200b", nil},
		{"前後の空白", " a ", nil},
		{"画面の記述として解釈されうる値", "<b>&amp;</b>", nil},
		{"順序 長すぎる値の、使えない文字", strings.Repeat("\n", 51), ErrDisplayNameTooLong},
		{"順序 長すぎる、空白だけの値", strings.Repeat(" ", 51), ErrDisplayNameTooLong},
		{"順序 使えない文字と、空白だけの値", " \n ", ErrDisplayNameInvalidChar},
	}, func(raw string) (string, error) {
		v, err := NewDisplayName(raw)
		return v.String(), err
	})
}

// 認証に用いる秘密の、仕様の境界の値(AUTH-07)。
func TestNewSecret(t *testing.T) {
	const emoji = "\U0001F600"
	checkValues(t, []valueCase{
		{"長さ 0", "", ErrSecretTooShort},
		{"長さ 14", strings.Repeat("a", 14), ErrSecretTooShort},
		{"長さ 15(同じ文字)", strings.Repeat("a", 15), nil},
		{"空白 15 個", strings.Repeat(" ", 15), nil},
		{"長さ 128", strings.Repeat("a", 128), nil},
		{"長さ 129", strings.Repeat("a", 129), ErrSecretTooLong},
		{"基本多言語面の外の文字 14 個", strings.Repeat(emoji, 14), ErrSecretTooShort},
		{"基本多言語面の外の文字 128 個", strings.Repeat(emoji, 128), nil},
		{"基本多言語面の外の文字 129 個", strings.Repeat(emoji, 129), ErrSecretTooLong},
		{"制御文字を含む", "\x00\n\t" + strings.Repeat("a", 12), nil},
		{"揃えずに持つ", "e\u0301\u00e9" + strings.Repeat("A", 12), nil},
	}, func(raw string) (string, error) {
		v, err := NewSecret(raw)
		return v.Reveal(), err
	})
}

// エラーの文面に、入力の値を含めない(CMN-04)。
func TestValueErrorsDoNotContainInput(t *testing.T) {
	const mark = "HIMITSU"
	long := strings.Repeat(mark, 40)
	_, contact := NewContact(mark)
	_, handleChar := NewHandle(mark)
	_, handleLong := NewHandle(long)
	_, nameChar := NewDisplayName(mark + "\n")
	_, nameLong := NewDisplayName(long)
	_, secretShort := NewSecret(mark)
	_, secretLong := NewSecret(long)
	_, token := ParseToken(mark)
	for i, err := range []error{contact, handleChar, handleLong, nameChar, nameLong, secretShort, secretLong, token} {
		if err == nil {
			t.Fatalf("%d 番目が、拒否されなかった", i)
		}
		if strings.Contains(strings.ToUpper(err.Error()), mark) {
			t.Errorf("エラーの文面が、入力の値を含む: %q", err.Error())
		}
	}
}

// 再現は、検証を、やり直さない。
func TestRestoreProfileValues(t *testing.T) {
	const stored = "X\n"
	if got := RestoreHandle(stored).String(); got != stored {
		t.Errorf("識別名が違う: %q", got)
	}
	if got := RestoreDisplayName(stored).String(); got != stored {
		t.Errorf("表示名が違う: %q", got)
	}
	if got := RestoreStoredSecret(stored).String(); got != stored {
		t.Errorf("保管する値が違う: %q", got)
	}
}
