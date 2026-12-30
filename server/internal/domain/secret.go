package domain

import (
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// 認証に用いる秘密の検証の、拒否の理由(AUTH-07)。文面に、入力の値を含めない(CMN-04)。
var (
	ErrSecretTooShort = errors.New("domain: 認証に用いる秘密が、短すぎる")
	ErrSecretTooLong  = errors.New("domain: 認証に用いる秘密が、長すぎる")
)

// 認証に用いる秘密の長さの範囲。Unicode のスカラー値の数で数える(AUTH-07)。
const (
	minSecretLength = 15
	maxSecretLength = 128
)

// Secret は、検証を通った、認証に用いる秘密。受け取った通りに持つ(揃えない)。保管しない。
//
// 値を読む手段は、Reveal だけである。書式の指定では、値を出さない(CMN-04)。
// ただし、公開しない項目に入れた構造体を、書式に渡すと、fmt は、Format を呼べず、値が出る。項目に、入れない。
type Secret struct {
	value string
}

// NewSecret は、認証に用いる秘密の、長さを検証する。文字の種類は、問わない。
func NewSecret(raw string) (Secret, error) {
	length := utf8.RuneCountInString(raw)
	if length < minSecretLength {
		return Secret{}, ErrSecretTooShort
	}
	if length > maxSecretLength {
		return Secret{}, ErrSecretTooLong
	}
	return Secret{value: raw}, nil
}

// Reveal は、受け取った通りの値を返す。保管する値の計算と、保管した値との照合にだけ使う。
func (s Secret) Reveal() string { return s.value }

// Format は、どの書式の指定でも、値を出さない。
func (s Secret) Format(f fmt.State, _ rune) { redact(f) }

// StoredSecret は、認証に用いる秘密の、保管する値(計算した値の文字列)。中身を、解釈しない。
//
// ゼロ値は、保管する値がないことを表す。作るのは、秘密を計算するアダプターと、保管からの再現だけである。
type StoredSecret struct {
	value string
}

// RestoreStoredSecret は、文字列から、保管する値を作る。中身を、確かめない。
func RestoreStoredSecret(stored string) StoredSecret { return StoredSecret{value: stored} }

// String は、保管する値を、文字列で返す。記録と、エラーの文面に、含めない(CMN-04)。
func (s StoredSecret) String() string { return s.value }

// redact は、値の代わりに、伏せたことを示す文字を書く。
func redact(f fmt.State) { _, _ = io.WriteString(f, "(伏せた値)") }
