package domain

import (
	"errors"
	"testing"
)

// BLK-07、BLK-11: 要求が指定した値のうち、空の値、正しくない UTF-8 の値、制御文字を含む値を、受け付けない。形は、確かめない。
func TestParseUserID(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		valid bool
	}{
		{"UUID の形", "0123abcd-4567-89ef-0123-456789abcdef", true},
		{"UUID の形でない", "user_a", true},
		{"ASCII でない文字", "利用者", true},
		{"空", "", false},
		{"U+0000", "user\x00a", false},
		{"U+0001", "\x01", false},
		{"改行", "user-a\n", false},
		{"U+007F", "user\x7fa", false},
		{"U+0085", "user\u0085a", false},
		{"正しくない UTF-8", "user\xffa", false},
		{"途中で終わる UTF-8", "user\xe3\x81", false},
		{"サロゲートを符号化した値", "\xed\xa0\x80", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseUserID(tt.raw)
			if tt.valid {
				if err != nil || string(got) != tt.raw {
					t.Fatalf("受け付けなかった: %q %v", got, err)
				}
				return
			}
			if !errors.Is(err, ErrUserIDInvalid) || got != "" {
				t.Fatalf("エラーが違う: %q %v", got, err)
			}
		})
	}
}
