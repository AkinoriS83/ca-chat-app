package domain

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// 本文の検証の、拒否の理由(MSG-01〜04)。文面に、本文を含めない(CMN-04)。
var (
	ErrBodyInvalidChar = errors.New("domain: 本文が、使えない文字を含む")
	ErrBodyTooLong     = errors.New("domain: 本文が、長さの上限を超える")
	ErrBodyEmpty       = errors.New("domain: 本文が、空である")
)

// MaxBodyLength は、本文の長さの上限。Unicode のスカラー値の数で数える(MSG-02)。
const MaxBodyLength = 2000

// Body は、検証を通った本文。受け取った通りに持つ(揃えない)。
type Body struct {
	text string
}

// NewBody は、本文を、受け取った通りに検証する。
//
// 複数の理由に当たる本文は、仕様の表の順(MSG-01、MSG-02、MSG-03、MSG-04)で判定し、最初に当たった理由で拒否する。
func NewBody(raw string) (Body, error) {
	// MSG-01: Unicode のスカラー値の列として、正しくない。
	if !utf8.ValidString(raw) {
		return Body{}, ErrBodyInvalidChar
	}
	// MSG-02: 長さが、上限を超える。
	if utf8.RuneCountInString(raw) > MaxBodyLength {
		return Body{}, ErrBodyTooLong
	}
	blank := true
	for _, r := range raw {
		// MSG-03: 改行と、水平タブを除く、制御文字(一般カテゴリ Cc)。
		if r != '\n' && r != '\t' && unicode.Is(unicode.Cc, r) {
			return Body{}, ErrBodyInvalidChar
		}
		if !unicode.Is(unicode.White_Space, r) {
			blank = false
		}
	}
	// MSG-04: 長さが 0 である。または、White_Space の性質を持つ文字だけからなる。
	if blank {
		return Body{}, ErrBodyEmpty
	}
	return Body{text: raw}, nil
}

// RestoreBody は、保管した値から、本文を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。規則を改めた後も、保管済みのメッセージを、読めるようにするためである。
func RestoreBody(stored string) Body { return Body{text: stored} }

// String は、本文を、文字列で返す。
func (b Body) String() string { return b.text }
