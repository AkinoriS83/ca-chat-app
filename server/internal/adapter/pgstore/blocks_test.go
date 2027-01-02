package pgstore

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 出力ポート Blocks の、操作の約束と、MessageStore の、会話が成立している相手についての約束を確かめる(ADR-0001「決定」)。

func mustBlock(t *testing.T, s *Store, blocker, blocked domain.UserID, at time.Time) {
	t.Helper()
	if err := s.Block(ctx, blocker, blocked, at); err != nil {
		t.Fatal(err)
	}
}

func mustUnblock(t *testing.T, s *Store, blocker, blocked domain.UserID) bool {
	t.Helper()
	removed, err := s.Unblock(ctx, blocker, blocked)
	if err != nil {
		t.Fatal(err)
	}
	return removed
}

func mustListBlocked(t *testing.T, s *Store, blocker domain.UserID, after *domain.BlockListPosition, limit int) ([]domain.BlockedPartner, bool) {
	t.Helper()
	blocked, more, err := s.ListBlocked(ctx, blocker, after, limit)
	if err != nil {
		t.Fatal(err)
	}
	return blocked, more
}

// wantBlocked は、ブロックしている相手の並びを確かめる。
func wantBlocked(t *testing.T, blocked []domain.BlockedPartner, want ...domain.UserID) {
	t.Helper()
	got := make([]domain.UserID, len(blocked))
	for i, b := range blocked {
		got[i] = b.Partner
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ブロックしている相手の並びが違う: got %v, want %v", got, want)
	}
}

func wantDirections(t *testing.T, s *Store, viewer domain.UserID, others []domain.UserID, want map[domain.UserID]domain.BlockDirection) {
	t.Helper()
	got, err := s.Directions(ctx, viewer, others)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) {
		t.Errorf("ブロックの向きが違う: got %v, want %v", got, want)
	}
}

// BLK-01: 既に保管していたブロックは、何も変えない(ブロックした時点を含む)。逆の向きは、別のブロックである。
func TestBlockKeepsFirst(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	mustBlock(t, s, a, b, baseTime)
	mustBlock(t, s, a, b, baseTime.Add(time.Hour))

	blocked, more := mustListBlocked(t, s, a, nil, 50)
	wantBlocked(t, blocked, b)
	if got := blocked[0].BlockedAt; !got.Equal(baseTime) || got.Location() != time.UTC || more {
		t.Errorf("保管したブロックが違う: %v(協定世界時で、%v のはずである) more=%v", got, baseTime, more)
	}
	blocked, _ = mustListBlocked(t, s, b, nil, 50)
	wantBlocked(t, blocked)
}

// BLK-06: 解除は、指定した向きのブロックだけを消し、消したかどうかを返す。解除の後に、ブロックし直せる。
func TestUnblock(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	if mustUnblock(t, s, a, b) {
		t.Error("ブロックしていない相手を、消したことになっている")
	}
	mustBlock(t, s, a, b, baseTime)
	mustBlock(t, s, b, a, baseTime)
	if !mustUnblock(t, s, a, b) {
		t.Error("消したことに、なっていない")
	}
	if mustUnblock(t, s, a, b) {
		t.Error("2度、消したことになっている")
	}
	wantDirections(t, s, a, []domain.UserID{b}, map[domain.UserID]domain.BlockDirection{b: {BlockedBy: true}})

	mustBlock(t, s, a, b, baseTime.Add(time.Hour))
	blocked, _ := mustListBlocked(t, s, a, nil, 50)
	wantBlocked(t, blocked, b)
	if got := blocked[0].BlockedAt; !got.Equal(baseTime.Add(time.Hour)) {
		t.Errorf("ブロックし直した時点が違う: %v", got)
	}
}

// BLK-01: 確定していないブロックと重なったブロックは、先のものの確定を待ち、先の、ブロックした時点を残す。
func TestBlockWaitsForConcurrentBlock(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	whileOpen(t, s, func(tx *sqldb.Tx) error {
		_, err := tx.Exec(ctx, insertBlock, string(a), string(b), baseTime)
		return err
	}, func() {
		if err := s.Block(ctx, a, b, baseTime.Add(time.Hour)); err != nil {
			t.Errorf("同時のブロックが、失敗した: %v", err)
		}
	})
	blocked, _ := mustListBlocked(t, s, a, nil, 50)
	wantBlocked(t, blocked, b)
	if got := blocked[0].BlockedAt; !got.Equal(baseTime) {
		t.Errorf("先の、ブロックした時点が、残っていない: %v", got)
	}
}

// BLK-06: 確定していない解除と重なった解除は、先のものの確定を待ち、消したことに、ならない。
func TestUnblockWaitsForConcurrentUnblock(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	mustBlock(t, s, a, b, baseTime)
	whileOpen(t, s, func(tx *sqldb.Tx) error {
		if n, err := tx.Exec(ctx, deleteBlock, string(a), string(b)); err != nil || n != 1 {
			t.Errorf("先の解除が、消していない: %d %v", n, err)
		}
		return nil
	}, func() {
		if removed, err := s.Unblock(ctx, a, b); err != nil || removed {
			t.Errorf("後の解除の結果が違う: %v %v", removed, err)
		}
	})
}

// BLK-01、BLK-06: 同時のブロックは、どれも、エラーにならず、保管は、1つである。同時の解除のうち、消したことになるのは、1つである。
func TestBlockAndUnblockConcurrently(t *testing.T) {
	s := openTestStore(t)
	const n = 8
	// 同時になる機会を増やすために、新しい2人で、繰り返す。
	for range 10 {
		a, b, _ := newPair(t)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				if err := s.Block(ctx, a, b, baseTime.Add(time.Duration(i)*time.Second)); err != nil {
					t.Errorf("同時のブロックが、失敗した: %v", err)
				}
			})
		}
		wg.Wait()
		blocked, _ := mustListBlocked(t, s, a, nil, 50)
		wantBlocked(t, blocked, b)

		removed := make([]bool, n)
		for i := range n {
			wg.Go(func() {
				var err error
				if removed[i], err = s.Unblock(ctx, a, b); err != nil {
					t.Errorf("同時の解除が、失敗した: %v", err)
				}
			})
		}
		wg.Wait()
		count := 0
		for _, r := range removed {
			if r {
				count++
			}
		}
		if count != 1 {
			t.Errorf("消したことになった解除の数が違う: got %d, want 1", count)
		}
	}
}

// BLK-10: ブロックした時点が新しい順に、自分のブロックだけを返す。ブロックしていない利用者には、何も返さない。
func TestListBlockedOrder(t *testing.T) {
	s := openTestStore(t)
	user, a, b, c := newUser(t, "m"), newUser(t, "a"), newUser(t, "b"), newUser(t, "c")
	blocked, more := mustListBlocked(t, s, user, nil, 50)
	if len(blocked) != 0 || more {
		t.Errorf("ブロックしていない利用者の結果が違う: %d件 more=%v", len(blocked), more)
	}

	mustBlock(t, s, user, b, baseTime.Add(time.Second))
	mustBlock(t, s, user, a, baseTime.Add(3*time.Second))
	mustBlock(t, s, user, c, baseTime.Add(2*time.Second))
	// ほかの利用者のブロックと、自分へのブロックは、含まれない。
	mustBlock(t, s, a, user, baseTime.Add(4*time.Second))
	mustBlock(t, s, a, b, baseTime.Add(4*time.Second))

	blocked, more = mustListBlocked(t, s, user, nil, 50)
	wantBlocked(t, blocked, a, c, b)
	if more {
		t.Error("続きが、残っていることになっている")
	}
}

// BLK-10: 同じ時点の相手も、並びが定まる。続きは、同じ時点の途中からでも、漏れず、重ならない。
// limit 件ちょうどの場合は、残っていないことを、1件多い場合は、残っていることを返す。
func TestListBlockedPagesThroughTies(t *testing.T) {
	s := openTestStore(t)
	user := newUser(t, "m")
	const count = 5
	partners := make(map[domain.UserID]bool)
	for range count {
		partner := newUser(t, "a")
		partners[partner] = true
		mustBlock(t, s, user, partner, baseTime)
	}

	all, more := mustListBlocked(t, s, user, nil, count)
	if len(all) != count || more {
		t.Fatalf("limit 件ちょうどの結果が違う: %d件 more=%v", len(all), more)
	}
	want := make([]domain.UserID, count)
	for i, b := range all {
		want[i] = b.Partner
		delete(partners, b.Partner)
	}
	if len(partners) != 0 {
		t.Fatalf("一覧にない相手が居る: %v", partners)
	}
	again, _ := mustListBlocked(t, s, user, nil, count)
	wantBlocked(t, again, want...)
	first, more := mustListBlocked(t, s, user, nil, count-1)
	wantBlocked(t, first, want[:count-1]...)
	if !more {
		t.Error("limit より1件多いのに、残っていないことになっている")
	}

	var got []domain.BlockedPartner
	var after *domain.BlockListPosition
	for range count {
		page, more := mustListBlocked(t, s, user, after, 1)
		if len(page) != 1 || more != (len(got) < count-1) {
			t.Fatalf("%d 件の後の、続きの結果が違う: %d件 more=%v", len(got), len(page), more)
		}
		got = append(got, page...)
		position := page[0].Position()
		after = &position
	}
	wantBlocked(t, got, want...)
	if page, more := mustListBlocked(t, s, user, after, 1); len(page) != 0 || more {
		t.Errorf("最後の相手の後の結果が違う: %d件 more=%v", len(page), more)
	}
}

// BLK-10、AC-3: 位置に、ほかの利用者のブロックの値と、当たる相手の居ない値を指定しても、返すのは、自分のブロックだけである。
// 位置は、マイクロ秒まで比べる。文字列に書き出して、読み直した位置でも、同じである。
func TestListBlockedAcceptsAnyPosition(t *testing.T) {
	s := openTestStore(t)
	user, other, a, b := newUser(t, "m"), newUser(t, "n"), newUser(t, "a"), newUser(t, "b")
	mustBlock(t, s, user, a, baseTime.Add(3*time.Microsecond))
	mustBlock(t, s, user, b, baseTime.Add(time.Microsecond))
	foreign := domain.BlockedPartner{Partner: newUser(t, "c"), BlockedAt: baseTime.Add(2 * time.Microsecond)}
	mustBlock(t, s, other, foreign.Partner, foreign.BlockedAt)

	for name, tt := range map[string]struct {
		raw  string
		want []domain.UserID
	}{
		"自分の、1件目":     {domain.BlockListPosition{Partner: a, BlockedAt: baseTime.Add(3 * time.Microsecond)}.String(), []domain.UserID{b}},
		"ほかの利用者のブロック": {foreign.Position().String(), []domain.UserID{b}},
		"当たる相手が居ない":   {domain.BlockListPosition{Partner: "居ない利用者", BlockedAt: baseTime.Add(2 * time.Microsecond)}.String(), []domain.UserID{b}},
		"最も古い位置":      {"0_0", nil},
		"最も新しい位置":     {"9999999999999999_zzzz", []domain.UserID{a, b}},
	} {
		t.Run(name, func(t *testing.T) {
			after, err := domain.ParseBlockListPosition(tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			blocked, more := mustListBlocked(t, s, user, &after, 50)
			wantBlocked(t, blocked, tt.want...)
			if more {
				t.Error("続きが、残っていることになっている")
			}
		})
	}
}

// ブロックの向きを、見る側から見た値で、まとめて返す。ブロックのない相手と、指定していない相手は、含まない。
func TestDirections(t *testing.T) {
	s := openTestStore(t)
	user, blocking, blockedBy, both, none, unasked :=
		newUser(t, "m"), newUser(t, "a"), newUser(t, "z"), newUser(t, "b"), newUser(t, "c"), newUser(t, "d")
	mustBlock(t, s, user, blocking, baseTime)
	mustBlock(t, s, blockedBy, user, baseTime)
	mustBlock(t, s, user, both, baseTime)
	mustBlock(t, s, both, user, baseTime)
	mustBlock(t, s, user, unasked, baseTime)
	mustBlock(t, s, unasked, user, baseTime)
	// 見る側に関わらないブロックは、影響しない。
	mustBlock(t, s, blocking, none, baseTime)

	wantDirections(t, s, user, []domain.UserID{none, both, blocking, both, blockedBy}, map[domain.UserID]domain.BlockDirection{
		blocking:  {Blocking: true},
		blockedBy: {BlockedBy: true},
		both:      {Blocking: true, BlockedBy: true},
	})
	wantDirections(t, s, user, []domain.UserID{none}, map[domain.UserID]domain.BlockDirection{})
	wantDirections(t, s, user, nil, map[domain.UserID]domain.BlockDirection{})
}

// BLK-10: 指定した利用者のうち、会話が成立している相手だけを、利用者が、2人のうちの、先の側でも、後の側でも、1度ずつ返す。
func TestEstablishedAmong(t *testing.T) {
	s := openTestStore(t)
	user, low, high, unasked, stranger := newUser(t, "m"), newUser(t, "a"), newUser(t, "z"), newUser(t, "b"), newUser(t, "c")
	saveAt(t, s, user, low, baseTime)
	saveAt(t, s, high, user, baseTime)
	saveAt(t, s, user, unasked, baseTime)
	saveAt(t, s, low, stranger, baseTime)

	for name, tt := range map[string]struct{ others, want []domain.UserID }{
		"成立している相手と、していない相手": {[]domain.UserID{stranger, high, low}, []domain.UserID{low, high}},
		"重なっている":       {[]domain.UserID{low, low}, []domain.UserID{low}},
		"成立している相手が居ない": {[]domain.UserID{stranger}, nil},
		"空":            {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.EstablishedAmong(ctx, user, tt.others)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// BLK-07、BLK-11: ドメインが受け付ける値は、どれも、保管先が、文字列として受け取れる。受け取れない値は、ドメインが退ける。
func TestStoreAcceptsParsedUserIDs(t *testing.T) {
	s := openTestStore(t)
	user := newUser(t, "a")
	pass := func(raw string) error {
		_, unblock := s.Unblock(ctx, user, domain.UserID(raw))
		_, _, list := s.ListBlocked(ctx, user, &domain.BlockListPosition{Partner: domain.UserID(raw), BlockedAt: baseTime}, 1)
		if (unblock == nil) != (list == nil) {
			t.Errorf("%q の結果が、操作で異なる: %v %v", raw, unblock, list)
		}
		return unblock
	}

	// 保管先が、受け取らない値。
	for _, raw := range []string{"\x00", "a\x00b", "\xff", "a\xe3\x81", "\xed\xa0\x80", "\xf4\x90\x80\x80", "\xc0\x80"} {
		if pass(raw) == nil {
			t.Errorf("保管先が、%q を受け取った", raw)
		}
		if _, err := domain.ParseUserID(raw); err == nil {
			t.Errorf("保管先が受け取らない %q を、退けていない", raw)
		}
	}
	// 1文字の値。符号化の長さの境と、文字に割り当てられていない値を含む。
	chars := []rune{0x7ff, 0x800, 0xd7ff, 0xe000, 0xfdd0, 0xfffd, 0xfffe, 0xffff, 0x10000, 0x10ffff}
	for r := rune(1); r < 0x100; r++ {
		chars = append(chars, r)
	}
	for _, r := range chars {
		raw := string(r)
		if _, err := domain.ParseUserID(raw); err != nil {
			continue
		}
		if err := pass(raw); err != nil {
			t.Errorf("ドメインが受け付ける %U を、保管先が受け取らない: %v", r, err)
		}
	}
}

// CMN-04: 処理の失敗のエラーの文面に、入力の値を含めない。
func TestBlockErrorsDoNotContainInput(t *testing.T) {
	s := openTestStore(t)
	a, b, _ := newPair(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, unblock := s.Unblock(ctx, a, b)
	_, _, first := s.ListBlocked(ctx, a, nil, 50)
	_, _, next := s.ListBlocked(ctx, a, &domain.BlockListPosition{Partner: b, BlockedAt: baseTime}, 50)
	_, directions := s.Directions(ctx, a, []domain.UserID{b})
	_, established := s.EstablishedAmong(ctx, a, []domain.UserID{b})
	for i, err := range []error{s.Block(ctx, a, b, baseTime), unblock, first, next, directions, established} {
		if err == nil {
			t.Fatalf("%d 番目が、失敗しなかった", i)
		}
		if strings.Contains(err.Error(), string(a)) || strings.Contains(err.Error(), string(b)) {
			t.Errorf("%d 番目のエラーの文面が、入力の値を含む", i)
		}
	}
}
