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
)

// ログイン状態の、問い合わせの文。
const (
	selectSession = `SELECT id, user_id, expires_at FROM sessions WHERE token_hash = $1`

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

// ReplaceSession は、old があれば、除き、新しいログイン状態を作る。約束は、outport.Sessions にある。
func (s *Store) ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expiresAt time.Time) (domain.Session, error) {
	var (
		id     string
		stored time.Time
	)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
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
	if err != nil {
		return domain.Session{}, err
	}
	return domain.Session{ID: domain.RestoreSessionID(id), User: user, ExpiresAt: stored.UTC()}, nil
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
