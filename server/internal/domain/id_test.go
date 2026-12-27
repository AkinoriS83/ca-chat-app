package domain

import (
	"errors"
	"testing"
)

// 会話の識別子と、送信の識別子の形式。どちらも、UUID の文字列の形である。
func TestParseIDs(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		valid bool
	}{
		{"小文字の16進と、ハイフンの、36文字", "0123abcd-4567-89ef-0123-456789abcdef", true},
		{"版と変種の桁は、確かめない", "00000000-0000-0000-0000-000000000000", true},
		{"空", "", false},
		{"大文字", "0123ABCD-4567-89ef-0123-456789abcdef", false},
		{"16進でない文字", "0123abcg-4567-89ef-0123-456789abcdef", false},
		{"35文字", "0123abcd-4567-89ef-0123-456789abcde", false},
		{"37文字", "0123abcd-4567-89ef-0123-456789abcdef0", false},
		{"ハイフンがない(32文字)", "0123abcd456789ef0123456789abcdef", false},
		{"ハイフンの位置が違う", "0123abcd4-567-89ef-0123-456789abcdef", false},
		{"ハイフンの位置に、16進の文字", "0123abcd04567-89ef-0123-456789abcdef", false},
		{"波括弧で囲んだ形", "{123abcd-4567-89ef-0123-456789abcde}", false},
		{"前後の空白", " 123abcd-4567-89ef-0123-456789abcde ", false},
		{"36バイトの、ASCII でない文字", "あ123abcd-4567-89ef-0123-456789abc", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conv, err := ParseConversationID(tt.raw)
			if tt.valid {
				if err != nil || conv.String() != tt.raw {
					t.Fatalf("会話の識別子を、受け付けなかった: %v", err)
				}
			} else if !errors.Is(err, ErrConversationIDInvalid) {
				t.Fatalf("会話の識別子の、エラーが違う: %v", err)
			}

			send, err := ParseSendID(tt.raw)
			if tt.valid {
				if err != nil || send.String() != tt.raw {
					t.Fatalf("送信の識別子を、受け付けなかった: %v", err)
				}
			} else if !errors.Is(err, ErrSendIDInvalid) {
				t.Fatalf("送信の識別子の、エラーが違う: %v", err)
			}
		})
	}
}

// 再現は、検証を、やり直さない。
func TestRestoreConversationID(t *testing.T) {
	const stored = "0123abcd-4567-89ef-0123-456789abcdef"
	if got := RestoreConversationID(stored).String(); got != stored {
		t.Fatalf("got %q, want %q", got, stored)
	}
}
