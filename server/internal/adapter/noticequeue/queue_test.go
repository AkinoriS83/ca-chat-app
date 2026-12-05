package noticequeue

import (
	"context"
	"sync"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

func notice(source string) domain.PendingNotice {
	return domain.PendingNotice{Kind: domain.NoticeSecretReset, Contact: domain.RestoreContact("a@example.com"), Source: source}
}

// ADR-043: 預かった順に、1件ずつ取り出す。なければ、偽を返す。
func TestQueue_HoldAndTakeInOrder(t *testing.T) {
	ctx := context.Background()
	q := NewQueue()
	if _, found := q.Take(ctx); found {
		t.Fatal("空の列から、取り出せた")
	}
	for _, s := range []string{"1", "2", "3"} {
		if !q.Hold(ctx, notice(s)) {
			t.Fatal("預からなかった")
		}
	}
	for _, want := range []string{"1", "2", "3"} {
		got, found := q.Take(ctx)
		if !found || got != notice(want) {
			t.Fatalf("取り出したものが違う: %+v, %v", got, found)
		}
	}
	if _, found := q.Take(ctx); found {
		t.Fatal("取り出した後に、残った")
	}
}

// ADR-043: 預かる数が、上限に達していれば、預からない。取り出せば、また預かる。
func TestQueue_Capacity(t *testing.T) {
	ctx := context.Background()
	if Capacity != 100 {
		t.Fatalf("上限が違う: %d", Capacity)
	}
	q := newQueue(2)
	if !q.Hold(ctx, notice("1")) || !q.Hold(ctx, notice("2")) {
		t.Fatal("上限までを、預からなかった")
	}
	if q.Hold(ctx, notice("3")) {
		t.Fatal("上限を超えて、預かった")
	}
	q.Take(ctx)
	if !q.Hold(ctx, notice("4")) {
		t.Fatal("取り出した後に、預からなかった")
	}
}

// 預けることと、取り出すことを、並行に行っても、失われず、重ならない。
func TestQueue_Concurrent(t *testing.T) {
	ctx := context.Background()
	q := NewQueue()
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Hold(ctx, notice("x"))
		}()
	}
	wg.Wait()
	taken := 0
	for {
		if _, found := q.Take(ctx); !found {
			break
		}
		taken++
	}
	if taken != 50 {
		t.Fatalf("取り出した数が違う: %d", taken)
	}
}
