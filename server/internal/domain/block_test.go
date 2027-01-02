package domain

import (
	"errors"
	"testing"
	"time"
)

// CNV-08、PRES-04: 識別名は、相手が、ブロックしていない場合に、プレゼンスは、どちらも、ブロックしていない場合に、示す。
func TestBlockDirection(t *testing.T) {
	tests := []struct {
		name                                string
		direction                           BlockDirection
		related, showsHandle, showsPresence bool
	}{
		{"どちらも、ブロックしていない(ゼロ値)", BlockDirection{}, false, true, true},
		{"見る側が、ブロックしている", BlockDirection{Blocking: true}, true, true, false},
		{"相手が、ブロックしている", BlockDirection{BlockedBy: true}, true, false, false},
		{"双方が、ブロックしている", BlockDirection{Blocking: true, BlockedBy: true}, true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.direction.Related(); got != tt.related {
				t.Errorf("ブロックの関係: got %v, want %v", got, tt.related)
			}
			if got := tt.direction.ShowsHandle(); got != tt.showsHandle {
				t.Errorf("識別名を示すか: got %v, want %v", got, tt.showsHandle)
			}
			if got := tt.direction.ShowsPresence(); got != tt.showsPresence {
				t.Errorf("プレゼンスを示すか: got %v, want %v", got, tt.showsPresence)
			}
		})
	}
}

// 続きの位置の形式(BLK-11)。1〜16桁の数字と、相手を識別する値を、区切りでつないだ値だけを、受け付ける。
func TestParseBlockListPosition(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		micros  int64
		partner UserID
		valid   bool
	}{
		{"1桁", "0_user-a", 0, "user-a", true},
		{"16桁", "9999999999999999_user-a", 9999999999999999, "user-a", true},
		{"相手を識別する値が、区切りと同じ文字を含む", "1_user_a", 1, "user_a", true},
		{"0桁", "_user-a", 0, "", false},
		{"17桁", "10000000000000000_user-a", 0, "", false},
		{"数字でない", "12a_user-a", 0, "", false},
		{"負の値", "-1_user-a", 0, "", false},
		{"空", "", 0, "", false},
		{"区切りがない", "1", 0, "", false},
		{"相手を識別する値がない", "1_", 0, "", false},
		{"相手を識別する値が、制御文字を含む", "1_user\x00a", 0, "", false},
		{"相手を識別する値が、正しくない UTF-8", "1_user\xffa", 0, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseBlockListPosition(tt.raw)
			if !tt.valid {
				if !errors.Is(err, ErrBlockListPositionInvalid) {
					t.Fatalf("エラーが違う: %v", err)
				}
				return
			}
			want := BlockListPosition{Partner: tt.partner, BlockedAt: time.UnixMicro(tt.micros).UTC()}
			if err != nil || got != want {
				t.Fatalf("got (%+v, %v), want %+v", got, err, want)
			}
		})
	}
}

// 相手の位置を書き出した文字列から、同じ位置を読める(BLK-10)。日時は、マイクロ秒まで、保つ。
func TestBlockListPositionRoundTrip(t *testing.T) {
	blocked := BlockedPartner{Partner: "user-a", BlockedAt: time.Date(2026, 12, 31, 12, 34, 56, 123456000, time.UTC)}
	raw := blocked.Position().String()
	if want := "1798720496123456_user-a"; raw != want {
		t.Fatalf("書き出した値が違う: got %q, want %q", raw, want)
	}
	got, err := ParseBlockListPosition(raw)
	if err != nil || got != blocked.Position() {
		t.Fatalf("読み直した位置が違う: %+v %v", got, err)
	}
}
