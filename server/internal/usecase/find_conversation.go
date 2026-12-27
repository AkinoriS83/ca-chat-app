package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// FindConversation は、相手との1on1会話を求める(CNV-02)。inport.FindConversation を実装する。
type FindConversation struct {
	users outport.Users
	store outport.MessageStore
}

var _ inport.FindConversation = (*FindConversation)(nil)

// NewFindConversation は、FindConversation を作る。
func NewFindConversation(users outport.Users, store outport.MessageStore) *FindConversation {
	return &FindConversation{users: users, store: store}
}

// Execute は、相手との会話が、成立しているかを返す。成立していないことは、拒否ではない。
//
// 判定の順は、利用者(AUTH-03)、自分自身(CNV-03)、相手が居るか(CNV-04)である。
// 指定がない相手(空)は、居ない相手として扱う。
func (u *FindConversation) Execute(ctx context.Context, in inport.FindConversationInput) (inport.FindConversationOutput, error) {
	actor, err := resolveActor(u.users, in.Actor)
	if err != nil {
		return inport.FindConversationOutput{}, err
	}
	partner := domain.UserID(in.Partner)
	pair, err := domain.NewPair(actor, partner)
	if err != nil {
		return inport.FindConversationOutput{}, reject(inport.ReasonPartnerIsSelf)
	}
	if !u.users.Exists(partner) {
		return inport.FindConversationOutput{}, reject(inport.ReasonNotFound)
	}
	conv, found, err := u.store.FindByPair(ctx, pair)
	if err != nil {
		return inport.FindConversationOutput{}, failure("会話を引けなかった", err)
	}
	if !found {
		return inport.FindConversationOutput{Established: false}, nil
	}
	return inport.FindConversationOutput{Established: true, ConversationID: conv.ID.String()}, nil
}
