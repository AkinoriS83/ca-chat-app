package domain

import (
	"errors"
	"unicode/utf8"
)

// 識別名の検証の、拒否の理由(AUTH-05)。文面に、入力の値を含めない(CMN-04)。
var (
	ErrHandleTooShort    = errors.New("domain: 識別名が、短すぎる")
	ErrHandleTooLong     = errors.New("domain: 識別名が、長すぎる")
	ErrHandleInvalidChar = errors.New("domain: 識別名が、使えない文字を含む")
)

// 識別名の長さの範囲。Unicode のスカラー値の数で数える(AUTH-05)。
const (
	minHandleLength = 3
	maxHandleLength = 20
)

// Handle は、検証を通った識別名。受け取った通りに持つ(揃えない)。
type Handle struct {
	value string
}

// NewHandle は、識別名を、受け取った通りに検証する。
//
// 複数の理由に当たる値は、仕様の順(短すぎる、長すぎる、使えない文字がある)で判定し、最初に当たった理由で拒否する。
func NewHandle(raw string) (Handle, error) {
	length := utf8.RuneCountInString(raw)
	if length < minHandleLength {
		return Handle{}, ErrHandleTooShort
	}
	if length > maxHandleLength {
		return Handle{}, ErrHandleTooLong
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; !isLowerOrDigit(c) && c != '_' {
			return Handle{}, ErrHandleInvalidChar
		}
	}
	return Handle{value: raw}, nil
}

// RestoreHandle は、保管した値から、識別名を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。
func RestoreHandle(stored string) Handle { return Handle{value: stored} }

// String は、識別名を、文字列で返す。
func (h Handle) String() string { return h.value }
