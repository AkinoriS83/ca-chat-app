package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errProfileUserMissing は、ログイン中の利用者が、置き換えの時点で見つからないことを示す。フェーズ1では、利用者を
// 消さないため、起こらない。完了できなかったものとして扱う。
var errProfileUserMissing = errors.New("usecase: user for profile replacement is missing")

// ProfileEditor は、「プロフィールを編集する」ユースケースである(UC-05)。
type ProfileEditor struct {
	gate     *SessionGate
	users    port.UserDirectory
	reader   port.ConversationReader
	delivery port.ProfileDelivery
	limiter  port.AttemptLimiter
	rules    domain.LimitRules
	clock    port.Clock
	events   port.EventRecorder
}

// NewProfileEditor は、ProfileEditor を作る。
func NewProfileEditor(gate *SessionGate, users port.UserDirectory, reader port.ConversationReader, delivery port.ProfileDelivery, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *ProfileEditor {
	return &ProfileEditor{gate: gate, users: users, reader: reader, delivery: delivery, limiter: limiter, rules: rules, clock: clock, events: events}
}

// Save は、ログイン状態が示す利用者の、入力が持つ項目を、すべて置き換えるか、どれも置き換えない(PF-D5)。
// 置き換えた場合は、本人と、成立した会話の相手の接続に、変更を届ける(ADR-049)。出力は、保存の後の、本人の
// プロフィールである。
// 拒否は、次の順に判定する。ログイン状態 → 形式(どちらの項目も持たない入力を含む。DD-19) → 識別名と表示名の規則 →
// 上限 → 識別名が使われている(仕様「プロフィールを編集する」)。現在のプロフィールと同じ内容の保存は、数えずに、
// 完了とする(DD-20)。
func (e *ProfileEditor) Save(ctx context.Context, in SaveProfileInput) (out SaveProfileOutput, err error) {
	a := begin(e.events, "save profile", in.Source)
	defer a.finish(ctx, &err)

	_, current, err := e.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return SaveProfileOutput{}, err
	}
	if in.Malformed || (!in.HasHandle && !in.HasDisplayName) {
		return SaveProfileOutput{}, rejected(InvalidInput)
	}

	var edit domain.ProfileEdit
	var invalid []InputField
	if in.HasHandle {
		handle, err := domain.NewHandle(in.Handle)
		if err != nil {
			invalid = append(invalid, FieldHandle)
		}
		edit.Handle, edit.HasHandle = handle, true
	}
	if in.HasDisplayName {
		name, err := domain.NewDisplayName(in.DisplayName)
		if err != nil {
			invalid = append(invalid, FieldDisplayName)
		}
		edit.DisplayName, edit.HasDisplayName = name, true
	}
	if len(invalid) > 0 {
		return SaveProfileOutput{}, rejectedFields(invalid...)
	}

	// ログイン状態の確認が読んだ、現在のプロフィールと同じ内容の保存は、何も変えずに、完了とする(PF-D5)。
	// 識別名は、大文字と小文字を区別して比べる。表示名は、前後の空白文字を除いた値で比べる。
	if (!edit.HasHandle || edit.Handle == current.Handle) && (!edit.HasDisplayName || edit.DisplayName == current.DisplayName) {
		return SaveProfileOutput{Profile: toProfileView(current)}, nil
	}

	// 現在のプロフィールと異なる保存を、数える(仕様「上限」)。識別名が使われているかを、応答に出す前に行う。
	// 上限に達している間、使われている場合と、使われていない場合が、同じ応答になる(PF-D6)。
	limit := e.rules.ProfileSaveByUser(current.ID)
	exceeded, admitted, err := e.limiter.Admit(ctx, e.clock.Now(), limit)
	if err != nil {
		return SaveProfileOutput{}, err
	}
	if !admitted {
		a.limitExceeded(ctx, exceeded)
		return SaveProfileOutput{}, rejected(RateLimited)
	}

	user, changed, found, err := e.users.ReplaceProfile(ctx, current.ID, edit)
	if errors.Is(err, port.ErrHandleTaken) {
		// 使われている識別名への保存も、数えたままとする(仕様「上限」)。
		return SaveProfileOutput{}, rejected(HandleTaken)
	}
	if err != nil {
		// 保管を完了できなかった保存も、数えたままとする(仕様「上限」)。
		return SaveProfileOutput{}, err
	}
	if !found {
		return SaveProfileOutput{}, errProfileUserMissing
	}
	if !changed {
		// 比べた後に、ほかの端末が、同じ内容に変えていた。変更のない保存として、数えた1回を戻す(DD-20)。
		if err := e.limiter.Forgive(ctx, limit); err != nil {
			return SaveProfileOutput{}, err
		}
		return SaveProfileOutput{Profile: toProfileView(user)}, nil
	}

	// 置き換えが確定した後に、宛先を読み、本人と、宛先の接続に届ける。宛先を読めなかった場合も、保存は、完了とし、
	// 本人の接続にだけ届ける(DD-21)。やり直さない(PF-D1)。
	recipients, err := e.reader.ListDirectPeers(ctx, user.ID)
	if err != nil {
		a.failed(ctx, "deliver profile", err)
		recipients = nil
	}
	e.delivery.DeliverProfile(ctx, e.clock.Now(), user, recipients)
	return SaveProfileOutput{Profile: toProfileView(user)}, nil
}
