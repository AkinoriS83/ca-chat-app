package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errAccountMissing は、有効なログイン状態の利用者を、読めなかったことを示す(フェーズ1では、利用者を消さないため、
// 起こらない)。
var errAccountMissing = errors.New("usecase: account missing")

// Reauthenticator は、確かめ直し(ログイン済みの利用者が、現在の秘密の照合によって、本人であることを確かめ直すこと。
// SC-D6)の手順である。main が1つ作り、秘密の変更と、連絡先の変更の申し込みのユースケースに渡す。
// 2つの操作は、同じ計数を使う(SC-14)。手順は、公開しない。adapter からは、呼べない(SessionGate と同じ持ち方)。
type Reauthenticator struct {
	users   port.UserDirectory
	hasher  port.SecretHasher
	limiter port.AttemptLimiter
	rules   domain.LimitRules
	clock   port.Clock
}

// NewReauthenticator は、Reauthenticator を作る。
func NewReauthenticator(users port.UserDirectory, hasher port.SecretHasher, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock) *Reauthenticator {
	return &Reauthenticator{users: users, hasher: hasher, limiter: limiter, rules: rules, clock: clock}
}

// reauthenticate は、利用者の、現在の秘密を照合し、読んだ本人(利用者、連絡先、保管した秘密)を返す。
//
// 照合の前に、失敗として数え、成功したときに、0に戻す(ログインの、連絡先ごとの計数と同じ形。確かめることと
// 数えることを分けると、同時の要求が、上限を超えて、照合に進む)。上限に達していれば、照合を行わずに、
// RateLimited で拒否する。入力は、規則で検証しない。規則を満たさない入力は、保管した秘密と一致しない
// (仕様「確かめ直し」)。照合に失敗すれば、CurrentSecretMismatch で拒否する。
func (r *Reauthenticator) reauthenticate(ctx context.Context, a *attempt, user domain.UserID, currentSecret string) (domain.Account, error) {
	limit := r.rules.ReauthenticationFailureByUser(user)
	exceeded, admitted, err := r.limiter.Admit(ctx, r.clock.Now(), limit)
	if err != nil {
		return domain.Account{}, err
	}
	if !admitted {
		a.limitExceeded(ctx, exceeded)
		return domain.Account{}, rejected(RateLimited)
	}

	account, found, err := r.users.FindAccount(ctx, user)
	if err != nil {
		return domain.Account{}, err
	}
	if !found {
		return domain.Account{}, errAccountMissing
	}
	matched, err := r.hasher.Verify(ctx, currentSecret, account.Secret)
	if err != nil {
		return domain.Account{}, err
	}
	if !matched {
		// 数えた1回は、失敗として残る。
		a.record(ctx, domain.EventReauthenticationFailed)
		return domain.Account{}, rejected(CurrentSecretMismatch)
	}
	if err := r.limiter.Reset(ctx, limit); err != nil {
		return domain.Account{}, err
	}
	return account, nil
}
