package pgstore

import (
	"context"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ブロックの、表の定義。利用者の表を、参照しない。会話の表と、揃えている。
const (
	createBlocks = `
CREATE TABLE IF NOT EXISTS blocks (
  blocker_id TEXT        NOT NULL,
  blocked_id TEXT        NOT NULL,
  blocked_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (blocker_id, blocked_id)        -- 同じ相手へのブロックを、1つにする(BLK-01)。向きも、この索引で引く
)`

	// ブロックしている相手の一覧の、並びの索引(BLK-10)。
	createBlocksIndex = `CREATE INDEX IF NOT EXISTS blocks_blocker_blocked_at ON blocks (blocker_id, blocked_at, blocked_id)`
)

// ブロックの、問い合わせの文。ブロックの向きによって、行を絞らず、項目を隠さない(ADR-0021)。
const (
	// 制約に当たれば(既にブロックしていれば)、何もしない。
	insertBlock = `
INSERT INTO blocks (blocker_id, blocked_id, blocked_at) VALUES ($1, $2, $3)
ON CONFLICT (blocker_id, blocked_id) DO NOTHING`

	deleteBlock = `DELETE FROM blocks WHERE blocker_id = $1 AND blocked_id = $2`

	selectFirstBlocked = `
SELECT blocked_id, blocked_at FROM blocks
WHERE blocker_id = $1
ORDER BY blocked_at DESC, blocked_id DESC LIMIT $2`

	selectBlockedAfter = `
SELECT blocked_id, blocked_at FROM blocks
WHERE blocker_id = $1 AND (blocked_at, blocked_id) < ($2, $3)
ORDER BY blocked_at DESC, blocked_id DESC LIMIT $4`

	// 見る側がブロックした行と、相手の集まりのいずれかが、見る側をブロックした行。2つ目の項目は、見る側がブロックした行かを示す。
	// どちらも、ブロックした側を指定して引く。相手の側からだけ引く文では、索引を使えず、表の全件を読む(ADR-0004「帰結」)。
	selectDirections = `
SELECT blocked_id, TRUE FROM blocks WHERE blocker_id = $1 AND blocked_id = ANY($2)
UNION ALL
SELECT blocker_id, FALSE FROM blocks WHERE blocker_id = ANY($2) AND blocked_id = $1`
)

var _ outport.Blocks = (*Store)(nil)

// Block は、ブロックを保管する。約束は、outport.Blocks にある。
func (s *Store) Block(ctx context.Context, blocker, blocked domain.UserID, at time.Time) error {
	if _, err := s.db.Exec(ctx, insertBlock, string(blocker), string(blocked), at); err != nil {
		return fmt.Errorf("pgstore: ブロックを保管できなかった: %w", err)
	}
	return nil
}

// Unblock は、ブロックの保管を消す。約束は、outport.Blocks にある。
func (s *Store) Unblock(ctx context.Context, blocker, blocked domain.UserID) (bool, error) {
	deleted, err := s.db.Exec(ctx, deleteBlock, string(blocker), string(blocked))
	if err != nil {
		return false, fmt.Errorf("pgstore: ブロックの保管を消せなかった: %w", err)
	}
	return deleted > 0, nil
}

// ListBlocked は、ブロックしている相手を、一覧の並びで返す。約束は、outport.Blocks にある。
func (s *Store) ListBlocked(ctx context.Context, blocker domain.UserID, after *domain.BlockListPosition, limit int) ([]domain.BlockedPartner, bool, error) {
	var blocked []domain.BlockedPartner
	each := func(scan func(dest ...any) error) error {
		var (
			partner string
			at      time.Time
		)
		if err := scan(&partner, &at); err != nil {
			return err
		}
		blocked = append(blocked, domain.BlockedPartner{Partner: domain.UserID(partner), BlockedAt: at.UTC()})
		return nil
	}

	// limit より1件多く引いて、より後ろの相手が、残っているかを決める。
	var err error
	if after == nil {
		err = s.db.Query(ctx, each, selectFirstBlocked, string(blocker), limit+1)
	} else {
		err = s.db.Query(ctx, each, selectBlockedAfter, string(blocker), after.BlockedAt, string(after.Partner), limit+1)
	}
	if err != nil {
		return nil, false, fmt.Errorf("pgstore: ブロックしている相手の一覧を、引けなかった: %w", err)
	}

	more := len(blocked) > limit
	if more {
		blocked = blocked[:limit]
	}
	return blocked, more, nil
}

// Directions は、見る側と、相手のそれぞれとの間の、ブロックの向きを返す。約束は、outport.Blocks にある。
func (s *Store) Directions(ctx context.Context, viewer domain.UserID, others []domain.UserID) (map[domain.UserID]domain.BlockDirection, error) {
	directions := make(map[domain.UserID]domain.BlockDirection)
	each := func(scan func(dest ...any) error) error {
		var (
			other    string
			byViewer bool
		)
		if err := scan(&other, &byViewer); err != nil {
			return err
		}
		direction := directions[domain.UserID(other)]
		if byViewer {
			direction.Blocking = true
		} else {
			direction.BlockedBy = true
		}
		directions[domain.UserID(other)] = direction
		return nil
	}
	if err := s.db.Query(ctx, each, selectDirections, string(viewer), rawUserIDs(others)); err != nil {
		return nil, fmt.Errorf("pgstore: ブロックの向きを、引けなかった: %w", err)
	}
	return directions, nil
}
