package domain

import (
	"testing"
	"time"
)

// 申し込みと、ログイン状態は、期限より前である間だけ、有効である。期限ちょうどは、過ぎたものとする(AUTH-10、AUTH-24、AUTH-29、AUTH-50)。
func TestExpiredAt(t *testing.T) {
	expires := time.Date(2026, 12, 29, 10, 30, 0, 0, time.UTC)
	app := Application{ExpiresAt: expires}
	reset := ResetApplication{ExpiresAt: expires}
	change := ContactChange{ExpiresAt: expires}
	session := Session{ExpiresAt: expires}
	for _, tt := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"期限の直前", expires.Add(-time.Nanosecond), false},
		{"期限ちょうど", expires, true},
		{"期限の直後", expires.Add(time.Nanosecond), true},
		{"期限ちょうど(別の時刻の基準)", expires.In(time.FixedZone("JST", 9*60*60)), true},
	} {
		if got := app.ExpiredAt(tt.now); got != tt.want {
			t.Errorf("申し込み、%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got := reset.ExpiredAt(tt.now); got != tt.want {
			t.Errorf("再設定の申し込み、%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got := change.ExpiredAt(tt.now); got != tt.want {
			t.Errorf("連絡先の変更の申し込み、%s: got %v, want %v", tt.name, got, tt.want)
		}
		if got := session.ExpiredAt(tt.now); got != tt.want {
			t.Errorf("ログイン状態、%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
