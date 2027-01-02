package apptest

import (
	"encoding/json/v2"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// partnerPresence は、一覧が示す、相手のプレゼンスと、順を示す値を返す。
func (e *env) partnerPresence(actor, partner user) (online bool, revision uint64) {
	e.t.Helper()
	conversations, _ := mustList(e.t, e.do("GET", "/api/conversation-list", actor, ""))
	for _, one := range conversations {
		if one.Partner.ID == partner.id {
			if one.PartnerPresence == nil {
				e.t.Fatalf("プレゼンスを、示していない")
			}
			return one.PartnerPresence.Online, one.PartnerPresence.Revision
		}
	}
	e.t.Fatalf("相手との会話が、一覧にない")
	return false, 0
}

// wantSessionEndedIgnoring は、wantSessionEnded と同じく、符号 4001 で閉じたことを確かめる。その前に届いた、partner が
// オンラインになった変化だけは、1件まで、読み飛ばす。partner の接続が、先に開いていても、サーバーが数えるのは、少し後であり、
// その変化が、後から開いた接続にも、届くことがあるためである。ほかの変化(本人の変化を含む)と、メッセージは、失敗とする。
func wantSessionEndedIgnoring(t *testing.T, conn *websocket.Conn, partner user) {
	t.Helper()
	_, data, err := readStream(conn)
	if err == nil {
		var out delivery
		if json.Unmarshal(data, &out) != nil || out.Presence == nil || out.Presence.UserID != partner.id || !out.Presence.Online {
			t.Errorf("閉じる前に、届いた内容が違う: %s", data)
			return
		}
		_, data, err = readStream(conn)
	}
	if err == nil || websocket.CloseStatus(err) != 4001 {
		t.Errorf("符号 4001 で、閉じていない: %v %s", err, data)
	}
}

// PRES-01、PRES-04、CNV-08: 配信の接続が成り立つと、相手の、接続のそれぞれに、変化が届き、一覧も、オンラインと示す。
// 本人と、会話を共有しない利用者には、届かない。2つ目の接続では、届かない。
func TestPresenceOnConnect(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "会話を、成立させる").ConversationID
	alice1, alice2 := e.stream(e.alice), e.stream(e.alice)
	carol := e.stream(e.carol)
	if online, _ := e.partnerPresence(e.alice, e.bob); online {
		t.Errorf("配信の接続のない相手を、オンラインと示した")
	}

	bob1 := e.stream(e.bob)
	var changed presence
	for name, conn := range map[string]*websocket.Conn{"相手の接続": alice1, "相手の、別の接続": alice2} {
		changed = receivePresence(t, conn)
		if changed.UserID != e.bob.id || !changed.Online || changed.Revision == 0 {
			t.Errorf("%sに届いた変化が違う: %+v", name, changed)
		}
	}
	// 取得の値は、変化を定めた後に引いたものであり、順を示す値は、小さくない。
	if online, revision := e.partnerPresence(e.alice, e.bob); !online || revision < changed.Revision {
		t.Errorf("一覧が示すプレゼンスが違う: %v %d(変化は %d)", online, revision, changed.Revision)
	}

	// 2つ目の接続では、変わらない。次に届くのは、メッセージである。
	bob2 := e.stream(e.bob)
	sent := e.mustSendIn(e.alice, conv, "bob へ")
	for _, conn := range []*websocket.Conn{alice1, alice2} {
		if got, before := receiveWithPresences(t, conn); got.Message != sent || len(before) != 0 {
			t.Errorf("メッセージの前に、変化が届いた: %+v", before)
		}
	}
	toCarol := e.mustSendTo(e.alice, e.carol, "carol へ")
	for name, tt := range map[string]struct {
		conn *websocket.Conn
		want message
	}{"本人の接続": {bob1, sent}, "本人の、別の接続": {bob2, sent}, "会話を共有しない利用者の接続": {carol, toCarol}} {
		got, before := receiveWithPresences(t, tt.conn)
		if got.Message != tt.want {
			t.Errorf("%sに届いたメッセージが違う: %+v", name, got.Message)
		}
		for _, one := range before {
			if one.UserID == e.bob.id {
				t.Errorf("%sに、bob の変化が届いた: %+v", name, one)
			}
		}
	}
}

// PRES-01、PRES-04、AUTH-25、AUTH-26: ログアウトすると、ほかに数える接続がなければ、その時点で、オフラインになり、相手に届く。
// 別の端末の接続が残れば、届かない。無効になった端末には、届かない。ログインし直しただけでは、オンラインに戻らない。
func TestPresenceOnLogout(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "会話を、成立させる").ConversationID
	alice := e.stream(e.alice)
	other := e.login(e.bob)
	// 別の端末の接続が成り立ったことを、変化で確かめてから、ログアウトする端末の接続を開く。接続が開いた時点では、サーバーが、
	// まだ数えていないことがあるためである。
	otherStream := e.stream(other)
	online := receivePresence(t, alice)
	if online.UserID != e.bob.id || !online.Online {
		t.Fatalf("接続が成り立った時の変化が違う: %+v", online)
	}
	bobStream := e.stream(e.bob)

	wantOK(t, e.do("DELETE", "/api/session", e.bob, ""), `{}`)
	wantSessionEndedIgnoring(t, bobStream, e.alice)
	sent := e.mustSendIn(e.alice, conv, "別の端末へ")
	if got, before := receiveWithPresences(t, alice); got.Message != sent || len(before) != 0 {
		t.Errorf("別の端末の接続が残るのに、変化が届いた: %+v", before)
	}
	if got := receive(t, otherStream); got != sent {
		t.Errorf("別の端末に届いたメッセージが違う: %+v", got)
	}

	wantOK(t, e.do("DELETE", "/api/session", other, ""), `{}`)
	offline := receivePresence(t, alice)
	if offline.UserID != e.bob.id || offline.Online || offline.Revision <= online.Revision {
		t.Errorf("ログアウトの変化が違う: %+v(前は %+v)", offline, online)
	}
	wantSessionEndedIgnoring(t, otherStream, e.alice)

	again := e.login(e.bob)
	if shown, revision := e.partnerPresence(e.alice, e.bob); shown || revision < offline.Revision {
		t.Errorf("ログインし直しただけの相手の、プレゼンスが違う: %v %d", shown, revision)
	}
	e.stream(again)
	if got := receivePresence(t, alice); got.UserID != e.bob.id || !got.Online || got.Revision <= offline.Revision {
		t.Errorf("接続し直した時の変化が違う: %+v", got)
	}
}

// PRES-01、PRES-04、AUTH-24: 期限の時点に閉じた接続は、待たずに、数えるのをやめ、オフラインになったことが、相手に届く。
// 30秒の経過(PRES-02)は、時計を進められないため、ここでは確かめない。
func TestPresenceOnExpiry(t *testing.T) {
	e := newChatEnv(t)
	e.mustSendTo(e.alice, e.bob, "会話を、成立させる")
	alice := e.stream(e.alice)
	conn := e.stream(e.bob.with(e.saveSession(e.bob, time.Now().Add(time.Second))))

	online := receivePresence(t, alice)
	if online.UserID != e.bob.id || !online.Online {
		t.Fatalf("接続が成り立った時の変化が違う: %+v", online)
	}
	wantSessionEndedIgnoring(t, conn, e.alice)
	offline := receivePresence(t, alice)
	if offline.UserID != e.bob.id || offline.Online || offline.Revision <= online.Revision {
		t.Errorf("期限の時点の変化が違う: %+v(前は %+v)", offline, online)
	}
	if shown, revision := e.partnerPresence(e.alice, e.bob); shown || revision < offline.Revision {
		t.Errorf("一覧が示すプレゼンスが違う: %v %d", shown, revision)
	}
}
