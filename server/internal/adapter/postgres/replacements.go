package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres/sqlcgen"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 本人の情報の読み取り、秘密と連絡先の置き換え、再設定と連絡先の変更の申し込みを、保管先に置く
// (ADR-044、ADR-045、ADR-046)。

var (
	_ port.SecretResetStore   = (*SecretResetStore)(nil)
	_ port.ContactChangeStore = (*ContactChangeStore)(nil)
	_ port.AccountWriter      = (*accountWriter)(nil)
)

// errRowNotTouched は、置き換えた利用者の行が、1行でなかったことを示す。
var errRowNotTouched = errors.New("user row not touched")

// FindAccount は、識別子が一致する利用者の、利用者、連絡先、保管した秘密を返す。
func (s *Store) FindAccount(ctx context.Context, id domain.UserID) (domain.Account, bool, error) {
	const op = "find account"

	userID, err := toUUID(string(id))
	if err != nil {
		return domain.Account{}, false, newOpError(op, err)
	}
	row, err := sqlcgen.New(s.pool).FindAccountByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Account{}, false, nil
	}
	if err != nil {
		return domain.Account{}, false, newOpError(op, err)
	}
	return domain.Account{
		User:    toUser(row.ID, row.Handle, row.DisplayName, row.ProfileRevision),
		Contact: domain.RestoreContact(row.Contact),
		Secret:  domain.SecretHash(row.SecretHash),
	}, true, nil
}

// InAccountTransaction は、秘密と連絡先の置き換えを、1つのトランザクションの中で行う(ADR-044)。
// 取り消しと確定は、InTransaction と同じである(ADR-012)。
func (s *Store) InAccountTransaction(ctx context.Context, fn func(ctx context.Context, w port.AccountWriter) error) error {
	return s.inTx(ctx, func(queries *sqlcgen.Queries) error {
		return fn(ctx, &accountWriter{queries: queries})
	})
}

// accountWriter は、置き換えの、トランザクションの中でだけ行える操作を実装する。
type accountWriter struct {
	queries *sqlcgen.Queries
}

// SerializeReplacements は、利用者の行を、キーを変えない更新のための排他で読み、その利用者についての置き換えを、
// 直列にする。条件付きの、ログイン状態の作成と、再設定の申し込みを置く文は、同じ行の共有の排他を取るため、
// このトランザクションの確定を待つ(ADR-044)。
func (w *accountWriter) SerializeReplacements(ctx context.Context, user domain.UserID) error {
	const op = "serialize replacements"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	if _, err := w.queries.LockUserForReplacement(ctx, userID); err != nil {
		return newOpError(op, err)
	}
	return nil
}

// ConfirmSession は、ログイン状態が、now の時点で、有効であるかを返す。
func (w *accountWriter) ConfirmSession(ctx context.Context, session domain.SessionID, now time.Time) (bool, error) {
	const op = "confirm session"

	id, err := toUUID(string(session))
	if err != nil {
		return false, newOpError(op, err)
	}
	_, err = w.queries.FindSessionForReplacement(ctx, sqlcgen.FindSessionForReplacementParams{ID: id, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, newOpError(op, err)
	}
	return true, nil
}

// ConfirmSecret は、保管した秘密が、verified のままであるかを返す。
func (w *accountWriter) ConfirmSecret(ctx context.Context, user domain.UserID, verified domain.SecretHash) (bool, error) {
	const op = "confirm secret"

	userID, err := toUUID(string(user))
	if err != nil {
		return false, newOpError(op, err)
	}
	stored, err := w.queries.FindSecretHashByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, newOpError(op, err)
	}
	return domain.SecretHash(stored) == verified, nil
}

// ReplaceSecret は、保管した秘密を置き換える。
func (w *accountWriter) ReplaceSecret(ctx context.Context, user domain.UserID, secret domain.SecretHash) error {
	const op = "replace secret"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	touched, err := w.queries.UpdateUserSecret(ctx, sqlcgen.UpdateUserSecretParams{ID: userID, SecretHash: string(secret)})
	if err != nil {
		return newOpError(op, err)
	}
	if touched != 1 {
		return newOpError(op, errRowNotTouched)
	}
	return nil
}

// RevokeSessions は、その利用者のログイン状態を、except を除いて、無効にし(行を削除し)、無効にしたものの
// 識別子を返す。except が空であれば、すべてを無効にする。
func (w *accountWriter) RevokeSessions(ctx context.Context, user domain.UserID, except domain.SessionID) ([]domain.SessionID, error) {
	const op = "revoke user sessions"

	userID, err := toUUID(string(user))
	if err != nil {
		return nil, newOpError(op, err)
	}
	var exceptID pgtype.UUID
	if except != "" {
		exceptID, err = toUUID(string(except))
		if err != nil {
			return nil, newOpError(op, err)
		}
	}
	ids, err := w.queries.DeleteUserSessionsExcept(ctx, sqlcgen.DeleteUserSessionsExceptParams{UserID: userID, ExceptID: exceptID})
	if err != nil {
		return nil, newOpError(op, err)
	}
	revoked := make([]domain.SessionID, len(ids))
	for i, id := range ids {
		revoked[i] = domain.SessionID(id.String())
	}
	return revoked, nil
}

// ConsumeSecretReset は、資格に当たる、now の時点で有効な、再設定の申し込みを、使用済みにして(行を削除して)、
// 返す。
func (w *accountWriter) ConsumeSecretReset(ctx context.Context, credential string, now time.Time) (domain.SecretReset, bool, error) {
	row, err := w.queries.ConsumeSecretReset(ctx, sqlcgen.ConsumeSecretResetParams{CredentialDigest: credentialDigest(credential), Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SecretReset{}, false, nil
	}
	if err != nil {
		return domain.SecretReset{}, false, newOpError("consume secret reset", err)
	}
	return domain.SecretReset{UserID: domain.UserID(row.UserID.String()), ExpiresAt: row.ExpiresAt.UTC()}, true, nil
}

// ConsumeContactChange は、資格と、利用者の、両方が一致する、now の時点で有効な、変更の申し込みを、
// 使用済みにして(行を削除して)、返す。
func (w *accountWriter) ConsumeContactChange(ctx context.Context, credential string, user domain.UserID, now time.Time) (domain.ContactChange, bool, error) {
	const op = "consume contact change"

	userID, err := toUUID(string(user))
	if err != nil {
		return domain.ContactChange{}, false, newOpError(op, err)
	}
	row, err := w.queries.ConsumeContactChange(ctx, sqlcgen.ConsumeContactChangeParams{CredentialDigest: credentialDigest(credential), UserID: userID, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ContactChange{}, false, nil
	}
	if err != nil {
		return domain.ContactChange{}, false, newOpError(op, err)
	}
	return domain.ContactChange{
		UserID:     domain.UserID(row.UserID.String()),
		NewContact: domain.RestoreContact(row.NewContact),
		ExpiresAt:  row.ExpiresAt.UTC(),
	}, true, nil
}

// ReplaceContact は、連絡先を置き換える。一意性は、保管先の制約で保つ(ADR-044)。
// 連絡先の一意性への違反を、port.ErrContactTaken に置き換える。
func (w *accountWriter) ReplaceContact(ctx context.Context, user domain.UserID, contact domain.Contact) error {
	const op = "replace contact"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	touched, err := w.queries.UpdateUserContact(ctx, sqlcgen.UpdateUserContactParams{ID: userID, Contact: contact.String()})
	switch {
	case isUniqueViolation(err, "users_contact_key"):
		return port.ErrContactTaken
	case err != nil:
		return newOpError(op, err)
	case touched != 1:
		return newOpError(op, errRowNotTouched)
	}
	return nil
}

// DiscardSecretResets は、その利用者の、再設定の申し込みを消す。
func (w *accountWriter) DiscardSecretResets(ctx context.Context, user domain.UserID) error {
	const op = "discard secret resets"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	if err := w.queries.DeleteUserSecretResets(ctx, userID); err != nil {
		return newOpError(op, err)
	}
	return nil
}

// SecretResetStore は、秘密の再設定の申し込みを、保管先に置く。port.SecretResetStore を実装する。
type SecretResetStore struct {
	queries *sqlcgen.Queries
}

// SecretResets は、同じ接続プールを使う、SecretResetStore を返す。
func (s *Store) SecretResets() *SecretResetStore {
	return &SecretResetStore{queries: sqlcgen.New(s.pool)}
}

// PlaceForContact は、連絡先が、登録されている利用者のものであれば、その利用者の申し込みを置き、利用者を返す。
// 調べることと、置くことを、1つの文で行う。利用者の行の共有の排他で、連絡先の置き換えと直列にする(ADR-044)。
func (s *SecretResetStore) PlaceForContact(ctx context.Context, contact domain.Contact, credential string, expiresAt time.Time) (domain.UserID, bool, error) {
	id, err := s.queries.PlaceSecretResetForContact(ctx, sqlcgen.PlaceSecretResetForContactParams{
		Contact:          contact.String(),
		CredentialDigest: credentialDigest(credential),
		ExpiresAt:        expiresAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, newOpError("place secret reset", err)
	}
	return domain.UserID(id.String()), true, nil
}

// Find は、資格に当たる、now の時点で有効な申し込みを探す。
func (s *SecretResetStore) Find(ctx context.Context, credential string, now time.Time) (domain.SecretReset, bool, error) {
	row, err := s.queries.FindSecretReset(ctx, sqlcgen.FindSecretResetParams{CredentialDigest: credentialDigest(credential), Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SecretReset{}, false, nil
	}
	if err != nil {
		return domain.SecretReset{}, false, newOpError("find secret reset", err)
	}
	return domain.SecretReset{UserID: domain.UserID(row.UserID.String()), ExpiresAt: row.ExpiresAt.UTC()}, true, nil
}

// DeleteExpired は、now の時点で、期限を過ぎた申し込みを消す。
func (s *SecretResetStore) DeleteExpired(ctx context.Context, now time.Time) error {
	if err := s.queries.DeleteExpiredSecretResets(ctx, now); err != nil {
		return newOpError("delete expired secret resets", err)
	}
	return nil
}

// ContactChangeStore は、連絡先の変更の申し込みを、保管先に置く。port.ContactChangeStore を実装する。
type ContactChangeStore struct {
	queries *sqlcgen.Queries
}

// ContactChanges は、同じ接続プールを使う、ContactChangeStore を返す。
func (s *Store) ContactChanges() *ContactChangeStore {
	return &ContactChangeStore{queries: sqlcgen.New(s.pool)}
}

// Put は、申し込みを置く。同じ利用者の、以前の申し込みを置き換える。
func (s *ContactChangeStore) Put(ctx context.Context, user domain.UserID, newContact domain.Contact, credential string, expiresAt time.Time) error {
	const op = "put contact change"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	err = s.queries.UpsertContactChange(ctx, sqlcgen.UpsertContactChangeParams{
		UserID:           userID,
		NewContact:       newContact.String(),
		CredentialDigest: credentialDigest(credential),
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		return newOpError(op, err)
	}
	return nil
}

// Discard は、その利用者の申し込みを消す。なければ、何もしない。
func (s *ContactChangeStore) Discard(ctx context.Context, user domain.UserID) error {
	const op = "discard contact change"

	userID, err := toUUID(string(user))
	if err != nil {
		return newOpError(op, err)
	}
	if err := s.queries.DeleteUserContactChange(ctx, userID); err != nil {
		return newOpError(op, err)
	}
	return nil
}

// DeleteExpired は、now の時点で、期限を過ぎた申し込みを、新しい連絡先とともに消す。
func (s *ContactChangeStore) DeleteExpired(ctx context.Context, now time.Time) error {
	if err := s.queries.DeleteExpiredContactChanges(ctx, now); err != nil {
		return newOpError("delete expired contact changes", err)
	}
	return nil
}
