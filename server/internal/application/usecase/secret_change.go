package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 置き換えのトランザクションの中で、応答の前に確かめた前提が、成り立たなくなっていたことを示す(ADR-044、DD-15)。
var (
	// errSessionGone は、操作したログイン状態が、有効でなくなっていたことを示す。
	errSessionGone = errors.New("usecase: session no longer valid")
	// errSecretReplaced は、保管した秘密が、確かめ直しに使った値でなくなっていたことを示す。
	errSecretReplaced = errors.New("usecase: secret already replaced")
)

// SecretChanger は、「秘密を変更する」ユースケースである(UC-07)。
type SecretChanger struct {
	gate          *SessionGate
	reauth        *Reauthenticator
	commonSecrets port.CommonSecretList
	hasher        port.SecretHasher
	tx            port.Transactor
	connections   port.SessionConnections
	announcer     *PresenceAnnouncer
	clock         port.Clock
	events        port.EventRecorder
}

// NewSecretChanger は、SecretChanger を作る。
func NewSecretChanger(gate *SessionGate, reauth *Reauthenticator, commonSecrets port.CommonSecretList, hasher port.SecretHasher, tx port.Transactor, connections port.SessionConnections, announcer *PresenceAnnouncer, clock port.Clock, events port.EventRecorder) *SecretChanger {
	return &SecretChanger{gate: gate, reauth: reauth, commonSecrets: commonSecrets, hasher: hasher, tx: tx, connections: connections, announcer: announcer, clock: clock, events: events}
}

// Change は、現在の秘密を確かめ直してから、秘密を置き換え、操作したログイン状態を除く、その利用者の、すべての
// ログイン状態を無効にする。操作したログイン状態は、有効期限も、資格も、変えない(SC-D6)。
// 拒否は、ログイン状態、形式、仕様「秘密を変更する」の表の順に判定する。
func (c *SecretChanger) Change(ctx context.Context, in ChangeSecretInput) (err error) {
	a := begin(c.events, "change secret", in.Source)
	defer a.finish(ctx, &err)

	session, user, err := c.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return err
	}
	if in.Malformed {
		return rejected(InvalidInput)
	}
	account, err := c.reauth.reauthenticate(ctx, a, user.ID, in.CurrentSecret)
	if err != nil {
		return err
	}

	// 新しい秘密の規則。現在の秘密と同じかどうかは、照合に成功した入力との比較で確かめる(DD-26)。
	secret, err := domain.NewSecret(in.Secret, account.Contact, account.User.Handle.String())
	if err != nil || c.commonSecrets.Contains(secret) || in.Secret == in.CurrentSecret {
		return rejectedFields(FieldSecret)
	}
	hash, err := c.hasher.Hash(ctx, secret)
	if err != nil {
		return err
	}

	now := c.clock.Now()
	var revoked []domain.SessionID
	err = c.tx.InAccountTransaction(ctx, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.SerializeReplacements(ctx, user.ID); err != nil {
			return err
		}
		valid, err := w.ConfirmSession(ctx, session.ID, now)
		if err != nil {
			return err
		}
		if !valid {
			return errSessionGone
		}
		unchanged, err := w.ConfirmSecret(ctx, user.ID, account.Secret)
		if err != nil {
			return err
		}
		if !unchanged {
			return errSecretReplaced
		}
		if err := w.ReplaceSecret(ctx, user.ID, hash); err != nil {
			return err
		}
		revoked, err = w.RevokeSessions(ctx, user.ID, session.ID)
		return err
	})
	switch {
	case errors.Is(err, errSessionGone):
		// 確かめた後に、操作したログイン状態が、無効になった(SC-08)。認証の拒否として記録する。
		a.record(ctx, domain.EventAuthenticationRejected)
		return rejected(Unauthenticated)
	case errors.Is(err, errSecretReplaced):
		// 入力した秘密は、もう、現在の秘密でない。確かめ直しの失敗には、数えない(照合には、成功している。DD-15)。
		return rejected(CurrentSecretMismatch)
	case err != nil:
		return err
	}

	closeSessions(ctx, a, c.connections, c.announcer, revoked...)
	a.record(ctx, domain.EventSecretChanged)
	return nil
}
