package domain

import (
	"errors"
	"strconv"
)

// ErrPositionInvalid は、順序の形式が、正しくない(MSG-17)。文面に、入力の値を含めない(CMN-04)。
var ErrPositionInvalid = errors.New("domain: 順序の形式が、正しくない")

// Position は、会話の中の順序。会話ごとの、1 から始まる連番である(MSG-07)。
//
// 割り当ての規則は、出力ポートが、保管の操作の約束として定める。
type Position int64

// ParsePosition は、形式を検証する。数字(0〜9)だけからなる、1 以上の値を、受け付ける。
func ParsePosition(raw string) (Position, error) {
	if raw == "" {
		return 0, ErrPositionInvalid
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, ErrPositionInvalid
		}
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, ErrPositionInvalid
	}
	return Position(n), nil
}
