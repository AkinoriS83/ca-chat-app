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

// 連絡先の変更の申し込みの、表の定義。申し込みを引く文は、どれも、利用者を指定するため、資格の計算した値の索引を、置かない。
const createContactChanges = `
CREATE TABLE IF NOT EXISTS contact_changes (
  user_id     UUID PRIMARY KEY REFERENCES users (id),   -- 利用者ごとに、1つ(AUTH-49)
  token_hash  BYTEA NOT NULL,
  new_contact TEXT NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL
)`

// 連絡先の変更の申し込みと、連絡先の置き換えの、問い合わせの文。
const (
	// 同じ利用者の申し込みが、既にあれば、置き換える。
	upsertContactChange = `
INSERT INTO contact_changes (user_id, token_hash, new_contact, expires_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE
SET token_hash = EXCLUDED.token_hash, new_contact = EXCLUDED.new_contact, expires_at = EXCLUDED.expires_at`

	deleteContactChangeOfUser = `DELETE FROM contact_changes WHERE user_id = $1`

	selectContactChange = `SELECT new_contact, expires_at FROM contact_changes WHERE user_id = $1 AND token_hash = $2`

	// 同時に、同じ行を除こうとしたトランザクションは、先のものが終わるまで待ち、先のものが確定すれば、除けない。
	deleteContactChange = `DELETE FROM contact_changes WHERE user_id = $1 AND token_hash = $2 RETURNING new_contact`

	updateContact = `UPDATE users SET contact = $2 WHERE id = $1 RETURNING id`

	deleteExpiredContactChanges = `DELETE FROM contact_changes WHERE expires_at <= $1`
)

// errContactNotReplaced は、連絡先を置き換えなかったことを、トランザクションの外へ伝え、取り消させる。
var errContactNotReplaced = errors.New("pgstore: 連絡先を置き換えなかった")

// SaveContactChange は、利用者の、連絡先の変更の申し込みを保管する。約束は、outport.Accounts にある。
func (s *Store) SaveContactChange(ctx context.Context, user domain.UserID, newContact domain.Contact, token domain.TokenHash, expiresAt time.Time) error {
	if _, err := s.db.Exec(ctx, upsertContactChange, string(user), token[:], newContact.String(), expiresAt); err != nil {
		return fmt.Errorf("pgstore: 連絡先の変更の申し込みを保管できなかった: %w", err)
	}
	return nil
}

// DeleteContactChange は、利用者の、連絡先の変更の申し込みを除く。ない場合も、エラーにしない。
func (s *Store) DeleteContactChange(ctx context.Context, user domain.UserID) error {
	if _, err := s.db.Exec(ctx, deleteContactChangeOfUser, string(user)); err != nil {
		return fmt.Errorf("pgstore: 連絡先の変更の申し込みを除けなかった: %w", err)
	}
	return nil
}

// FindContactChange は、資格の計算した値と、利用者の、両方に当たる申し込みを返す。
func (s *Store) FindContactChange(ctx context.Context, user domain.UserID, token domain.TokenHash) (domain.ContactChange, bool, error) {
	var (
		newContact string
		expiresAt  time.Time
	)
	found, err := s.db.QueryRow(ctx, selectContactChange, string(user), token[:]).Scan(&newContact, &expiresAt)
	if err != nil {
		return domain.ContactChange{}, false, fmt.Errorf("pgstore: 連絡先の変更の申し込みを引けなかった: %w", err)
	}
	if !found {
		return domain.ContactChange{}, false, nil
	}
	return domain.ContactChange{User: user, NewContact: domain.RestoreContact(newContact), ExpiresAt: expiresAt.UTC()}, true, nil
}

// ReplaceContact は、申し込みを除き、利用者の連絡先を置き換え、再設定の申し込みを除く。約束は、outport.Accounts にある。
//
// 文の順を、変えない(ADR-0014)。連絡先の変更の申し込みを、先に除くのは、その保管と重なっても、デッドロックにならないようにする
// ためである。再設定の申し込みを、利用者の行を書き換えた後に除くのは、書き換えが待った保管の、申し込みも、除くためである。
func (s *Store) ReplaceContact(ctx context.Context, user domain.UserID, token domain.TokenHash) (outport.ContactReplaceResult, error) {
	var result outport.ContactReplaceResult
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		var newContact string
		found, err := tx.QueryRow(ctx, deleteContactChange, string(user), token[:]).Scan(&newContact)
		if err != nil {
			return fmt.Errorf("pgstore: 連絡先の変更の申し込みを除けなかった: %w", err)
		}
		if !found {
			result = outport.ContactChangeGone
			return errContactNotReplaced
		}
		var id string
		updated, conflict, err := tx.QueryRow(ctx, updateContact, string(user), newContact).ScanUnique(&id)
		if err != nil {
			return fmt.Errorf("pgstore: 連絡先を書き換えられなかった: %w", err)
		}
		if conflict {
			// 続く文は、受け付けられない。申し込みを残すためにも、取り消す。
			result = outport.ContactTaken
			return errContactNotReplaced
		}
		if !updated {
			return errUserMissing
		}
		if _, err := tx.Exec(ctx, deleteResetApplicationOfUser, string(user)); err != nil {
			return fmt.Errorf("pgstore: 利用者の、再設定の申し込みを除けなかった: %w", err)
		}
		result = outport.ContactReplaced
		return nil
	})
	if err != nil && !errors.Is(err, errContactNotReplaced) {
		return 0, err
	}
	return result, nil
}

// DeleteExpiredContactChanges は、期限が、now 以前の、連絡先の変更の申し込みを、すべて除く。
func (s *Store) DeleteExpiredContactChanges(ctx context.Context, now time.Time) error {
	if _, err := s.db.Exec(ctx, deleteExpiredContactChanges, now); err != nil {
		return fmt.Errorf("pgstore: 期限を過ぎた、連絡先の変更の申し込みを除けなかった: %w", err)
	}
	return nil
}
