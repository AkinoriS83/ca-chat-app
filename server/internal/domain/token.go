package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// ErrTokenInvalid は、資格の形式が、正しくない。文面に、入力の値を含めない(CMN-04)。
var ErrTokenInvalid = errors.New("domain: 資格の形式が、正しくない")

// tokenBytes は、資格を作る乱数の、バイトの数(256ビット)。
const tokenBytes = 32

// Token は、資格(ログイン状態を示すもの、確認のためのもの、再設定のためのもの、または、変更のためのもの)。推測できない値である。保管しない。
//
// 小文字の16進の、64文字で表す。値を読む手段は、Reveal だけである。書式の指定では、値を出さない(CMN-04)。
// ただし、公開しない項目に入れた構造体を、書式に渡すと、fmt は、Format を呼べず、値が出る。項目に、入れない。
type Token struct {
	value string
}

// TokenHash は、資格から計算した値(SHA-256)。保管と、引くことには、この値だけを使う。
type TokenHash [sha256.Size]byte

// NewToken は、random から読んだ、256ビットの乱数で、資格を作る。random は、暗号に使える乱数の、読み取り元である。
func NewToken(random io.Reader) (Token, error) {
	var buf [tokenBytes]byte
	if _, err := io.ReadFull(random, buf[:]); err != nil {
		return Token{}, fmt.Errorf("domain: 資格のための乱数を、読めなかった: %w", err)
	}
	return Token{value: hex.EncodeToString(buf[:])}, nil
}

// ParseToken は、形式を検証する。大文字は、受け付けない。同じ資格が、表記の違いで、別のものにならないようにするためである。
func ParseToken(raw string) (Token, error) {
	if len(raw) != hex.EncodedLen(tokenBytes) {
		return Token{}, ErrTokenInvalid
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return Token{}, ErrTokenInvalid
		}
	}
	return Token{value: raw}, nil
}

// Hash は、資格から計算した値を返す。
func (t Token) Hash() TokenHash { return sha256.Sum256([]byte(t.value)) }

// Reveal は、資格を、文字列で返す。利用者と、訪問者に渡す時にだけ使う。
func (t Token) Reveal() string { return t.value }

// Format は、どの書式の指定でも、値を出さない。
func (t Token) Format(f fmt.State, _ rune) { redact(f) }
