package domain

import (
	"errors"
	"testing"
)

func TestNewDirectPair_OrdersByID(t *testing.T) {
	const (
		a UserID = "00000000-0000-4000-8000-000000000001"
		b UserID = "00000000-0000-4000-8000-000000000003"
	)

	ab, err := NewDirectPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	ba, err := NewDirectPair(b, a)
	if err != nil {
		t.Fatal(err)
	}

	if ab != ba {
		t.Fatalf("どちらが相手を選んでも、同じ値になるはず: %v, %v", ab, ba)
	}
	if ab.Low() != a || ab.High() != b {
		t.Fatalf("識別子の昇順に並んでいない: low %q, high %q", ab.Low(), ab.High())
	}
}

func TestNewDirectPair_RejectsSelf(t *testing.T) {
	const a UserID = "00000000-0000-4000-8000-000000000001"
	if _, err := NewDirectPair(a, a); !errors.Is(err, ErrSelfConversation) {
		t.Fatalf("ErrSelfConversation を返さなかった: %v", err)
	}
}

// PF-16: 会話の識別子の形式。小文字の、UUID の正規の形だけを受け付ける(DD-08)。
func TestParseConversationID(t *testing.T) {
	valid := []string{
		"0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5b",
		"00000000-0000-0000-0000-000000000000",
		"ffffffff-ffff-1fff-ffff-ffffffffffff", // 版の桁は、確かめない
	}
	for _, raw := range valid {
		id, err := ParseConversationID(raw)
		if err != nil || string(id) != raw {
			t.Errorf("%q を受け付けなかった: %v", raw, err)
		}
	}
	invalid := []string{
		"",
		"0193A1B2-C3D4-4E5F-8A9B-0C1D2E3F4A5B",  // 大文字
		"0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5",   // 短い
		"0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5b0", // 長い
		"0193a1b2c3d44e5f8a9b0c1d2e3f4a5b",      // ハイフンがない
		"0193a1b2-c3d4-4e5f-8a9b_0c1d2e3f4a5b",  // 区切りが違う
		"0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5g",  // 16進数でない
		"0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a'b",  // 問い合わせの中で意味を持つ文字
		"{0193a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5}",
	}
	for _, raw := range invalid {
		if _, err := ParseConversationID(raw); !errors.Is(err, ErrInvalidConversationID) {
			t.Errorf("%q を拒否しなかった: %v", raw, err)
		}
	}
}
