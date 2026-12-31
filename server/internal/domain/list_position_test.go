package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const listPositionID = "0123abcd-4567-89ef-0123-456789abcdef"

// 続きの位置の形式(CNV-11)。1〜16桁の数字と、会話の識別子を、区切りでつないだ値だけを、受け付ける。
func TestParseListPosition(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		micros int64
		valid  bool
	}{
		{"1桁", "0_" + listPositionID, 0, true},
		{"16桁", "9999999999999999_" + listPositionID, 9999999999999999, true},
		{"先頭の 0 は、数字である", "007_" + listPositionID, 7, true},
		{"0桁", "_" + listPositionID, 0, false},
		{"17桁", "10000000000000000_" + listPositionID, 0, false},
		{"17桁(先頭が 0)", "00000000000000001_" + listPositionID, 0, false},
		{"数字でない", "12a_" + listPositionID, 0, false},
		{"負の値", "-1_" + listPositionID, 0, false},
		{"符号", "+1_" + listPositionID, 0, false},
		{"全角の数字", "１_" + listPositionID, 0, false},
		{"前の空白", " 1_" + listPositionID, 0, false},
		{"空", "", 0, false},
		{"区切りがない(数字だけ)", "1", 0, false},
		{"区切りがない(識別子だけ)", listPositionID, 0, false},
		{"区切りが違う", "1-" + listPositionID, 0, false},
		{"識別子がない", "1_", 0, false},
		{"識別子の形式が正しくない", "1_" + strings.ToUpper(listPositionID), 0, false},
		{"識別子の後に、続きがある", "1_" + listPositionID + "_1", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseListPosition(tt.raw)
			if !tt.valid {
				if !errors.Is(err, ErrListPositionInvalid) {
					t.Fatalf("エラーが違う: %v", err)
				}
				return
			}
			want := ListPosition{LastSentAt: time.UnixMicro(tt.micros).UTC(), ID: RestoreConversationID(listPositionID)}
			if err != nil || got != want {
				t.Fatalf("got (%+v, %v), want %+v", got, err, want)
			}
		})
	}
}

// 会話の位置を書き出した文字列から、同じ位置を読める(CNV-08)。日時は、マイクロ秒まで、保つ。
func TestListPositionRoundTrip(t *testing.T) {
	listed := ListedConversation{
		Conversation: Conversation{ID: RestoreConversationID(listPositionID)},
		LastSentAt:   time.Date(2026, 12, 31, 12, 34, 56, 123456000, time.UTC),
	}
	raw := listed.Position().String()
	if want := "1798720496123456_" + listPositionID; raw != want {
		t.Fatalf("書き出した値が違う: got %q, want %q", raw, want)
	}
	got, err := ParseListPosition(raw)
	if err != nil || got != listed.Position() {
		t.Fatalf("読み直した位置が違う: %+v %v", got, err)
	}
}
