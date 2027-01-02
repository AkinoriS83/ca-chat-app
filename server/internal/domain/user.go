package domain

import (
	"errors"
	"unicode"
	"unicode/utf8"
)

// ErrUserIDInvalid は、要求が指定した、利用者を識別する値が、読み取れない。文面に、入力の値を含めない(CMN-04)。
var ErrUserIDInvalid = errors.New("domain: 利用者を識別する値を、読み取れない")

// UserID は、利用者の識別子。不透明な文字列であり、形式を検証しない。
//
// 利用者が居るかどうかは、出力ポートが答える。ドメインは、知らない。
type UserID string

// ParseUserID は、要求が指定した値を、利用者の識別子として読む。空の値、正しくない UTF-8 の値、制御文字(一般カテゴリ Cc)を
// 含む値を、受け付けない。
//
// 要求が指定した値を、保管の読み書きに、そのまま渡す手順(BLK-07、BLK-11)が使う。保管先が、文字列として受け取れない値を渡すと、
// 処理の失敗になり、見つからない場合と、区別できてしまうためである。識別子の形は、保管先が決めるため、確かめない。
func ParseUserID(raw string) (UserID, error) {
	if raw == "" || !utf8.ValidString(raw) {
		return "", ErrUserIDInvalid
	}
	for _, r := range raw {
		if unicode.Is(unicode.Cc, r) {
			return "", ErrUserIDInvalid
		}
	}
	return UserID(raw), nil
}

// User は、利用者。
type User struct {
	ID          UserID
	Handle      Handle
	DisplayName DisplayName
}
