package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// fakeSessions は、出力ポート Sessions の、偽の実装。
type fakeSessions struct {
	outport.Sessions
	events    *[]string
	errs      map[string]error
	deletedAt []time.Time
}

func (f *fakeSessions) DeleteExpiredSessions(_ context.Context, now time.Time) error {
	*f.events = append(*f.events, "DeleteExpiredSessions")
	f.deletedAt = append(f.deletedAt, now)
	return f.errs["DeleteExpiredSessions"]
}

// AUTH-10: 期限を過ぎたものを、同じ時刻で、すべて消す。1つが失敗しても、残りを行い、失敗を、それぞれ記録する。
func TestPurgeExpired(t *testing.T) {
	for name, failing := range map[string][]string{
		"失敗しない":       nil,
		"申し込みで失敗する":   {"DeleteExpiredApplications"},
		"ログイン状態で失敗する": {"DeleteExpiredSessions"},
		"両方で失敗する":     {"DeleteExpiredApplications", "DeleteExpiredSessions"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			sessions := &fakeSessions{events: &f.events, errs: f.accounts.errs}
			var recorded []outport.Event
			for _, op := range failing {
				f.accounts.errs[op] = errInjected
				recorded = append(recorded, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "purge_expired"})
			}
			err := NewPurgeExpired(f.accounts, sessions, f.limiter, f.log, f.clock).Execute(context.Background(), inport.PurgeExpiredInput{})
			if failing == nil && err != nil {
				t.Fatal(err)
			}
			if failing != nil {
				wantFailure(t, err)
			}
			wantEvents(t, f.events, "DeleteExpiredApplications", "DeleteExpiredSessions")
			for _, at := range [][]time.Time{f.accounts.deletedAt, sessions.deletedAt, f.limiter.purgedAt} {
				if len(at) != 1 || !at[0].Equal(f.now) {
					t.Errorf("渡した時刻が違う: %v", at)
				}
			}
			wantRecorded(t, f.log, recorded...)
		})
	}
}
