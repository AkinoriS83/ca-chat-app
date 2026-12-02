package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres/sqlcgen"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// lastMessageOf は、会話の行の、最後のメッセージの連番と日時を、直接に調べる。値がない場合は、ok が偽である。
func lastMessageOf(t *testing.T, pool *pgxpool.Pool, id domain.ConversationID) (seq int64, at time.Time, ok bool) {
	t.Helper()
	var s *int64
	var a *time.Time
	if err := pool.QueryRow(context.Background(),
		"SELECT last_message_seq, last_message_at FROM conversations WHERE id = $1", string(id)).Scan(&s, &a); err != nil {
		t.Fatal(err)
	}
	if s == nil || a == nil {
		return 0, time.Time{}, false
	}
	return *s, a.UTC(), true
}

// CH-04: 追記の後に、会話の行の、最後のメッセージの連番と日時が、追記したメッセージのものと一致する。
// 重複した送信で、トランザクションを取り消した後は、変わらない(ADR-031)。
func TestAppendMessage_TouchesConversation(t *testing.T) {
	store, pool := newTestStoreWithUsers(t)
	ctx := context.Background()
	pair := mustPair(t, userA, userB)

	first, err := appendOne(ctx, store, pair, userA, sendID1, "one")
	if err != nil {
		t.Fatal(err)
	}
	if seq, at, ok := lastMessageOf(t, pool, first.ConversationID); !ok || seq != first.Seq || !at.Equal(first.SentAt) {
		t.Fatalf("最後のメッセージが、追記したものと違う: %d %v %v, want %+v", seq, at, ok, first)
	}
	second, err := appendOne(ctx, store, pair, userB, sendID2, "two")
	if err != nil {
		t.Fatal(err)
	}
	if seq, at, ok := lastMessageOf(t, pool, first.ConversationID); !ok || seq != second.Seq || !at.Equal(second.SentAt) {
		t.Fatalf("最後のメッセージが、追記したものと違う: %d %v %v, want %+v", seq, at, ok, second)
	}

	// 重複した送信は、取り消され、最後のメッセージは、変わらない。
	if _, err := appendOne(ctx, store, pair, userA, sendID1, "again"); err == nil {
		t.Fatal("重複した送信が、完了した")
	}
	if seq, at, _ := lastMessageOf(t, pool, first.ConversationID); seq != second.Seq || !at.Equal(second.SentAt) {
		t.Fatalf("取り消した追記で、最後のメッセージが変わった: %d %v", seq, at)
	}
}

// CH-10: 履歴は、位置より前のメッセージを、新しい方から件数まで、連番の順に返す。
func TestListMessages_Paging(t *testing.T) {
	store, _ := newTestStoreWithUsers(t)
	ctx := context.Background()
	pair := mustPair(t, userA, userB)

	const total = 12
	var all []domain.Message
	for i := 0; i < total; i++ {
		msg, err := appendOne(ctx, store, pair, userA, sendIDOf(i), "m")
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, msg)
	}
	conv := all[0].ConversationID

	requireSeqs := func(got []domain.Message, from, to int64) {
		t.Helper()
		if len(got) != int(to-from+1) {
			t.Fatalf("件数が違う: %d, want %d..%d", len(got), from, to)
		}
		for i, m := range got {
			if m.Seq != from+int64(i) || m != all[m.Seq-1] {
				t.Fatalf("%d件目が違う: %+v", i, m)
			}
		}
	}

	latest, err := store.ListMessages(ctx, conv, domain.HistoryPosition{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(latest, 8, 12)

	older, err := store.ListMessages(ctx, conv, domain.HistoryPosition{Before: 8}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(older, 3, 7)

	oldest, err := store.ListMessages(ctx, conv, domain.HistoryPosition{Before: 3}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(oldest, 1, 2)

	none, err := store.ListMessages(ctx, conv, domain.HistoryPosition{Before: 1}, 5)
	if err != nil || len(none) != 0 {
		t.Fatalf("最も古いメッセージより前に、メッセージを返した: %+v, %v", none, err)
	}
	beyond, err := store.ListMessages(ctx, conv, domain.HistoryPosition{Before: 1 << 62}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(beyond, 8, 12)

	// RC-08: 位置より後のメッセージを、古い方から、件数まで、連番の順に返す(DD-08)。
	first, err := store.ListMessagesAfter(ctx, conv, domain.HistoryAfterPosition{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(first, 1, 5)
	newer, err := store.ListMessagesAfter(ctx, conv, domain.HistoryAfterPosition{After: 5}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(newer, 6, 10)
	newest, err := store.ListMessagesAfter(ctx, conv, domain.HistoryAfterPosition{After: 10}, 5)
	if err != nil {
		t.Fatal(err)
	}
	requireSeqs(newest, 11, 12)
	after, err := store.ListMessagesAfter(ctx, conv, domain.HistoryAfterPosition{After: 12}, 5)
	if err != nil || len(after) != 0 {
		t.Fatalf("最も新しいメッセージより後に、メッセージを返した: %+v, %v", after, err)
	}
}

func sendIDOf(i int) string {
	const hex = "0123456789abcdef"
	return "00000000-0000-4000-8000-0000000" + string(hex[(i>>8)&15]) + string(hex[(i>>4)&15]) + string(hex[i&15]) + "00"
}

// CH-05: 一覧は、2人の項目の、どちらの側の会話も返し、最後のメッセージの日時が新しい順に並べる。
// メッセージのない会話は、含めない。
func TestListDirectConversations_BothSidesAndOrder(t *testing.T) {
	store, pool := newTestStoreWithUsers(t)
	ctx := context.Background()

	// userB は、userA との会話では、識別子が大きい側(user_high)、userC との会話では、小さい側(user_low)である。
	ab, err := appendOne(ctx, store, mustPair(t, userA, userB), userA, sendID1, "a to b")
	if err != nil {
		t.Fatal(err)
	}
	bc, err := appendOne(ctx, store, mustPair(t, userB, userC), userC, sendID2, "c to b")
	if err != nil {
		t.Fatal(err)
	}
	// 成立していない会話の行(メッセージがない)。一覧には、現れない。
	if _, err := pool.Exec(ctx, "INSERT INTO conversations (user_low, user_high) VALUES ($1, $2)", string(userA), string(userC)); err != nil {
		t.Fatal(err)
	}

	got, err := store.ListDirectConversations(ctx, userB, domain.ConversationListPosition{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("件数が違う: %+v", got)
	}
	if got[0].ID != bc.ConversationID || got[0].Peer.ID != userC || got[0].Peer.Handle.String() != "userc" || got[0].Peer.DisplayName.String() != "userc" ||
		got[0].LastMessageSeq != 1 || !got[0].LastMessageAt.Equal(bc.SentAt) || got[0].LastMessageAt.Location() != time.UTC {
		t.Fatalf("1件目が違う: %+v", got[0])
	}
	if got[1].ID != ab.ConversationID || got[1].Peer.ID != userA || !got[1].LastMessageAt.Equal(ab.SentAt) {
		t.Fatalf("2件目が違う: %+v", got[1])
	}

	// userA の一覧には、userC との、成立していない会話は、現れない。
	forA, err := store.ListDirectConversations(ctx, userA, domain.ConversationListPosition{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(forA) != 1 || forA[0].ID != ab.ConversationID || forA[0].Peer.ID != userB {
		t.Fatalf("userA の一覧が違う: %+v", forA)
	}

	// 位置より後ろだけを返す。
	rest, err := store.ListDirectConversations(ctx, userB, domain.ConversationListPosition{LastMessageAt: got[0].LastMessageAt, ID: got[0].ID}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].ID != ab.ConversationID {
		t.Fatalf("位置より後ろが違う: %+v", rest)
	}
}

// CH-05: 最後のメッセージの日時が同じ会話は、会話の識別子の降順に並び、境目をまたいでも、欠けも、重複もない。
func TestListDirectConversations_SameTimeAcrossPages(t *testing.T) {
	store, pool := newTestStoreWithUsers(t)
	ctx := context.Background()
	owner := seedConversations(t, pool, 9, 0)
	// すべての会話の日時を、同じ値にする(マイクロ秒の桁が、0でない値)。
	same := time.Date(2026, 11, 30, 1, 2, 3, 456789000, time.UTC)
	if _, err := pool.Exec(ctx, "UPDATE conversations SET last_message_at = $1", same); err != nil {
		t.Fatal(err)
	}

	var ids []string
	position := domain.ConversationListPosition{}
	for range 10 {
		page, err := store.ListDirectConversations(ctx, owner, position, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range page {
			if !c.LastMessageAt.Equal(same) {
				t.Fatalf("日時が違う: %v", c.LastMessageAt)
			}
			ids = append(ids, string(c.ID))
		}
		if len(page) < 2 {
			break
		}
		last := page[len(page)-1]
		position = domain.ConversationListPosition{LastMessageAt: last.LastMessageAt, ID: last.ID}
	}

	var want []string
	rows, err := pool.Query(ctx, "SELECT id::text FROM conversations ORDER BY id DESC")
	if err != nil {
		t.Fatal(err)
	}
	want, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != len(want) {
		t.Fatalf("件数が違う: got %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("並びが違う: got %v, want %v", ids, want)
		}
	}
}

// seedConversations は、1人の利用者(owner)と、count 人の相手の、会話を、保管先に直接作る。
// 最後のメッセージの日時は、会話ごとに、1秒ずつずらす。messagesInFirst が正であれば、最も新しい会話に、
// その件数のメッセージを置く。owner を返す。相手の識別子は、owner より小さいものと、大きいものが混ざる。
func seedConversations(t *testing.T, pool *pgxpool.Pool, count, messagesInFirst int) domain.UserID {
	t.Helper()
	ctx := context.Background()
	const owner = "80000000-0000-4000-8000-000000000000"
	steps := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, contact, handle, display_name, secret_hash) VALUES ($1, 'owner@example.com', 'owner', 'Owner', 'unused')`, []any{owner}},
		{`INSERT INTO users (id, contact, handle, display_name, secret_hash)
		  SELECT gen_random_uuid(), 'peer' || i || '@example.com', 'peer' || i, 'Peer ' || i, 'unused'
		  FROM generate_series(1, $1::int) AS i`, []any{count}},
		{`INSERT INTO conversations (user_low, user_high, last_message_seq, last_message_at)
		  SELECT least(u.id, $1::uuid), greatest(u.id, $1::uuid), 1,
		         timestamptz '2026-11-30 00:00:00+00' - (row_number() OVER (ORDER BY u.handle)) * interval '1 second'
		  FROM users u WHERE u.handle LIKE 'peer%'`, []any{owner}},
	}
	for _, step := range steps {
		if _, err := pool.Exec(ctx, step.sql, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	if messagesInFirst > 0 {
		if _, err := pool.Exec(ctx, `
			INSERT INTO messages (conversation_id, seq, sender_id, send_id, body, sent_at)
			SELECT c.id, i, $1::uuid, gen_random_uuid(), 'm', timestamptz '2026-11-29 00:00:00+00' + i * interval '1 millisecond'
			FROM (SELECT id FROM conversations ORDER BY last_message_at DESC LIMIT 1) AS c, generate_series(1, $2::int) AS i`,
			owner, messagesInFirst); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, "ANALYZE"); err != nil {
		t.Fatal(err)
	}
	return owner
}

// tableReads は、トランザクションの中で、表ごとに読んだ行の数(順に読んだ行と、索引から取り出した行の合計)を返す。
func tableReads(t *testing.T, ctx context.Context, tx pgx.Tx) map[string]int64 {
	t.Helper()
	rows, err := tx.Query(ctx,
		"SELECT relname::text, coalesce(seq_tup_read, 0) + coalesce(idx_tup_fetch, 0) FROM pg_stat_xact_user_tables")
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]int64{}
	for rows.Next() {
		var name string
		var n int64
		if err := rows.Scan(&name, &n); err != nil {
			t.Fatal(err)
		}
		reads[name] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return reads
}

// readsOf は、1つのトランザクションの中で、fn を呼び、表ごとに読んだ行の数を返す。
// 値に依らない実行計画(force_generic_plan)で行う。値によって、実行計画が変わらないことを、確かめるためである。
func readsOf(t *testing.T, pool *pgxpool.Pool, fn func(ctx context.Context, q *sqlcgen.Queries) int) (map[string]int64, int) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_generic_plan"); err != nil {
		t.Fatal(err)
	}
	before := tableReads(t, ctx, tx)
	n := fn(ctx, sqlcgen.New(tx))
	after := tableReads(t, ctx, tx)
	diff := map[string]int64{}
	for name, v := range after {
		diff[name] = v - before[name]
	}
	return diff, n
}

// CH-16(ADR-031): 一覧と履歴の問い合わせが読む行の数は、蓄積された会話とメッセージの件数に依らず、
// 1回分の件数で限られる。上限は、実行計画に依らない値とする。一覧は、2つの索引から、それぞれ、1回分と1件まで、
// 相手の利用者は、その合計まで。履歴は、1回分と1件まで。
func TestQueries_ReadBoundedRows(t *testing.T) {
	_, pool := newTestStore(t)
	const conversations, messages = 3000, 2000
	owner := seedConversations(t, pool, conversations, messages)
	userID, err := toUUID(string(owner))
	if err != nil {
		t.Fatal(err)
	}
	const pageRows = domain.ConversationListPageSize + 1

	// 途中の位置。
	var midAt time.Time
	var midID string
	if err := pool.QueryRow(context.Background(),
		"SELECT last_message_at, id::text FROM conversations ORDER BY last_message_at DESC, id DESC OFFSET 1500 LIMIT 1").Scan(&midAt, &midID); err != nil {
		t.Fatal(err)
	}
	midUUID, err := toUUID(midID)
	if err != nil {
		t.Fatal(err)
	}
	var convID string
	if err := pool.QueryRow(context.Background(),
		"SELECT conversation_id::text FROM messages LIMIT 1").Scan(&convID); err != nil {
		t.Fatal(err)
	}
	convUUID, err := toUUID(convID)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		call  func(ctx context.Context, q *sqlcgen.Queries) (int, error)
		bound map[string]int64
	}{
		{"一覧の先頭", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListConversationsFromStart(ctx, sqlcgen.ListConversationsFromStartParams{UserID: userID, RowLimit: pageRows})
			return len(rows), err
		}, map[string]int64{"conversations": 2 * pageRows, "users": 2 * pageRows}},
		{"一覧の途中", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListConversationsAfter(ctx, sqlcgen.ListConversationsAfterParams{UserID: userID, AfterAt: midAt, AfterID: midUUID, RowLimit: pageRows})
			return len(rows), err
		}, map[string]int64{"conversations": 2 * pageRows, "users": 2 * pageRows}},
		{"履歴の最新", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListLatestMessages(ctx, sqlcgen.ListLatestMessagesParams{ConversationID: convUUID, Limit: domain.HistoryPageSize + 1})
			return len(rows), err
		}, map[string]int64{"messages": domain.HistoryPageSize + 1}},
		{"履歴の途中", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListMessagesBefore(ctx, sqlcgen.ListMessagesBeforeParams{ConversationID: convUUID, Seq: 1000, Limit: domain.HistoryPageSize + 1})
			return len(rows), err
		}, map[string]int64{"messages": domain.HistoryPageSize + 1}},
		// RC-08: 復帰の取得(DD-08)。
		{"履歴の、位置より後", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListMessagesAfter(ctx, sqlcgen.ListMessagesAfterParams{ConversationID: convUUID, Seq: 10, Limit: domain.HistoryPageSize + 1})
			return len(rows), err
		}, map[string]int64{"messages": domain.HistoryPageSize + 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 値に依らない実行計画は、同じ文を、何度か実行した後に使われる。同じ接続で、繰り返す。
			for i := range 6 {
				reads, n := readsOf(t, pool, func(ctx context.Context, q *sqlcgen.Queries) int {
					n, err := tt.call(ctx, q)
					if err != nil {
						t.Fatal(err)
					}
					return n
				})
				if i == 5 {
					t.Logf("読んだ行の数: %v", reads)
				}
				if want := int(pageRowsOf(tt.bound)); n != want {
					t.Fatalf("返した行の数が違う: %d, want %d", n, want)
				}
				// 統計が、読んだ行を数えていること(数えていなければ、この確認は、何も確かめない)。
				var total int64
				for _, read := range reads {
					total += read
				}
				if total < int64(n) {
					t.Fatalf("読んだ行の数が、返した行の数より少ない(統計が、数えていない): %v", reads)
				}
				for name, read := range reads {
					if bound, ok := tt.bound[name]; !ok && read > 0 || ok && read > bound {
						t.Fatalf("%s を、%d 行読んだ(上限 %d): %v", name, read, bound, reads)
					}
				}
			}
		})
	}
}

// pageRowsOf は、上限の表から、1回分と1件の件数を返す。
func pageRowsOf(bound map[string]int64) int64 {
	if n, ok := bound["messages"]; ok {
		return n
	}
	return bound["conversations"] / 2
}
