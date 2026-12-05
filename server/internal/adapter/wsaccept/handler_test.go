package wsaccept

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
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
		if _, err := NewHandler(nil, origin, DefaultTimings(), nil); err == nil {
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

func TestNewHandler_RejectsInvalidTimings(t *testing.T) {
	for _, change := range []func(*Timings){
		func(t *Timings) { t.Keepalive = 0 },
		func(t *Timings) { t.Keepalive = -time.Second },
		func(t *Timings) { t.Ping = 0 },
		func(t *Timings) { t.PongWait = 0 },
	} {
		timings := DefaultTimings()
		change(&timings)
		if _, err := NewHandler(nil, "http://localhost:5173", timings, nil); err == nil {
			t.Errorf("正しくない時間(%+v)を受け付けた", timings)
		}
	}
	if _, err := NewHandler(nil, "http://localhost:5173", Timings{Keepalive: time.Millisecond, Ping: time.Millisecond, PongWait: time.Millisecond}, nil); err != nil {
		t.Errorf("正しい時間を拒否した: %v", err)
	}
}

// ADR-038、PS-04: ping の間隔と、pong を待つ時間を、値に固定する。2つの和は、29秒以下である。
// 猶予を確かめる間隔との和(30秒以下)は、cmd/server のテストが確かめる(2つの adapter の定数に、またがるためである)。
func TestPingTimings_AreFixed(t *testing.T) {
	if PingInterval != 15*time.Second || PongWait != 10*time.Second {
		t.Fatalf("ping の間隔か、pong を待つ時間が違う: %v, %v", PingInterval, PongWait)
	}
	if PingInterval+PongWait > 29*time.Second {
		t.Fatalf("検知までの最長の時間が、29秒を超える: %v", PingInterval+PongWait)
	}
	if got := DefaultTimings(); got != (Timings{Keepalive: KeepaliveInterval, Ping: PingInterval, PongWait: PongWait}) {
		t.Fatalf("既定の値が、定数と違う: %+v", got)
	}
}

// ADR-040、ADR-048、ADR-049: 知らせは、本人のプロフィールと、プレゼンスの一覧を運ぶ。プレゼンスは、会話の
// 識別子で示す。空の一覧は、空の配列として書く。
func TestEncodeReady(t *testing.T) {
	self := usecase.ProfileView{Handle: "alice", DisplayName: "Alice", Revision: 2}
	data, err := encodeReady(self, nil)
	if err != nil || string(data) != `{"presences":[],"self":{"displayName":"Alice","handle":"alice","revision":2},"type":"ready"}` {
		t.Fatalf("空の一覧の知らせが違う: %s, %v", data, err)
	}
	data, err = encodeReady(self, []usecase.PresenceView{
		{ConversationID: "c0000000-0000-4000-8000-000000000001", Online: true},
		{ConversationID: "c0000000-0000-4000-8000-000000000002", Online: false},
	})
	if err != nil || string(data) != `{"presences":[{"conversationId":"c0000000-0000-4000-8000-000000000001","online":true},{"conversationId":"c0000000-0000-4000-8000-000000000002","online":false}],"self":{"displayName":"Alice","handle":"alice","revision":2},"type":"ready"}` {
		t.Fatalf("知らせが違う: %s, %v", data, err)
	}
}
