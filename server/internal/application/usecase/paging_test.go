package usecase

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// nthSendID は、i 番目の送信の識別子を返す。
func nthSendID(i int) string {
	return "00000000-0000-4000-8000-" + padded(i, 12)
}

// padded は、i を、width 桁に、0で埋めた10進の文字列にする。
func padded(i, width int) string {
	s := strconv.Itoa(i)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

// sendMany は、actor から peer へ、n 通を送る。
func (f *historyFixture) sendMany(t *testing.T, actor, peer string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := f.sender.Send(context.Background(), SendMessageInput{Actor: as(actor), Peer: peer, SendID: nthSendID(len(f.store.messages) + 1), Body: "m"}); err != nil {
			t.Fatal(err)
		}
	}
}

func requireSeqRange(t *testing.T, got []MessageView, from, to int64) {
	t.Helper()
	if len(got) != int(to-from+1) {
		t.Fatalf("件数が違う: %d, want %d..%d", len(got), from, to)
	}
	for i, m := range got {
		if m.Seq != from+int64(i) {
			t.Fatalf("%d件目の連番が違う: %d", i, m.Seq)
		}
	}
}

// CH-10: 1回分(50件)を超える会話では、新しい50件と、より古いメッセージがあることを返す。
// 1件多く読み、除くのは、最も古い1件である。
func TestRead_PageBoundary(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		total    int
		hasOlder bool
		from     int64
	}{
		{50, false, 1},
		{51, true, 2},
	} {
		t.Run(strconv.Itoa(tt.total), func(t *testing.T) {
			f := newHistoryFixture()
			f.sendMany(t, "alice", "bob", tt.total)

			out, err := f.reader.Read(ctx, ReadHistoryInput{Actor: as("alice"), Peer: "bob"})
			if err != nil {
				t.Fatal(err)
			}
			if out.HasOlder != tt.hasOlder {
				t.Fatalf("HasOlder が違う: %v", out.HasOlder)
			}
			requireSeqRange(t, out.Messages, tt.from, int64(tt.total))
			if r := f.store.historyReads[len(f.store.historyReads)-1]; r.limit != domain.HistoryPageSize+1 || r.position != (domain.HistoryPosition{}) {
				t.Fatalf("読み取りの位置か件数が違う: %+v", r)
			}
		})
	}
}

// CH-10: 最も古い連番を添えると、それより前の1回分を返す。最も古いメッセージまで、欠けも、重複もない。
func TestRead_Before(t *testing.T) {
	f := newHistoryFixture()
	ctx := context.Background()
	f.sendMany(t, "alice", "bob", 101)

	var seqs []int64
	in := ReadHistoryInput{Actor: as("bob"), Peer: "alice"}
	for range 5 {
		out, err := f.reader.Read(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		for i := len(out.Messages) - 1; i >= 0; i-- {
			seqs = append(seqs, out.Messages[i].Seq)
		}
		if !out.HasOlder {
			break
		}
		in.Before, in.HasBefore = strconv.FormatInt(out.Messages[0].Seq, 10), true
	}
	if len(seqs) != 101 {
		t.Fatalf("件数が違う: %d", len(seqs))
	}
	for i, seq := range seqs {
		if seq != int64(101-i) {
			t.Fatalf("欠けか、重複がある: %v", seqs)
		}
	}
	if got := f.store.historyReads[1].position; got != (domain.HistoryPosition{Before: 52}) {
		t.Fatalf("2回目の位置が違う: %+v", got)
	}
}

// RC-08、RC-13: after を添えると、その連番より後のメッセージを、古い方から1回分返し、続きの有無を、HasNewer で示す。
// 切断中のメッセージが、0件、50件、51件、101件の場合、取得は、1回、1回、2回、3回で、欠けも、重複もない。
func TestRead_After(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		missed int
		reads  int
	}{
		{0, 1}, {50, 1}, {51, 2}, {101, 3},
	} {
		t.Run(strconv.Itoa(tt.missed), func(t *testing.T) {
			f := newHistoryFixture()
			f.sendMany(t, "alice", "bob", 3)
			f.sendMany(t, "bob", "alice", tt.missed)

			var seqs []int64
			in := ReadHistoryInput{Actor: as("alice"), Peer: "bob", After: "3", HasAfter: true}
			reads := 0
			for {
				out, err := f.reader.Read(ctx, in)
				if err != nil {
					t.Fatal(err)
				}
				reads++
				if out.HasOlder {
					t.Fatal("after の応答が、HasOlder を持つ")
				}
				for _, m := range out.Messages {
					seqs = append(seqs, m.Seq)
				}
				if len(out.Messages) > domain.HistoryPageSize {
					t.Fatalf("1回の件数を超えた: %d", len(out.Messages))
				}
				if !out.HasNewer {
					break
				}
				in.After = strconv.FormatInt(out.Messages[len(out.Messages)-1].Seq, 10)
			}
			if reads != tt.reads {
				t.Fatalf("取得の回数が違う: %d", reads)
			}
			if len(seqs) != tt.missed {
				t.Fatalf("件数が違う: %d", len(seqs))
			}
			for i, seq := range seqs {
				if seq != int64(4+i) {
					t.Fatalf("欠けか、重複がある: %v", seqs)
				}
			}
			for _, r := range f.store.afterReads {
				if r.limit != domain.HistoryPageSize+1 {
					t.Fatalf("読む件数が違う: %+v", r)
				}
			}
			if len(f.store.historyReads) != 0 {
				t.Fatal("遡る読み取りを行った")
			}
		})
	}
}

// RC-13: after は、0 を受け付け、最初のメッセージから返す。成立していない会話は、空の一覧を返す。
func TestRead_AfterZeroAndUnestablished(t *testing.T) {
	ctx := context.Background()
	f := newHistoryFixture()
	f.sendMany(t, "alice", "bob", 2)

	out, err := f.reader.Read(ctx, ReadHistoryInput{Actor: as("bob"), Peer: "alice", After: "0", HasAfter: true})
	if err != nil {
		t.Fatal(err)
	}
	requireSeqRange(t, out.Messages, 1, 2)

	out, err = f.reader.Read(ctx, ReadHistoryInput{Actor: as("carol"), Peer: "alice", After: "0", HasAfter: true})
	if err != nil || out.Messages == nil || len(out.Messages) != 0 || out.HasNewer {
		t.Fatalf("空の一覧ではない: %#v, %v", out, err)
	}
}

// CH-14: 位置の指定の形式による拒否は、相手の指定の確認より先であり、相手の特定の上限に、数えない。
// ログイン状態の確認は、さらに先である。
func TestRead_InvalidPosition(t *testing.T) {
	ctx := context.Background()
	for _, peer := range []string{"bob", "nobody", "alice", "a b"} {
		for _, in := range []ReadHistoryInput{
			{Before: "", HasBefore: true},
			{Before: "0", HasBefore: true},
			{Before: "-1", HasBefore: true},
			{Before: "1'; --", HasBefore: true},
			{Malformed: true},
			// RC-13: after の形式と、before との併用。
			{After: "", HasAfter: true},
			{After: "-1", HasAfter: true},
			{After: "1.5", HasAfter: true},
			{After: "01", HasAfter: true},
			{After: "9223372036854775808", HasAfter: true},
			{After: "1'; --", HasAfter: true},
			{Before: "5", HasBefore: true, After: "1", HasAfter: true},
		} {
			w := newWorld().loginAll()
			in.Actor, in.Peer = as("alice"), peer

			_, err := w.historyReader().Read(ctx, in)

			requireRejection(t, err, InvalidInput)
			if len(w.limiter.admitted) != 0 || w.users.handleLookups != 0 {
				t.Fatalf("相手の指定を確かめた: %+v", w.limiter.admitted)
			}

			in.Actor = as("")
			_, err = w.historyReader().Read(ctx, in)
			requireRejection(t, err, Unauthenticated)
		}
	}
}

// CH-05: 一覧は、1回分(30件)を超える場合、新しい30件と、末尾の1件から作った位置を返す。
func TestList_PageBoundary(t *testing.T) {
	ctx := context.Background()
	for _, total := range []int{30, 31} {
		t.Run(strconv.Itoa(total), func(t *testing.T) {
			w := newWorld().loginAll()
			seedListConversations(w, total)

			out, err := w.conversationLister().List(ctx, ListConversationsInput{Actor: as("alice")})
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Conversations) != 30 {
				t.Fatalf("件数が違う: %d", len(out.Conversations))
			}
			if r := w.store.listReads[0]; r.user != alice.ID || r.limit != domain.ConversationListPageSize+1 || r.position != (domain.ConversationListPosition{}) {
				t.Fatalf("読み取りが違う: %+v", r)
			}
			if total == 30 {
				if out.NextCursor != "" {
					t.Fatalf("続きがないのに、位置を返した: %q", out.NextCursor)
				}
				return
			}
			last := out.Conversations[29]
			position, err := domain.ParseConversationListPosition(out.NextCursor)
			if err != nil || !position.LastMessageAt.Equal(last.LastMessageAt) {
				t.Fatalf("位置が、末尾の1件のものではない: %q", out.NextCursor)
			}

			rest, err := w.conversationLister().List(ctx, ListConversationsInput{Actor: as("alice"), Cursor: out.NextCursor, HasCursor: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(rest.Conversations) != 1 || rest.NextCursor != "" {
				t.Fatalf("続きが違う: %+v", rest)
			}
			if w.store.listReads[1].position != position {
				t.Fatalf("続きの位置が違う: %+v", w.store.listReads[1].position)
			}
		})
	}
}

// seedListConversations は、alice と、n 人の相手の、成立した会話を置く。日時は、1秒ずつ新しくする。
func seedListConversations(w *world, n int) {
	for i := 0; i < n; i++ {
		peer := domain.User{
			ID:          domain.UserID("00000000-0000-4000-8000-1" + padded(i, 11)),
			Handle:      domain.RestoreHandle("peer" + padded(i, 2)),
			DisplayName: domain.RestoreDisplayName("Peer " + padded(i, 2)),
		}
		w.users.users = append(w.users.users, peer)
		conv := domain.Conversation{ID: domain.ConversationID("c0000000-0000-4000-8000-" + padded(i, 12)), Pair: mustPair(alice.ID, peer.ID)}
		w.store.conversations = append(w.store.conversations, conv)
		w.store.lastMessages[conv.ID] = domain.Message{ConversationID: conv.ID, Seq: int64(i + 1), SentAt: testNow.Add(time.Duration(i) * time.Second)}
	}
}

// CH-01、CH-08、ADR-048、ADR-049: 一覧の項目は、会話の識別子、相手のプロフィール(番号を含む)、最後のメッセージの
// 連番と日時である。
func TestList_ItemsAndOrder(t *testing.T) {
	f := newHistoryFixture()
	ctx := context.Background()
	f.sendMany(t, "alice", "bob", 1)
	f.store.now = f.store.now.Add(time.Second)
	f.sendMany(t, "carol", "alice", 2)

	out, err := f.conversationLister().List(ctx, ListConversationsInput{Actor: as("alice")})
	if err != nil {
		t.Fatal(err)
	}
	want := []ConversationView{
		{ConversationID: string(f.conversationOf(t, alice.ID, carol.ID)), Peer: ProfileView{Handle: "carol", DisplayName: "Carol", Revision: 1}, LastMessageSeq: 2, LastMessageAt: f.store.now},
		{ConversationID: string(f.conversationOf(t, alice.ID, bob.ID)), Peer: ProfileView{Handle: "bob", DisplayName: "Bob", Revision: 1}, LastMessageSeq: 1, LastMessageAt: f.store.now.Add(-time.Second)},
	}
	if !reflect.DeepEqual(out.Conversations, want) || out.NextCursor != "" {
		t.Fatalf("一覧が違う:\n got %+v\nwant %+v", out, want)
	}

	// 会話のない利用者には、空の一覧を返す。
	w := newWorld().loginAll()
	empty, err := w.conversationLister().List(ctx, ListConversationsInput{Actor: as("bob")})
	if err != nil || empty.Conversations == nil || len(empty.Conversations) != 0 {
		t.Fatalf("空の一覧ではない: %#v, %v", empty, err)
	}
}

// CH-14、RL-15: ログイン状態の確認が先で、続いて、位置の形式で拒否する。
func TestList_Rejections(t *testing.T) {
	ctx := context.Background()
	valid := "1796042045123456_c0000000-0000-4000-8000-000000000001"
	tests := []struct {
		name string
		in   ListConversationsInput
		want Rejection
	}{
		{"ログイン状態がない", ListConversationsInput{Actor: as("")}, Unauthenticated},
		{"ログイン状態がなく、位置も正しくない", ListConversationsInput{Actor: as("mallory"), Cursor: "x", HasCursor: true}, Unauthenticated},
		{"空の位置", ListConversationsInput{Actor: as("alice"), Cursor: "", HasCursor: true}, InvalidInput},
		{"形式に合わない位置", ListConversationsInput{Actor: as("alice"), Cursor: "1_x", HasCursor: true}, InvalidInput},
		{"問い合わせの文字を含む位置", ListConversationsInput{Actor: as("alice"), Cursor: valid + "'; --", HasCursor: true}, InvalidInput},
		{"同じ名前の指定が複数", ListConversationsInput{Actor: as("alice"), Malformed: true}, InvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld().loginAll()
			_, err := w.conversationLister().List(ctx, tt.in)
			requireRejection(t, err, tt.want)
			if len(w.store.listReads) != 0 {
				t.Fatal("拒否した要求で、一覧を読んだ")
			}
		})
	}

	// 形式に合う位置は、受け付ける(参加していない会話の識別子でも、範囲を狭めるだけである)。
	w := newWorld().loginAll()
	if _, err := w.conversationLister().List(ctx, ListConversationsInput{Actor: as("alice"), Cursor: valid, HasCursor: true}); err != nil {
		t.Fatal(err)
	}
}

// CH-17、CH-18、CH-19: 送信の頻度の上限。
func TestSend_RateLimit(t *testing.T) {
	ctx := context.Background()
	send := func(w *world, sendID, peer string) error {
		_, err := w.messageSender().Send(ctx, SendMessageInput{Actor: as("alice"), Source: source, Peer: peer, SendID: sendID, Body: "hello"})
		return err
	}

	t.Run("受け付けた送信を、利用者ごとに数える", func(t *testing.T) {
		w := newWorld().loginAll()
		if err := send(w, sendID1, "bob"); err != nil {
			t.Fatal(err)
		}
		if got := w.limiter.admittedOf(domain.LimitMessageSendPerUser); len(got) != 1 || got[0] != w.rules.MessageSendByUser(alice.ID) {
			t.Fatalf("数えたものが違う: %+v", got)
		}
	})

	t.Run("上限に達していれば、拒否し、記録する。保管も、配信もしない", func(t *testing.T) {
		w := newWorld().loginAll()
		w.limiter.exceeded[domain.LimitMessageSendPerUser] = true
		requireRejection(t, send(w, sendID1, "bob"), RateLimited)
		if len(w.store.messages) != 0 || len(w.store.conversations) != 0 || len(w.delivery.deliveries) != 0 {
			t.Fatal("拒否した送信を、保管したか、配信した")
		}
		requireEvents(t, w.events, domain.EventLimitExceeded)
		if e := w.events.events[0]; e.Limit != domain.LimitMessageSendPerUser || e.UserID != alice.ID || e.Source != source {
			t.Fatalf("記録の項目が違う: %+v", e)
		}
	})

	t.Run("上限に達していても、保管済みのメッセージの送り直しは、完了する", func(t *testing.T) {
		w := newWorld().loginAll()
		if err := send(w, sendID1, "bob"); err != nil {
			t.Fatal(err)
		}
		w.limiter.exceeded[domain.LimitMessageSendPerUser] = true
		w.delivery.deliveries = nil
		out, err := w.messageSender().Send(ctx, SendMessageInput{Actor: as("alice"), Source: source, Peer: "bob", SendID: sendID1, Body: "hello"})
		if err != nil || out.Message.Seq != 1 {
			t.Fatalf("送り直しが完了しなかった: %+v, %v", out, err)
		}
		if len(w.store.messages) != 1 || len(w.delivery.deliveries) != 0 || w.events.count(domain.EventLimitExceeded) != 0 {
			t.Fatal("送り直しを、保管したか、配信したか、上限の超過として記録した")
		}
		// 別の会話の送信の識別子は、その理由で拒否する。
		requireRejection(t, send(w, sendID1, "carol"), InvalidInput)
	})

	t.Run("重複した送信は、数えた1回を戻す", func(t *testing.T) {
		w := newWorld().loginAll()
		if err := send(w, sendID1, "bob"); err != nil {
			t.Fatal(err)
		}
		if err := send(w, sendID1, "bob"); err != nil {
			t.Fatal(err)
		}
		requireRejection(t, send(w, sendID1, "carol"), InvalidInput)
		if got := w.limiter.forgiven; len(got) != 2 || got[0] != w.rules.MessageSendByUser(alice.ID) {
			t.Fatalf("戻したものが違う: %+v", got)
		}
	})

	t.Run("保管を完了できなかった送信は、数えたまま", func(t *testing.T) {
		w := newWorld().loginAll()
		w.store.appendErr = errBoom
		requireFailure(t, send(w, sendID1, "bob"))
		if len(w.limiter.admittedOf(domain.LimitMessageSendPerUser)) != 1 || len(w.limiter.forgiven) != 0 {
			t.Fatalf("数え方が違う: %+v %+v", w.limiter.admitted, w.limiter.forgiven)
		}
	})

	t.Run("ほかの理由で拒否した送信は、上限に達していても、その理由で拒否し、数えない", func(t *testing.T) {
		for _, in := range []SendMessageInput{
			{Peer: "bob", SendID: sendID1, Body: ""},
			{Peer: "bob", SendID: "x", Body: "hello"},
			{Peer: "alice", SendID: sendID1, Body: "hello"},
			{Peer: "nobody", SendID: sendID1, Body: "hello"},
			{Peer: "bob", Malformed: true},
		} {
			w := newWorld().loginAll()
			w.limiter.exceeded[domain.LimitMessageSendPerUser] = true
			in.Actor = as("alice")
			_, err := w.messageSender().Send(ctx, in)
			var rejectedErr *RejectedError
			if err == nil || !strings.Contains(err.Error(), "rejected") || errors.As(err, &rejectedErr) && rejectedErr.Kind == RateLimited {
				t.Fatalf("%+v: 拒否の種類が違う: %v", in, err)
			}
			if len(w.limiter.admittedOf(domain.LimitMessageSendPerUser)) != 0 {
				t.Fatalf("%+v: 数えた", in)
			}
		}
	})
}
