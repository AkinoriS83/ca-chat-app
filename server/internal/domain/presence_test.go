package domain

import "testing"

// PRES-01: 数える接続が、1つ以上ある間、オンラインとし、ない間、オフラインとする。
func TestPresenceOf(t *testing.T) {
	for counted, want := range map[int]Presence{0: Offline, 1: Online, 2: Online} {
		if got := PresenceOf(counted); got != want {
			t.Errorf("数える接続が %d: got %d, want %d", counted, got, want)
		}
	}
}

// ゼロ値は、オンラインでも、オフラインでもない。詰め忘れた値を、どちらかとして扱わないためである。
func TestPresenceZeroValue(t *testing.T) {
	var zero Presence
	if zero == Online || zero == Offline || Online == Offline {
		t.Error("プレゼンスの値を、区別できない")
	}
}
