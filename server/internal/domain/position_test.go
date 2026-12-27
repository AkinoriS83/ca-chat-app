package domain

import (
	"errors"
	"testing"
)

// 順序の形式(MSG-17)。数字だけからなる、1 以上の値を、受け付ける。
func TestParsePosition(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		want  Position
		valid bool
	}{
		{"1", "1", 1, true},
		{"50", "50", 50, true},
		{"先頭の 0 は、数字だけからなる", "007", 7, true},
		{"最大の値", "9223372036854775807", 9223372036854775807, true},
		{"最大の値の次", "9223372036854775808", 0, false},
		{"0", "0", 0, false},
		{"空", "", 0, false},
		{"負の値", "-1", 0, false},
		{"符号", "+1", 0, false},
		{"小数", "1.0", 0, false},
		{"前後の空白", " 1", 0, false},
		{"16進", "0x1", 0, false},
		{"全角の数字", "１", 0, false},
		{"識別子の形", "0123abcd-4567-89ef-0123-456789abcdef", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePosition(tt.raw)
			if tt.valid {
				if err != nil || got != tt.want {
					t.Fatalf("got (%d, %v), want %d", got, err, tt.want)
				}
			} else if !errors.Is(err, ErrPositionInvalid) {
				t.Fatalf("エラーが違う: %v", err)
			}
		})
	}
}
