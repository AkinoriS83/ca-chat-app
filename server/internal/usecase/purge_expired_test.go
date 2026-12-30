package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// AUTH-10、AUTH-29、AUTH-50: 期限を過ぎたものを、同じ時刻で、すべて消す。1つが失敗しても、残りを行い、失敗を、それぞれ記録する。
func TestPurgeExpired(t *testing.T) {
	for name, failing := range map[string][]string{
		"失敗しない":       nil,
		"申し込みで失敗する":   {"DeleteExpiredApplications"},
		"再設定で失敗する":    {"DeleteExpiredResetApplications"},
		"連絡先の変更で失敗する": {"DeleteExpiredContactChanges"},
		"ログイン状態で失敗する": {"DeleteExpiredSessions"},
		"すべてで失敗する":    {"DeleteExpiredApplications", "DeleteExpiredResetApplications", "DeleteExpiredContactChanges", "DeleteExpiredSessions"},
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
			wantEvents(t, f.events, "DeleteExpiredApplications", "DeleteExpiredResetApplications", "DeleteExpiredContactChanges", "DeleteExpiredSessions")
			for _, at := range [][]time.Time{f.accounts.deletedAt[:1], f.accounts.deletedAt[1:2], f.accounts.deletedAt[2:], f.sessions.deletedAt, f.limiter.purgedAt} {
				if len(at) != 1 || !at[0].Equal(f.now) {
					t.Errorf("渡した時刻が違う: %v", at)
				}
			}
			wantRecorded(t, f.log, recorded...)
		})
	}
}
