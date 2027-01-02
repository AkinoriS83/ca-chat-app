package domain

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrBlockListPositionInvalid は、ブロックしている相手の一覧の、続きの位置の形式が、正しくない(BLK-11)。
// 文面に、入力の値を含めない(CMN-04)。
var ErrBlockListPositionInvalid = errors.New("domain: ブロックしている相手の一覧の、続きの位置の形式が、正しくない")

// BlockDirection は、2人の間の、ブロックの向き。見る側の利用者から見た値である。ゼロ値は、どちらも、ブロックしていない。
type BlockDirection struct {
	// Blocking は、見る側が、相手をブロックしていることを示す。
	Blocking bool
	// BlockedBy は、相手が、見る側をブロックしていることを示す。
	BlockedBy bool
}

// Related は、2人が、ブロックの関係にある(一方、または、双方が、ブロックしている)かを返す。
func (d BlockDirection) Related() bool { return d.Blocking || d.BlockedBy }

// ShowsHandle は、相手の識別名を、見る側に示すかを返す(CNV-08)。相手が、ブロックしていない場合に、示す。
func (d BlockDirection) ShowsHandle() bool { return !d.BlockedBy }

// ShowsPresence は、相手のプレゼンスを、見る側に示し、届けるかを返す(PRES-04)。ブロックの関係にない場合に、示す。
func (d BlockDirection) ShowsPresence() bool { return !d.Related() }

// BlockedPartner は、ブロックしている相手と、ブロックした時点(BLK-10)。
type BlockedPartner struct {
	Partner   UserID
	BlockedAt time.Time
}

// Position は、一覧の並びの中の、この相手の位置を返す。
func (b BlockedPartner) Position() BlockListPosition {
	return BlockListPosition(b)
}

// BlockListPosition は、ブロックしている相手の一覧の並びの中の、位置(BLK-10)。並びの鍵の組であり、資源を指さない。
//
// 当たる相手が、居るかどうかを、問わない。文字列の形は、<BlockedAt の、Unix 時刻のマイクロ秒>_<相手を識別する値> である。
type BlockListPosition struct {
	Partner   UserID
	BlockedAt time.Time
}

// ParseBlockListPosition は、形式を検証する。String が返す形の値を、受け付ける。
func ParseBlockListPosition(raw string) (BlockListPosition, error) {
	digits, rawPartner, found := strings.Cut(raw, "_")
	if !found {
		return BlockListPosition{}, ErrBlockListPositionInvalid
	}
	at, ok := parsePositionTime(digits)
	if !ok {
		return BlockListPosition{}, ErrBlockListPositionInvalid
	}
	partner, err := ParseUserID(rawPartner)
	if err != nil {
		return BlockListPosition{}, ErrBlockListPositionInvalid
	}
	return BlockListPosition{Partner: partner, BlockedAt: at}, nil
}

// String は、続きの位置を、端末に渡す文字列で返す。
func (p BlockListPosition) String() string {
	return strconv.FormatInt(p.BlockedAt.UnixMicro(), 10) + "_" + string(p.Partner)
}
