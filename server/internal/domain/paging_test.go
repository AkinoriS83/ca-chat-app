package domain

import (
	"errors"
	"testing"
	"time"
)

// CH-14: 履歴の位置の指定は、[1-9][0-9]* の形で、符号付き64ビットの整数に収まるものだけを受け付ける。
func TestParseHistoryPosition(t *testing.T) {
	valid := []struct {
		in   string
		want int64
	}{
		{"1", 1},
		{"51", 51},
		{"9223372036854775807", 9223372036854775807},
	}
	for _, tt := range valid {
		got, err := ParseHistoryPosition(tt.in)
		if err != nil || got.Before != tt.want {
			t.Fatalf("%q: got %+v, %v", tt.in, got, err)
		}
	}

	invalid := []string{
		"", "0", "00", "01", "-1", "+1", " 1", "1 ", "1.0", "1e3", "0x10",
		"9223372036854775808", "99999999999999999999",
		"1'", "1;", "1--", "1\n", "'; DROP TABLE messages; --", "１",
	}
	for _, in := range invalid {
		if got, err := ParseHistoryPosition(in); !errors.Is(err, ErrInvalidPosition) {
			t.Fatalf("%q を受け付けた: %+v, %v", in, got, err)
		}
	}
}

// RC-13: 古い方から取得する位置の指定は、0、または、[1-9][0-9]* の形で、符号付き64ビットの整数に収まるものだけを
// 受け付ける(DD-23)。
func TestParseHistoryAfterPosition(t *testing.T) {
	valid := []struct {
		in   string
		want int64
	}{
		{"0", 0},
		{"1", 1},
		{"50", 50},
		{"9223372036854775807", 9223372036854775807},
	}
	for _, tt := range valid {
		got, err := ParseHistoryAfterPosition(tt.in)
		if err != nil || got.After != tt.want {
			t.Fatalf("%q: got %+v, %v", tt.in, got, err)
		}
	}

	invalid := []string{
		"", "00", "01", "-0", "-1", "+1", " 1", "1 ", "1.0", "0.5", "1e3", "0x10",
		"9223372036854775808", "99999999999999999999",
		"1'", "1;", "1--", "1\n", "'; DROP TABLE messages; --", "１",
	}
	for _, in := range invalid {
		if got, err := ParseHistoryAfterPosition(in); !errors.Is(err, ErrInvalidPosition) {
			t.Fatalf("%q を受け付けた: %+v, %v", in, got, err)
		}
	}
}

const testConversationID = "0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f50"

// CH-05、CH-14: 一覧の位置は、String の結果を読むと、同じ位置になる。マイクロ秒の桁を、落とさない。
func TestConversationListPosition_RoundTrip(t *testing.T) {
	for _, at := range []time.Time{
		time.Date(2026, 11, 30, 12, 34, 56, 123456000, time.UTC),
		time.Date(2026, 11, 30, 12, 34, 56, 0, time.UTC),
		time.Date(2026, 11, 30, 12, 34, 56, 1000, time.UTC),
		time.Unix(0, 0).UTC(),
		time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC),
	} {
		p := ConversationListPosition{LastMessageAt: at, ID: testConversationID}
		got, err := ParseConversationListPosition(p.String())
		if err != nil {
			t.Fatalf("%s: 読めない: %v", p.String(), err)
		}
		if !got.LastMessageAt.Equal(at) || got.LastMessageAt.Location() != time.UTC || got.ID != p.ID {
			t.Fatalf("同じ位置にならない: got %+v, want %+v", got, p)
		}
	}

	p := ConversationListPosition{LastMessageAt: time.Date(2026, 11, 30, 12, 34, 5, 123456000, time.UTC), ID: testConversationID}
	if got, want := p.String(), "1796042045123456_"+testConversationID; got != want {
		t.Fatalf("文字列が違う: got %s, want %s", got, want)
	}
}

// CH-14: 一覧の位置の指定のうち、形式に合わないもの。
func TestParseConversationListPosition_Invalid(t *testing.T) {
	invalid := []string{
		"",
		"_",
		"1796042045123456",
		"1796042045123456_",
		"_" + testConversationID,
		"01_" + testConversationID,
		"-1_" + testConversationID,
		"+1_" + testConversationID,
		"1.5_" + testConversationID,
		" 1_" + testConversationID,
		"253402300800000000_" + testConversationID, // 10000年
		"9223372036854775808_" + testConversationID,
		"1_" + "0B6F5C1E-3A52-4D0E-9A0E-5F1C2D3E4F50", // 大文字
		"1_" + "0b6f5c1e3a524d0e9a0e5f1c2d3e4f50",     // ハイフンがない
		"1_" + "0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f5",  // 短い
		"1_" + testConversationID + "0",
		"1_" + testConversationID + "_",
		"1_" + testConversationID + " ",
		"1_" + testConversationID + "\n",
		"1_" + "0b6f5c1e-3a52-4d0e-9a0e-5f1c2d3e4f5g",
		"1_" + "0b6f5c1e-3a52-4d0e-9a0e'5f1c2d3e4f50",
		"1_'; DROP TABLE conversations; --",
		"1;_" + testConversationID,
		"1--_" + testConversationID,
	}
	for _, in := range invalid {
		if got, err := ParseConversationListPosition(in); !errors.Is(err, ErrInvalidPosition) {
			t.Fatalf("%q を受け付けた: %+v, %v", in, got, err)
		}
	}

	// 0 と、9999年の末は、受け付ける。
	for _, in := range []string{"0_" + testConversationID, "253402300799999999_" + testConversationID} {
		if _, err := ParseConversationListPosition(in); err != nil {
			t.Fatalf("%q を受け付けなかった: %v", in, err)
		}
	}
}
