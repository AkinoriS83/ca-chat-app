package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
)

// OwnContactReader は、「本人の連絡先を取得する」ユースケースである(SC-D11、ADR-046)。
type OwnContactReader struct {
	gate   *SessionGate
	users  port.UserDirectory
	events port.EventRecorder
}

// NewOwnContactReader は、OwnContactReader を作る。
func NewOwnContactReader(gate *SessionGate, users port.UserDirectory, events port.EventRecorder) *OwnContactReader {
	return &OwnContactReader{gate: gate, users: users, events: events}
}

// Read は、ログイン状態が示す利用者の、現在の連絡先を返す。確認を待っている、新しい連絡先は、読まない。
func (o *OwnContactReader) Read(ctx context.Context, in ReadOwnContactInput) (out ReadOwnContactOutput, err error) {
	a := begin(o.events, "read own contact", in.Source)
	defer a.finish(ctx, &err)

	_, user, err := o.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return ReadOwnContactOutput{}, err
	}
	account, found, err := o.users.FindAccount(ctx, user.ID)
	if err != nil {
		return ReadOwnContactOutput{}, err
	}
	if !found {
		return ReadOwnContactOutput{}, errAccountMissing
	}
	return ReadOwnContactOutput{Contact: account.Contact.String()}, nil
}
