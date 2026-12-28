package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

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
			var recorded []outport.Event
			for _, op := range failing {
				f.accounts.errs[op], f.sessions.errs[op] = errInjected, errInjected
				recorded = append(recorded, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "purge_expired"})
			}
			err := NewPurgeExpired(f.accounts, f.sessions, f.limiter, f.log, f.clock).Execute(context.Background(), inport.PurgeExpiredInput{})
			if failing == nil && err != nil {
				t.Fatal(err)
			}
			if failing != nil {
				wantFailure(t, err)
			}
			wantEvents(t, f.events, "DeleteExpiredApplications", "DeleteExpiredSessions")
			for _, at := range [][]time.Time{f.accounts.deletedAt, f.sessions.deletedAt, f.limiter.purgedAt} {
				if len(at) != 1 || !at[0].Equal(f.now) {
					t.Errorf("渡した時刻が違う: %v", at)
				}
			}
			wantRecorded(t, f.log, recorded...)
		})
	}
}
