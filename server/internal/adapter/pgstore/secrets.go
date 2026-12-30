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

// 再設定の申し込みの、表の定義。
const (
	createResetApplications = `
CREATE TABLE IF NOT EXISTS reset_applications (
  user_id    UUID PRIMARY KEY REFERENCES users (id),   -- 利用者ごとに、1つ(AUTH-28)
  token_hash BYTEA NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
)`

	// 重複を許さない制約は、置かない。計算した値は、256ビットの乱数から作るため、重ならない。
	createResetApplicationsIndex = `CREATE INDEX IF NOT EXISTS reset_applications_token_hash ON reset_applications (token_hash)`
)

// 再設定の申し込みと、秘密の置き換えの、問い合わせの文。
const (
	selectSecretByID = `SELECT secret FROM users WHERE id = $1`

	// 利用者の行に、連絡先が一致する条件と、共有の排他を付けて読み、当たった場合にだけ、保管する。連絡先の書き換えは、
	// この排他が解かれるまで待つ。確定していない書き換えがあれば、それを待ち、書き換えた後の値で、条件を評価し直す(ADR-0014)。
	// 同じ利用者の申し込みが、既にあれば、置き換える。
	upsertResetApplication = `
INSERT INTO reset_applications (user_id, token_hash, expires_at)
SELECT id, $3, $4 FROM users WHERE id = $1 AND contact = $2 FOR SHARE
ON CONFLICT (user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at`

	selectResetApplication = `
SELECT u.id, u.contact, u.secret, r.expires_at
FROM reset_applications r JOIN users u ON u.id = r.user_id
WHERE r.token_hash = $1`

	selectResetApplicationExists = `SELECT 1 FROM reset_applications WHERE token_hash = $1`

	// 同時に、同じ行を除こうとしたトランザクションは、先のものが終わるまで待ち、先のものが確定すれば、除けない。
	deleteResetApplication = `DELETE FROM reset_applications WHERE token_hash = $1`

	deleteResetApplicationOfUser = `DELETE FROM reset_applications WHERE user_id = $1`

	// 資格に当たる申し込みの利用者の秘密を書き換える。申し込みが、ない場合は、当たらない。
	updateSecretByReset = `
UPDATE users SET secret = $3
WHERE id = (SELECT user_id FROM reset_applications WHERE token_hash = $1) AND secret = $2
RETURNING id`

	// 同時に、同じ行を書き換えようとしたトランザクションは、先のものが終わるまで待ち、書き換えた後の値で、条件を評価し直す。
	updateSecret = `UPDATE users SET secret = $3 WHERE id = $1 AND secret = $2`

	selectSessionOfUser = `SELECT 1 FROM sessions WHERE id = $1 AND user_id = $2`

	deleteSessionsOfUser = `DELETE FROM sessions WHERE user_id = $1 RETURNING id`

	deleteOtherSessionsOfUser = `DELETE FROM sessions WHERE user_id = $1 AND id <> $2 RETURNING id`

	deleteExpiredResetApplications = `DELETE FROM reset_applications WHERE expires_at <= $1`
)

// errNotReplaced は、秘密を置き換えなかったことを、トランザクションの外へ伝え、取り消させる。
var errNotReplaced = errors.New("pgstore: 秘密を置き換えなかった")

// FindSecretByID は、識別子の利用者の、保管した秘密の値を返す。
func (s *Store) FindSecretByID(ctx context.Context, id domain.UserID) (domain.StoredSecret, bool, error) {
	var secret string
	found, err := s.db.QueryRow(ctx, selectSecretByID, string(id)).Scan(&secret)
	if err != nil {
		return domain.StoredSecret{}, false, fmt.Errorf("pgstore: 利用者の秘密を引けなかった: %w", err)
	}
	if !found {
		return domain.StoredSecret{}, false, nil
	}
	return domain.RestoreStoredSecret(secret), true, nil
}

// SaveResetApplication は、連絡先が一致する場合に、再設定の申し込みを保管する。約束は、outport.Accounts にある。
func (s *Store) SaveResetApplication(ctx context.Context, user domain.UserID, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) (bool, error) {
	saved, err := s.db.Exec(ctx, upsertResetApplication, string(user), contact.String(), token[:], expiresAt)
	if err != nil {
		return false, fmt.Errorf("pgstore: 再設定の申し込みを保管できなかった: %w", err)
	}
	return saved == 1, nil
}

// FindResetApplication は、資格の計算した値に当たる、再設定の申し込みと、その利用者の、保管した秘密の値を返す。
func (s *Store) FindResetApplication(ctx context.Context, token domain.TokenHash) (domain.ResetApplication, domain.StoredSecret, bool, error) {
	var (
		user, contact, secret string
		expiresAt             time.Time
	)
	found, err := s.db.QueryRow(ctx, selectResetApplication, token[:]).Scan(&user, &contact, &secret, &expiresAt)
	if err != nil {
		return domain.ResetApplication{}, domain.StoredSecret{}, false, fmt.Errorf("pgstore: 再設定の申し込みを引けなかった: %w", err)
	}
	if !found {
		return domain.ResetApplication{}, domain.StoredSecret{}, false, nil
	}
	reset := domain.ResetApplication{User: domain.UserID(user), Contact: domain.RestoreContact(contact), ExpiresAt: expiresAt.UTC()}
	return reset, domain.RestoreStoredSecret(secret), true, nil
}

// CompleteReset は、秘密を置き換え、再設定の申し込みを除き、すべてのログイン状態を除く。約束は、outport.Accounts にある。
//
// 利用者の行を書き換えるのは、再設定の申し込みを除く文と、ログイン状態の行に触れる文より、先である(ADR-0014)。
// 書き換えを待つ間に、連絡先の置き換えか、同じ資格による、別の完了が、先に確定していれば、申し込みを除けない。
func (s *Store) CompleteReset(ctx context.Context, token domain.TokenHash, expected, replacement domain.StoredSecret) (outport.SecretReplacement, error) {
	return s.replaceSecret(ctx, func(tx *sqldb.Tx) (outport.SecretReplacement, error) {
		var user string
		updated, err := tx.QueryRow(ctx, updateSecretByReset, token[:], expected.String(), replacement.String()).Scan(&user)
		if err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 秘密を書き換えられなかった: %w", err)
		}
		if !updated {
			var one int
			found, err := tx.QueryRow(ctx, selectResetApplicationExists, token[:]).Scan(&one)
			if err != nil {
				return outport.SecretReplacement{}, fmt.Errorf("pgstore: 再設定の申し込みを引けなかった: %w", err)
			}
			if !found {
				return outport.SecretReplacement{Result: outport.SecretTargetGone}, nil
			}
			return outport.SecretReplacement{Result: outport.SecretStale}, nil
		}
		deleted, err := tx.Exec(ctx, deleteResetApplication, token[:])
		if err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 再設定の申し込みを除けなかった: %w", err)
		}
		if deleted == 0 {
			return outport.SecretReplacement{Result: outport.SecretTargetGone}, nil
		}
		var removed []domain.SessionID
		if err := tx.Query(ctx, collectSessionIDs(&removed), deleteSessionsOfUser, user); err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 利用者のログイン状態を除けなかった: %w", err)
		}
		return outport.SecretReplacement{Result: outport.SecretReplaced, Removed: removed}, nil
	})
}

// ChangeSecret は、秘密を置き換え、keep を除く、すべてのログイン状態を除く。約束は、outport.Accounts にある。
//
// 利用者の行を書き換えるのは、ログイン状態の行に触れる文より、先である(ADR-0014)。
func (s *Store) ChangeSecret(ctx context.Context, user domain.UserID, keep domain.SessionID, expected, replacement domain.StoredSecret) (outport.SecretReplacement, error) {
	return s.replaceSecret(ctx, func(tx *sqldb.Tx) (outport.SecretReplacement, error) {
		updated, err := tx.Exec(ctx, updateSecret, string(user), expected.String(), replacement.String())
		if err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 秘密を書き換えられなかった: %w", err)
		}
		if updated == 0 {
			return outport.SecretReplacement{Result: outport.SecretStale}, nil
		}
		var one int
		found, err := tx.QueryRow(ctx, selectSessionOfUser, keep.String(), string(user)).Scan(&one)
		if err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 操作した端末のログイン状態を引けなかった: %w", err)
		}
		if !found {
			return outport.SecretReplacement{Result: outport.SecretTargetGone}, nil
		}
		var removed []domain.SessionID
		if err := tx.Query(ctx, collectSessionIDs(&removed), deleteOtherSessionsOfUser, string(user), keep.String()); err != nil {
			return outport.SecretReplacement{}, fmt.Errorf("pgstore: 利用者のログイン状態を除けなかった: %w", err)
		}
		return outport.SecretReplacement{Result: outport.SecretReplaced, Removed: removed}, nil
	})
}

// replaceSecret は、fn を、1つのトランザクションの中で呼ぶ。結果が、SecretReplaced でなければ、取り消してから、結果を返す。
func (s *Store) replaceSecret(ctx context.Context, fn func(tx *sqldb.Tx) (outport.SecretReplacement, error)) (outport.SecretReplacement, error) {
	var replacement outport.SecretReplacement
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		var err error
		if replacement, err = fn(tx); err != nil {
			return err
		}
		if replacement.Result != outport.SecretReplaced {
			return errNotReplaced
		}
		return nil
	})
	if err != nil && !errors.Is(err, errNotReplaced) {
		return outport.SecretReplacement{}, err
	}
	return replacement, nil
}

// DeleteExpiredResetApplications は、期限が、now 以前の、再設定の申し込みを、すべて除く。
func (s *Store) DeleteExpiredResetApplications(ctx context.Context, now time.Time) error {
	if _, err := s.db.Exec(ctx, deleteExpiredResetApplications, now); err != nil {
		return fmt.Errorf("pgstore: 期限を過ぎた、再設定の申し込みを除けなかった: %w", err)
	}
	return nil
}

// collectSessionIDs は、Query の each として、ログイン状態の識別子を集める。
func collectSessionIDs(ids *[]domain.SessionID) func(scan func(dest ...any) error) error {
	return func(scan func(dest ...any) error) error {
		var id string
		if err := scan(&id); err != nil {
			return err
		}
		*ids = append(*ids, domain.RestoreSessionID(id))
		return nil
	}
}
