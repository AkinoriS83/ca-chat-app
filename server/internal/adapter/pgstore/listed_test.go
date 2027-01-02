package pgstore

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 出力ポート MessageStore の、会話の一覧と、会話の相手についての約束を確かめる(ADR-0001「決定」)。

// saveAt は、2人の間の会話に、送信の日時を指定して、メッセージを保管し、会話の識別子を返す。
func saveAt(t *testing.T, s *Store, a, b domain.UserID, sentAt time.Time) domain.ConversationID {
	t.Helper()
	draft := newDraft(t, a, "メッセージ")
	draft.SentAt = sentAt
	return mustSave(t, s, mustPair(t, a, b), draft).Conversation
}

// mustList は、一覧を引く。どの会話も、user が参加者であることを、併せて確かめる。
func mustList(t *testing.T, s *Store, user domain.UserID, after *domain.ListPosition, limit int) ([]domain.ListedConversation, bool) {
	t.Helper()
	listed, more, err := s.ListByParticipant(ctx, user, after, limit)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		if !l.Conversation.Pair.Includes(user) {
			t.Errorf("参加者でない会話が、含まれている: %+v", l)
		}
	}
	return listed, more
}

// wantListed は、会話の識別子の並びを確かめる。
func wantListed(t *testing.T, listed []domain.ListedConversation, want ...domain.ConversationID) {
	t.Helper()
	got := make([]domain.ConversationID, len(listed))
	for i, l := range listed {
		got[i] = l.Conversation.ID
	}
	if !slices.Equal(got, want) {
		t.Fatalf("会話の並びが違う: got %v, want %v", got, want)
	}
}

// CNV-08: 最後の送信の日時が新しい順に返す。最後の送信の日時は、順序が最も後のメッセージのものでなく、最も新しいものである。
// 利用者が、2人のうちの、先の側でも、後の側でも、含まれる。
func TestListByParticipantOrder(t *testing.T) {
	s := openTestStore(t)
	user, before, after, other := newUser(t, "m"), newUser(t, "a"), newUser(t, "z"), newUser(t, "z")
	first := saveAt(t, s, user, before, baseTime.Add(10*time.Second))
	// 順序は後だが、送信の日時は、古い。
	saveAt(t, s, before, user, baseTime.Add(time.Second))
	second := saveAt(t, s, after, user, baseTime.Add(5*time.Second))
	third := saveAt(t, s, user, other, baseTime.Add(3*time.Second))
	// 利用者が参加しない会話は、含まれない。
	saveAt(t, s, before, after, baseTime.Add(20*time.Second))

	listed, more := mustList(t, s, user, nil, 50)
	wantListed(t, listed, first, second, third)
	if more {
		t.Error("続きが、残っていることになっている")
	}
	if got, want := listed[0].LastSentAt, baseTime.Add(10*time.Second); !got.Equal(want) || got.Location() != time.UTC {
		t.Errorf("最後の送信の日時が違う: got %v, want %v(協定世界時)", got, want)
	}
	if listed[0].Conversation.Pair != mustPair(t, user, before) {
		t.Errorf("会話の2人が違う: %+v", listed[0].Conversation.Pair)
	}

	// 新しいメッセージを保管した会話は、先頭へ移る。
	saveAt(t, s, user, other, baseTime.Add(30*time.Second))
	listed, _ = mustList(t, s, user, nil, 50)
	wantListed(t, listed, third, first, second)
}

// CNV-08: 会話のない利用者には、何も返さず、残っていないことを返す。
func TestListByParticipantWithoutConversations(t *testing.T) {
	s := openTestStore(t)
	listed, more := mustList(t, s, newUser(t, "a"), nil, 50)
	if len(listed) != 0 || more {
		t.Errorf("会話のない利用者の結果が違う: %d件 more=%v", len(listed), more)
	}
}

// CNV-08: 最後の送信の日時が同じ会話は、会話の識別子の降順に並ぶ。続きは、同じ日時の会話の途中からでも、
// 漏れず、重ならない。limit 件ちょうどの場合は、残っていないことを、1件多い場合は、残っていることを返す。
func TestListByParticipantPagesThroughTies(t *testing.T) {
	s := openTestStore(t)
	user := newUser(t, "m")
	const count = 5
	want := make([]domain.ConversationID, count)
	for i := range want {
		want[i] = saveAt(t, s, user, newUser(t, "a"), baseTime)
	}
	slices.SortFunc(want, func(a, b domain.ConversationID) int { return strings.Compare(b.String(), a.String()) })

	for range 2 {
		listed, more := mustList(t, s, user, nil, count)
		wantListed(t, listed, want...)
		if more {
			t.Error("limit 件ちょうどで、残っていることになっている")
		}
	}
	listed, more := mustList(t, s, user, nil, count-1)
	wantListed(t, listed, want[:count-1]...)
	if !more {
		t.Error("limit より1件多いのに、残っていないことになっている")
	}

	var got []domain.ListedConversation
	var after *domain.ListPosition
	for range count {
		page, more := mustList(t, s, user, after, 1)
		if len(page) != 1 || more != (len(got) < count-1) {
			t.Fatalf("%d 件の後の、続きの結果が違う: %d件 more=%v", len(got), len(page), more)
		}
		got = append(got, page...)
		position := page[0].Position()
		after = &position
	}
	wantListed(t, got, want...)
	if page, more := mustList(t, s, user, after, 1); len(page) != 0 || more {
		t.Errorf("最後の会話の後の結果が違う: %d件 more=%v", len(page), more)
	}
}

// CNV-08: 位置は、マイクロ秒まで比べる。文字列に書き出して、読み直した位置でも、同じである。
func TestListByParticipantComparesMicroseconds(t *testing.T) {
	s := openTestStore(t)
	user := newUser(t, "m")
	older := saveAt(t, s, user, newUser(t, "a"), baseTime.Add(time.Microsecond))
	newer := saveAt(t, s, user, newUser(t, "a"), baseTime.Add(2*time.Microsecond))

	listed, _ := mustList(t, s, user, nil, 1)
	wantListed(t, listed, newer)
	after, err := domain.ParseListPosition(listed[0].Position().String())
	if err != nil {
		t.Fatal(err)
	}
	listed, more := mustList(t, s, user, &after, 1)
	wantListed(t, listed, older)
	if more {
		t.Error("続きが、残っていることになっている")
	}
}

// CNV-08、AC-5: 位置に、ほかの利用者の会話の値と、当たる会話のない値を指定しても、返すのは、その利用者の会話だけである。
// 数字が、0 と、16桁の最大の値でも、エラーにならない。
func TestListByParticipantAcceptsAnyPosition(t *testing.T) {
	s := openTestStore(t)
	user, a, b := newUser(t, "m"), newUser(t, "a"), newUser(t, "z")
	newer := saveAt(t, s, user, a, baseTime.Add(3*time.Second))
	older := saveAt(t, s, user, b, baseTime.Add(time.Second))
	foreign := saveAt(t, s, a, b, baseTime.Add(2*time.Second))
	parse := func(raw string) domain.ListPosition {
		position, err := domain.ParseListPosition(raw)
		if err != nil {
			t.Fatal(err)
		}
		return position
	}

	for name, tt := range map[string]struct {
		after domain.ListPosition
		want  []domain.ConversationID
	}{
		"ほかの利用者の会話": {domain.ListPosition{LastSentAt: baseTime.Add(2 * time.Second), ID: foreign}, []domain.ConversationID{older}},
		"当たる会話がない":  {domain.ListPosition{LastSentAt: baseTime.Add(2 * time.Second), ID: domain.RestoreConversationID(newUUID(t))}, []domain.ConversationID{older}},
		"最も古い位置":    {parse("0_00000000-0000-0000-0000-000000000000"), nil},
		"最も新しい位置":   {parse("9999999999999999_ffffffff-ffff-ffff-ffff-ffffffffffff"), []domain.ConversationID{newer, older}},
	} {
		t.Run(name, func(t *testing.T) {
			listed, more := mustList(t, s, user, &tt.after, 50)
			wantListed(t, listed, tt.want...)
			if more {
				t.Error("続きが、残っていることになっている")
			}
		})
	}
}

// CNV-13: 会話の、最後の送信の日時は、最も新しいものである。メッセージのない会話は、found が false になる。
func TestLastSentAt(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	id := saveAt(t, s, a, b, baseTime.Add(time.Minute))
	saveAt(t, s, b, a, baseTime)

	at, found, err := s.LastSentAt(ctx, id)
	if err != nil || !found || !at.Equal(baseTime.Add(time.Minute)) || at.Location() != time.UTC {
		t.Errorf("最後の送信の日時が違う: %v %v %v", at, found, err)
	}
	if _, found, err := s.LastSentAt(ctx, domain.RestoreConversationID(newUUID(t))); err != nil || found {
		t.Errorf("メッセージのない会話の結果が違う: %v %v", found, err)
	}
}

// PRES-04: 会話を共有する利用者を、利用者が、2人のうちの、先の側でも、後の側でも、1度ずつ返す。
// 会話を共有しない利用者と、本人は、含まない。
func TestPartnersOf(t *testing.T) {
	s := openTestStore(t)
	user, low, high, stranger := newUser(t, "m"), newUser(t, "a"), newUser(t, "z"), newUser(t, "b")
	wantPartners := func(of domain.UserID, want ...domain.UserID) {
		t.Helper()
		got, err := s.PartnersOf(ctx, of)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s の相手が違う: got %v, want %v", of, got, want)
		}
	}
	wantPartners(user)

	saveAt(t, s, user, low, baseTime)
	saveAt(t, s, user, high, baseTime)
	// 2件目からのメッセージと、相手からのメッセージで、相手は、重ならない。
	saveAt(t, s, user, low, baseTime.Add(time.Second))
	saveAt(t, s, low, user, baseTime.Add(2*time.Second))
	// 利用者が参加しない会話の相手は、含まれない。
	saveAt(t, s, low, stranger, baseTime)

	wantPartners(user, low, high)
	wantPartners(low, user, stranger)
	wantPartners(high, user)
}

// CMN-04: 処理の失敗のエラーの文面に、入力の値を含めない。
func TestListErrorsDoNotContainInput(t *testing.T) {
	s := openTestStore(t)
	user, id := newUser(t, "a"), domain.RestoreConversationID(newUUID(t))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, first := s.ListByParticipant(ctx, user, nil, 50)
	_, _, next := s.ListByParticipant(ctx, user, &domain.ListPosition{LastSentAt: baseTime, ID: id}, 50)
	_, _, last := s.LastSentAt(ctx, id)
	_, partners := s.PartnersOf(ctx, user)
	for i, err := range []error{first, next, last, partners} {
		if err == nil {
			t.Fatalf("%d 番目が、失敗しなかった", i)
		}
		if strings.Contains(err.Error(), string(user)) || strings.Contains(err.Error(), id.String()) {
			t.Errorf("%d 番目のエラーの文面が、入力の値を含む", i)
		}
	}
}

// メッセージの保管の途中で、別のプロセスが、保管先を開いても、デッドロックにならない(表と索引を作る順。ADR-0014「帰結」)。
func TestOpenDuringSave(t *testing.T) {
	s := openTestStore(t)
	a, _, pair := newPair(t)
	draft := newDraft(t, a, "メッセージ")
	done := make(chan error, 1)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		low, high := string(pair.Low()), string(pair.High())
		if n, err := tx.Exec(ctx, insertConversation, low, high); err != nil || n != 1 {
			t.Errorf("会話を保管できない: %d %v", n, err)
		}
		var id string
		if found, err := tx.QueryRow(ctx, lockConversation, low, high).Scan(&id); err != nil || !found {
			t.Errorf("会話を引けない: %v %v", found, err)
		}
		go func() { done <- createTables(ctx, s.db) }()
		select {
		case err := <-done:
			t.Errorf("表を作る処理が、待たなかった: %v", err)
			done <- err
		case <-time.After(200 * time.Millisecond):
		}
		_, err := tx.Exec(ctx, insertMessage, id, string(draft.Sender), draft.SendID.String(), draft.Body.String(), draft.SentAt)
		return err
	})
	if err != nil {
		t.Errorf("メッセージを保管できない: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("表を作れない: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("表を作る処理が、終わらない")
	}
}
