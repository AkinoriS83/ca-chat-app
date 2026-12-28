package domain

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// 表示名の検証の、拒否の理由(AUTH-06)。文面に、入力の値を含めない(CMN-04)。
var (
	ErrDisplayNameTooLong     = errors.New("domain: 表示名が、長すぎる")
	ErrDisplayNameInvalidChar = errors.New("domain: 表示名が、使えない文字を含む")
	ErrDisplayNameEmpty       = errors.New("domain: 表示名が、空である")
)

// maxDisplayNameLength は、表示名の長さの上限。Unicode のスカラー値の数で数える(AUTH-06)。
const maxDisplayNameLength = 50

// DisplayName は、検証を通った表示名。受け取った通りに持つ(揃えない)。
type DisplayName struct {
	value string
}

// NewDisplayName は、表示名を、受け取った通りに検証する。
//
// 複数の理由に当たる値は、仕様の順(長すぎる、使えない文字がある、空である)で判定し、最初に当たった理由で拒否する。
func NewDisplayName(raw string) (DisplayName, error) {
	if utf8.RuneCountInString(raw) > maxDisplayNameLength {
		return DisplayName{}, ErrDisplayNameTooLong
	}
	// スカラー値の列として正しくない値は、要求の読み取りで拒否される(CMN-10)。届いた場合は、使えない文字として扱う。
	if !utf8.ValidString(raw) {
		return DisplayName{}, ErrDisplayNameInvalidChar
	}
	blank := true
	for _, r := range raw {
		// 制御文字(一般カテゴリ Cc)。改行と、水平タブも、使えない。
		if unicode.Is(unicode.Cc, r) {
			return DisplayName{}, ErrDisplayNameInvalidChar
		}
		if !unicode.Is(unicode.White_Space, r) {
			blank = false
		}
	}
	// 長さが 0 である。または、White_Space の性質を持つ文字だけからなる。
	if blank {
		return DisplayName{}, ErrDisplayNameEmpty
	}
	return DisplayName{value: raw}, nil
}

// RestoreDisplayName は、保管した値から、表示名を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。
func RestoreDisplayName(stored string) DisplayName { return DisplayName{value: stored} }

// String は、表示名を、文字列で返す。
func (n DisplayName) String() string { return n.value }
