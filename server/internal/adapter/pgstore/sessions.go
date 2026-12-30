package pgstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ログイン状態の、表の定義。
const (
	createSessions = `
CREATE TABLE IF NOT EXISTS sessions (
  id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  token_hash BYTEA NOT NULL,
  user_id    UUID NOT NULL REFERENCES users (id),
  expires_at TIMESTAMPTZ NOT NULL
)`

	// 重複を許さない制約は、置かない。計算した値は、256ビットの乱数から作るため、重ならない。
	createSessionsIndex = `CREATE INDEX IF NOT EXISTS sessions_token_hash ON sessions (token_hash)`

	// 利用者のログイン状態を、まとめて除く文のための索引。
	createSessionsUserIndex = `CREATE INDEX IF NOT EXISTS sessions_user_id ON sessions (user_id)`
)

// ログイン状態の、問い合わせの文。
const (
	selectSession = `SELECT id, user_id, expires_at FROM sessions WHERE token_hash = $1`

	// 利用者の行に、共有の排他を取る。秘密の書き換えは、この排他が解かれるまで待つ。確定していない書き換えがあれば、
	// それを待ち、書き換えた後の値で、条件を評価し直す(ADR-0014)。
	lockUserWithSecret = `SELECT 1 FROM users WHERE id = $1 AND secret = $2 FOR SHARE`

	insertSession = `
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)
RETURNING id, expires_at`

	deleteSession = `DELETE FROM sessions WHERE id = $1`

	deleteExpiredSessions = `DELETE FROM sessions WHERE expires_at <= $1`
)

var _ outport.Sessions = (*Store)(nil)

// FindSession は、資格の計算した値に当たるログイン状態を返す。
func (s *Store) FindSession(ctx context.Context, token domain.TokenHash) (domain.Session, bool, error) {
	var (
		id, user  string
		expiresAt time.Time
	)
	found, err := s.db.QueryRow(ctx, selectSession, token[:]).Scan(&id, &user, &expiresAt)
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("pgstore: ログイン状態を引けなかった: %w", err)
	}
	if !found {
		return domain.Session{}, false, nil
	}
	return domain.Session{ID: domain.RestoreSessionID(id), User: domain.UserID(user), ExpiresAt: expiresAt.UTC()}, true, nil
}

// errNotCreated は、ログイン状態を作らなかったことを、トランザクションの外へ伝え、取り消させる。
var errNotCreated = errors.New("pgstore: ログイン状態を作らなかった")

// ReplaceSession は、秘密が一致する場合に、old があれば、除き、新しいログイン状態を作る。約束は、outport.Sessions にある。
//
// 利用者の行の排他を、ログイン状態の行に触れる文より、先に取る。秘密を置き換える操作と、取る順を揃えるためである(ADR-0014)。
func (s *Store) ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expected domain.StoredSecret, expiresAt time.Time) (domain.Session, bool, error) {
	var (
		id     string
		stored time.Time
	)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		var one int
		current, err := tx.QueryRow(ctx, lockUserWithSecret, string(user), expected.String()).Scan(&one)
		if err != nil {
			return fmt.Errorf("pgstore: 利用者の秘密を確かめられなかった: %w", err)
		}
		if !current {
			return errNotCreated
		}
		if old != nil {
			if _, err := tx.Exec(ctx, deleteSession, old.String()); err != nil {
				return fmt.Errorf("pgstore: 以前のログイン状態を除けなかった: %w", err)
			}
		}
		found, err := tx.QueryRow(ctx, insertSession, token[:], string(user), expiresAt).Scan(&id, &stored)
		if err != nil {
			return fmt.Errorf("pgstore: ログイン状態を保管できなかった: %w", err)
		}
		if !found {
			return errors.New("pgstore: 保管したログイン状態が、返らない")
		}
		return nil
	})
	if errors.Is(err, errNotCreated) {
		return domain.Session{}, false, nil
	}
	if err != nil {
		return domain.Session{}, false, err
	}
	return domain.Session{ID: domain.RestoreSessionID(id), User: user, ExpiresAt: stored.UTC()}, true, nil
}

// DeleteSession は、ログイン状態を除く。既にない場合も、エラーにしない。
func (s *Store) DeleteSession(ctx context.Context, id domain.SessionID) error {
	if _, err := s.db.Exec(ctx, deleteSession, id.String()); err != nil {
		return fmt.Errorf("pgstore: ログイン状態を除けなかった: %w", err)
	}
	return nil
}

// DeleteExpiredSessions は、期限が、now 以前のログイン状態を、すべて除く。
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.Exec(ctx, deleteExpiredSessions, now); err != nil {
		return fmt.Errorf("pgstore: 期限を過ぎたログイン状態を除けなかった: %w", err)
	}
	return nil
}
