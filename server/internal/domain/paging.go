package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// 1回に取得する件数である(仕様「分割しての取得」、CH-D2)。設定では、変えられない。
const (
	HistoryPageSize          = 50
	ConversationListPageSize = 30
)

// ErrInvalidPosition は、取得を始める位置の指定の、形式が正しくないことを示す。
var ErrInvalidPosition = errors.New("domain: invalid position")

// HistoryPosition は、履歴の取得を始める位置である。Before より小さい連番のメッセージを指す。
// ゼロ値は、最新のメッセージからを表す(連番は、1から始まる。ADR-010)。
//
// 中の値は、そのまま持つ(規則を通してしか作れない型には、しない)。規則は、要求の文字列の形にあり、
// 読んだ後の値は、どの値でも、取得の範囲を狭めるだけである。
type HistoryPosition struct {
	Before int64
}

// ParseHistoryPosition は、要求に添えられた指定を、位置にする。
// 受け付けるのは、[1-9][0-9]* の形で、符号付き64ビットの整数に収まる指定だけである。
func ParseHistoryPosition(designation string) (HistoryPosition, error) {
	if !isPositiveDecimal(designation) {
		return HistoryPosition{}, ErrInvalidPosition
	}
	n, err := strconv.ParseInt(designation, 10, 64)
	if err != nil {
		return HistoryPosition{}, ErrInvalidPosition
	}
	return HistoryPosition{Before: n}, nil
}

// HistoryAfterPosition は、履歴を、古い方から取得する位置である。After より大きい連番のメッセージを指す
// (切断からの復帰。DD-08)。ゼロ値は、最初のメッセージからを表す(履歴が空の会話から求める。DD-23)。
// HistoryPosition と、型を分けるのは、HistoryPosition のゼロ値が、「最新から」を表すためである。
// 中の値は、そのまま持つ(HistoryPosition と同じ)。
type HistoryAfterPosition struct {
	After int64
}

// ParseHistoryAfterPosition は、要求に添えられた指定を、位置にする。
// 受け付けるのは、0、または、[1-9][0-9]* の形で、符号付き64ビットの整数に収まる指定だけである。
func ParseHistoryAfterPosition(designation string) (HistoryAfterPosition, error) {
	if designation != "0" && !isPositiveDecimal(designation) {
		return HistoryAfterPosition{}, ErrInvalidPosition
	}
	n, err := strconv.ParseInt(designation, 10, 64)
	if err != nil {
		return HistoryAfterPosition{}, ErrInvalidPosition
	}
	return HistoryAfterPosition{After: n}, nil
}

// ConversationListPosition は、会話の一覧の取得を始める位置である。並び(最後のメッセージの日時が新しい順。
// 同じ日時の間は、会話の識別子の降順)の中で、この組より後ろを指す。ゼロ値(ID が空)は、先頭からを表す。
type ConversationListPosition struct {
	LastMessageAt time.Time
	ID            ConversationID
}

// maxPositionMicros は、一覧の位置の日時の上限(9999年の末)である。保管先の日時の型に、渡せない値を、
// 問い合わせに渡さないためである(渡すと、拒否ではなく、エラーになる)。
const maxPositionMicros = 253402300799999999

// ParseConversationListPosition は、要求に添えられた指定を、位置にする。
// 指定の形は、<協定世界時の起点からのマイクロ秒>_<会話の識別子> である(String が作る形)。
func ParseConversationListPosition(designation string) (ConversationListPosition, error) {
	microsText, idText, found := strings.Cut(designation, "_")
	if !found {
		return ConversationListPosition{}, ErrInvalidPosition
	}
	if microsText != "0" && !isPositiveDecimal(microsText) {
		return ConversationListPosition{}, ErrInvalidPosition
	}
	micros, err := strconv.ParseInt(microsText, 10, 64)
	if err != nil || micros > maxPositionMicros {
		return ConversationListPosition{}, ErrInvalidPosition
	}
	if !isLowerUUID(idText) {
		return ConversationListPosition{}, ErrInvalidPosition
	}
	return ConversationListPosition{LastMessageAt: time.UnixMicro(micros).UTC(), ID: ConversationID(idText)}, nil
}

// String は、位置を、応答で示す文字列にする。ParseConversationListPosition が、同じ位置として読める。
// 日時は、保管先の精度(マイクロ秒)を、落とさない(ADR-029)。
func (p ConversationListPosition) String() string {
	return strconv.FormatInt(p.LastMessageAt.UnixMicro(), 10) + "_" + string(p.ID)
}

// isPositiveDecimal は、s が、[1-9][0-9]* の形であるかを返す。
func isPositiveDecimal(s string) bool {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isLowerUUID は、s が、36文字で、ハイフンが 8-4-4-4-12 の位置にあり、ほかが、小文字の16進数であるかを返す。
// サーバーが作る形だけを、受け付ける。
func isLowerUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
