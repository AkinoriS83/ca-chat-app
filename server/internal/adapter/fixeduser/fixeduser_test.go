package fixeduser

import (
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// AUTH-01: 固定ユーザーは、3人である。
func TestFixedUsers(t *testing.T) {
	d := New()
	for _, id := range []domain.UserID{"alice", "bob", "carol"} {
		if !d.Exists(id) {
			t.Errorf("固定ユーザー %q が、居ない", id)
		}
	}
	if len(ids) != 3 {
		t.Errorf("固定ユーザーの数が違う: got %d, want 3", len(ids))
	}
}

// AUTH-03、CNV-04: 固定ユーザーに当たらない識別子は、居ない。表記の違う識別子と、表示名を含む。
func TestUnknownUsers(t *testing.T) {
	d := New()
	for _, id := range []domain.UserID{"", "dave", "Alice", "ALICE", "alice ", " alice", "alice\n", "Bob", "Carol"} {
		if d.Exists(id) {
			t.Errorf("%q が、居ることになっている", id)
		}
	}
}
