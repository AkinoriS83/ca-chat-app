package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrListPositionInvalid は、続きの位置の形式が、正しくない(CNV-11)。文面に、入力の値を含めない(CMN-04)。
var ErrListPositionInvalid = errors.New("domain: 続きの位置の形式が、正しくない")

// maxListPositionDigits は、続きの位置の、日時を表す数字の、桁数の上限。保管先が扱える日時の範囲に、収める。
const maxListPositionDigits = 16

// ListPosition は、会話の一覧の並びの中の、位置(CNV-08)。並びの鍵の組であり、資源を指さない。
//
// 当たる会話が、あるかどうかを、問わない。文字列の形は、<LastSentAt の、Unix 時刻のマイクロ秒>_<会話の識別子> である。
type ListPosition struct {
	LastSentAt time.Time
	ID         ConversationID
}

// ParseListPosition は、形式を検証する。String が返す形の値を、受け付ける。
func ParseListPosition(raw string) (ListPosition, error) {
	digits, rawID, found := strings.Cut(raw, "_")
	if !found {
		return ListPosition{}, ErrListPositionInvalid
	}
	at, ok := parsePositionTime(digits)
	if !ok {
		return ListPosition{}, ErrListPositionInvalid
	}
	id, err := ParseConversationID(rawID)
	if err != nil {
		return ListPosition{}, ErrListPositionInvalid
	}
	return ListPosition{LastSentAt: at, ID: id}, nil
}

// String は、続きの位置を、端末に渡す文字列で返す。
func (p ListPosition) String() string {
	return strconv.FormatInt(p.LastSentAt.UnixMicro(), 10) + "_" + p.ID.String()
}

// parsePositionTime は、続きの位置の、日時の部分(Unix 時刻のマイクロ秒)を読む。1桁から、上限の桁数までの、数字だけを、受け付ける。
func parsePositionTime(digits string) (at time.Time, ok bool) {
	if digits == "" || len(digits) > maxListPositionDigits {
		return time.Time{}, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return time.Time{}, false
		}
	}
	micros, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.UnixMicro(micros).UTC(), true
}
