package domain

import (
	"testing"
	"time"
)

// PS-03: 猶予の直前までは、数える。猶予ちょうどの時刻からは、数えない。
func TestCountsAfterEnd(t *testing.T) {
	endedAt := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"終わった時刻", endedAt, true},
		{"猶予の直前", endedAt.Add(PresenceGrace - time.Microsecond), true},
		{"猶予ちょうど", endedAt.Add(PresenceGrace), false},
		{"猶予の後", endedAt.Add(PresenceGrace + time.Microsecond), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CountsAfterEnd(endedAt, tt.now); got != tt.want {
				t.Fatalf("CountsAfterEnd = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPresenceGrace(t *testing.T) {
	if PresenceGrace != 60*time.Second {
		t.Fatalf("猶予が違う: %v", PresenceGrace)
	}
}

// ADR-010、D-3: 会話の最初のメッセージは、連番が1のものである。
func TestMessage_First(t *testing.T) {
	if !(Message{Seq: 1}).First() {
		t.Fatal("連番が1のメッセージが、最初のメッセージでない")
	}
	if (Message{Seq: 2}).First() {
		t.Fatal("連番が2のメッセージが、最初のメッセージである")
	}
}
