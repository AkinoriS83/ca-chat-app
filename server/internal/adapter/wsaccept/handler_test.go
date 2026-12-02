package wsaccept

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHeaderHasToken(t *testing.T) {
	tests := []struct {
		values []string
		want   bool
	}{
		{nil, false},
		{[]string{"websocket"}, true},
		{[]string{"WebSocket"}, true},
		{[]string{"h2c, websocket"}, true},
		{[]string{"h2c", " websocket "}, true},
		{[]string{"websockets"}, false},
		{[]string{""}, false},
	}
	for _, tt := range tests {
		header := http.Header{}
		for _, v := range tt.values {
			header.Add("Upgrade", v)
		}
		if got := headerHasToken(header, "Upgrade", "websocket"); got != tt.want {
			t.Errorf("headerHasToken(%q) = %v, want %v", tt.values, got, tt.want)
		}
	}
}

func TestWriteError_HasOnlyCode(t *testing.T) {
	rec := httptest.NewRecorder()

	writeError(rec, http.StatusUnauthorized, "unauthenticated")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("状態が違う: %d", rec.Code)
	}
	if got := rec.Body.String(); got != `{"code":"unauthenticated"}` {
		t.Fatalf("本文が違う: %s", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type が違う: %s", got)
	}
}

func TestNewHandler_RejectsInvalidAppOrigin(t *testing.T) {
	for _, origin := range []string{"", "localhost:5173", "://"} {
		if _, err := NewHandler(nil, origin, KeepaliveInterval, nil); err == nil {
			t.Errorf("正しくないオリジン(%q)を受け付けた", origin)
		}
	}
}

// ADR-034: 定期の知らせの間隔を、値に固定する。クライアントが、途絶えたと判定する時間
// (client/src/adapter/webSocketRealtime.ts の SILENCE_LIMIT_MS。25秒)と、組になる値である。
// 判定する時間は、間隔の2倍より長くする(ADR-034)。値を変えるときは、通信の形式の説明と、クライアントの値を、
// 併せて確かめる。
func TestKeepaliveInterval_IsFixed(t *testing.T) {
	if KeepaliveInterval != 10*time.Second {
		t.Fatalf("定期の知らせの間隔が違う: %v", KeepaliveInterval)
	}
	const silenceLimit = 25 * time.Second // クライアントの値
	if 2*KeepaliveInterval >= silenceLimit {
		t.Fatalf("間隔の2倍が、クライアントが途絶えたと判定する時間以上である: %v", KeepaliveInterval)
	}
}

func TestNewHandler_RejectsInvalidKeepaliveInterval(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		if _, err := NewHandler(nil, "http://localhost:5173", interval, nil); err == nil {
			t.Errorf("正しくない間隔(%v)を受け付けた", interval)
		}
	}
	if _, err := NewHandler(nil, "http://localhost:5173", time.Millisecond, nil); err != nil {
		t.Errorf("正しい間隔を拒否した: %v", err)
	}
}
