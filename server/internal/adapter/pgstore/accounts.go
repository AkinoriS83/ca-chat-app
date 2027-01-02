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

// 利用者と、登録の申し込みの、表の定義。
const (
	createUsers = `
CREATE TABLE IF NOT EXISTS users (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  contact      TEXT NOT NULL UNIQUE,          -- 連絡先に当たる利用者を、1人にする(AUTH-11)
  handle       TEXT NOT NULL UNIQUE,          -- 識別名に当たる利用者を、1人にする(AUTH-17)
  display_name TEXT NOT NULL,
  secret       TEXT NOT NULL                  -- 計算した値(AUTH-18)
)`

	createApplications = `
CREATE TABLE IF NOT EXISTS applications (
  contact    TEXT PRIMARY KEY,                -- 連絡先ごとに、1つ(AUTH-08)
  token_hash BYTEA NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
)`

	// 重複を許さない制約は、置かない。計算した値は、256ビットの乱数から作るため、重ならない。
	createApplicationsIndex = `CREATE INDEX IF NOT EXISTS applications_token_hash ON applications (token_hash)`
)

// 利用者と、登録の申し込みの、問い合わせの文。
const (
	selectUserByContact = `SELECT id, handle, display_name, secret FROM users WHERE contact = $1`

	selectUserByHandle = `SELECT id, handle, display_name FROM users WHERE handle = $1`

	selectUserByID = `SELECT id, handle, display_name FROM users WHERE id = $1`

	selectUsersByIDs = `SELECT id, handle, display_name FROM users WHERE id = ANY($1)`

	// 同じ連絡先の申し込みが、既にあれば、置き換える。
	upsertApplication = `
INSERT INTO applications (contact, token_hash, expires_at) VALUES ($1, $2, $3)
ON CONFLICT (contact) DO UPDATE SET token_hash = EXCLUDED.token_hash, expires_at = EXCLUDED.expires_at`

	selectApplication = `SELECT contact, expires_at FROM applications WHERE token_hash = $1`

	// 同時に、同じ行を除こうとしたトランザクションは、先のものが終わるまで待ち、先のものが確定すれば、除けない。
	deleteApplication = `DELETE FROM applications WHERE token_hash = $1 RETURNING contact`

	// 連絡先か、識別名の制約に当たれば、何もしない。
	insertUser = `
INSERT INTO users (contact, handle, display_name, secret) VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING`

	selectContactTaken = `SELECT 1 FROM users WHERE contact = $1`

	// 渡されなかった(NULL の)項目は、その時点の値のままとする。
	updateProfile = `
UPDATE users SET handle = COALESCE($2, handle), display_name = COALESCE($3, display_name) WHERE id = $1
RETURNING id, handle, display_name`

	deleteExpiredApplications = `DELETE FROM applications WHERE expires_at <= $1`
)

// errNotRegistered は、利用者を作らなかったことを、トランザクションの外へ伝え、取り消させる。
var errNotRegistered = errors.New("pgstore: 利用者を作らなかった")

// errUserMissing は、書き換える利用者が、居ない。利用者は、除かれないため、起きないはずである。
var errUserMissing = errors.New("pgstore: 書き換える利用者が、居ない")

var _ outport.Accounts = (*Store)(nil)

// FindByContact は、連絡先に当たる利用者と、保管した秘密の値を返す。
func (s *Store) FindByContact(ctx context.Context, contact domain.Contact) (domain.User, domain.StoredSecret, bool, error) {
	var id, handle, name, secret string
	found, err := s.db.QueryRow(ctx, selectUserByContact, contact.String()).Scan(&id, &handle, &name, &secret)
	if err != nil {
		return domain.User{}, domain.StoredSecret{}, false, fmt.Errorf("pgstore: 利用者を引けなかった: %w", err)
	}
	if !found {
		return domain.User{}, domain.StoredSecret{}, false, nil
	}
	return restoreUser(id, handle, name), domain.RestoreStoredSecret(secret), true, nil
}

// FindByHandle は、識別名に当たる利用者を返す。
func (s *Store) FindByHandle(ctx context.Context, handle domain.Handle) (domain.User, bool, error) {
	return scanUser(s.db.QueryRow(ctx, selectUserByHandle, handle.String()))
}

// FindByID は、識別子の利用者を返す。
func (s *Store) FindByID(ctx context.Context, id domain.UserID) (domain.User, bool, error) {
	return scanUser(s.db.QueryRow(ctx, selectUserByID, string(id)))
}

// FindByIDs は、複数の識別子の利用者を、まとめて返す。約束は、outport.Accounts にある。
func (s *Store) FindByIDs(ctx context.Context, ids []domain.UserID) (map[domain.UserID]domain.User, error) {
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, string(id))
	}
	users := make(map[domain.UserID]domain.User, len(ids))
	each := func(scan func(dest ...any) error) error {
		var id, handle, name string
		if err := scan(&id, &handle, &name); err != nil {
			return err
		}
		user := restoreUser(id, handle, name)
		users[user.ID] = user
		return nil
	}
	if err := s.db.Query(ctx, each, selectUsersByIDs, raw); err != nil {
		return nil, fmt.Errorf("pgstore: 利用者を、まとめて引けなかった: %w", err)
	}
	return users, nil
}

// SaveApplication は、連絡先の申し込みを保管する。約束は、outport.Accounts にある。
func (s *Store) SaveApplication(ctx context.Context, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) error {
	if _, err := s.db.Exec(ctx, upsertApplication, contact.String(), token[:], expiresAt); err != nil {
		return fmt.Errorf("pgstore: 申し込みを保管できなかった: %w", err)
	}
	return nil
}

// FindApplication は、資格の計算した値に当たる申し込みを返す。
func (s *Store) FindApplication(ctx context.Context, token domain.TokenHash) (domain.Application, bool, error) {
	var (
		contact   string
		expiresAt time.Time
	)
	found, err := s.db.QueryRow(ctx, selectApplication, token[:]).Scan(&contact, &expiresAt)
	if err != nil {
		return domain.Application{}, false, fmt.Errorf("pgstore: 申し込みを引けなかった: %w", err)
	}
	if !found {
		return domain.Application{}, false, nil
	}
	return domain.Application{Contact: domain.RestoreContact(contact), ExpiresAt: expiresAt.UTC()}, true, nil
}

// CompleteRegistration は、申し込みを除き、その連絡先の利用者を作る。約束は、outport.Accounts にある。
//
// 順は、次の通りである。申し込みを除いて、連絡先を得る。利用者を入れる(制約に当たれば、何もしない)。
// 入らなかった場合は、連絡先の利用者が居るかを引いて、結果の種類を決め、取り消す(申し込みを、残すためである)。
func (s *Store) CompleteRegistration(ctx context.Context, token domain.TokenHash, handle domain.Handle, name domain.DisplayName, secret domain.StoredSecret) (outport.RegistrationResult, error) {
	var result outport.RegistrationResult
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		var contact string
		found, err := tx.QueryRow(ctx, deleteApplication, token[:]).Scan(&contact)
		if err != nil {
			return fmt.Errorf("pgstore: 申し込みを除けなかった: %w", err)
		}
		if !found {
			result = outport.RegistrationApplicationGone
			return errNotRegistered
		}
		inserted, err := tx.Exec(ctx, insertUser, contact, handle.String(), name.String(), secret.String())
		if err != nil {
			return fmt.Errorf("pgstore: 利用者を保管できなかった: %w", err)
		}
		if inserted == 1 {
			result = outport.RegistrationCompleted
			return nil
		}
		var one int
		taken, err := tx.QueryRow(ctx, selectContactTaken, contact).Scan(&one)
		if err != nil {
			return fmt.Errorf("pgstore: 連絡先の利用者を引けなかった: %w", err)
		}
		if taken {
			result = outport.RegistrationContactTaken
		} else {
			result = outport.RegistrationHandleTaken
		}
		return errNotRegistered
	})
	if err != nil && !errors.Is(err, errNotRegistered) {
		return 0, err
	}
	return result, nil
}

// UpdateProfile は、識別名と表示名のうち、渡されたものを置き換える。約束は、outport.Accounts にある。
func (s *Store) UpdateProfile(ctx context.Context, user domain.UserID, handle *domain.Handle, name *domain.DisplayName) (domain.User, outport.ProfileUpdateResult, error) {
	var newHandle, newName *string
	if handle != nil {
		value := handle.String()
		newHandle = &value
	}
	if name != nil {
		value := name.String()
		newName = &value
	}
	var id, updatedHandle, updatedName string
	found, conflict, err := s.db.QueryRow(ctx, updateProfile, string(user), newHandle, newName).ScanUnique(&id, &updatedHandle, &updatedName)
	if err != nil {
		return domain.User{}, 0, fmt.Errorf("pgstore: プロフィールを書き換えられなかった: %w", err)
	}
	if conflict {
		return domain.User{}, outport.ProfileHandleTaken, nil
	}
	if !found {
		return domain.User{}, 0, errUserMissing
	}
	return restoreUser(id, updatedHandle, updatedName), outport.ProfileUpdated, nil
}

// DeleteExpiredApplications は、期限が、now 以前の申し込みを、すべて除く。
func (s *Store) DeleteExpiredApplications(ctx context.Context, now time.Time) error {
	if _, err := s.db.Exec(ctx, deleteExpiredApplications, now); err != nil {
		return fmt.Errorf("pgstore: 期限を過ぎた申し込みを除けなかった: %w", err)
	}
	return nil
}

// scanUser は、利用者の1行を読む。
func scanUser(row sqldb.Row) (domain.User, bool, error) {
	var id, handle, name string
	found, err := row.Scan(&id, &handle, &name)
	if err != nil {
		return domain.User{}, false, fmt.Errorf("pgstore: 利用者を引けなかった: %w", err)
	}
	if !found {
		return domain.User{}, false, nil
	}
	return restoreUser(id, handle, name), true, nil
}

// restoreUser は、保管した値から、利用者を再現する。検証を、やり直さない。
func restoreUser(id, handle, name string) domain.User {
	return domain.User{
		ID:          domain.UserID(id),
		Handle:      domain.RestoreHandle(handle),
		DisplayName: domain.RestoreDisplayName(name),
	}
}
