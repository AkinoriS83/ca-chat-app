package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// SendMessage は、メッセージを送信する(MSG-05)。inport.SendMessage を実装する。
type SendMessage struct {
	users    outport.Users
	store    outport.MessageStore
	delivery outport.Delivery
	now      func() time.Time
}

var _ inport.SendMessage = (*SendMessage)(nil)

// NewSendMessage は、SendMessage を作る。now は、現在の時刻を返す関数である。
func NewSendMessage(users outport.Users, store outport.MessageStore, delivery outport.Delivery, now func() time.Time) *SendMessage {
	return &SendMessage{users: users, store: store, delivery: delivery, now: now}
}

// Execute は、メッセージを保管し、会話の参加者へ届けて、保管したメッセージを返す。
//
//   - 送信の日時は、手順の最初に、1度だけ取り、ミリ秒までに切り捨てる(MSG-07)。保管した値と、端末へ渡す値を、同じにするためである。
//   - 判定の順は、利用者(AUTH-03)、本文(MSG-09)、送信の形(MSG-10)、相手(MSG-11、MSG-12)または会話(MSG-12)である。
//   - 保管に失敗した場合は、届けずに、処理の失敗を返す(CMN-07、MSG-13)。
//   - 届けるのは、新たに保管した場合だけである。同じ送信として扱った場合(MSG-08)は、届けずに、
//     最初に保管したメッセージを返す。
//   - 届ける処理は、送信の完了を、待たせない(口が、待たせない)。
func (u *SendMessage) Execute(ctx context.Context, in inport.SendMessageInput) (inport.MessageOutput, error) {
	sentAt := u.now().UTC().Truncate(time.Millisecond)

	actor, err := resolveActor(u.users, in.Actor)
	if err != nil {
		return inport.MessageOutput{}, err
	}

	// MSG-09: 本文があれば、検証する。本文がないことは、送信の形の誤り(MSG-10)である。
	var body domain.Body
	if in.Body != nil {
		body, err = domain.NewBody(*in.Body)
		if err != nil {
			return inport.MessageOutput{}, reject(bodyReason(err))
		}
	}

	// MSG-10: 会話と相手の、一方だけがある。本文がある。送信の識別子があり、形式が正しい。
	if (in.ConversationID == nil) == (in.Partner == nil) || in.Body == nil || in.SendID == nil {
		return inport.MessageOutput{}, reject(inport.ReasonInvalidInput)
	}
	sendID, err := domain.ParseSendID(*in.SendID)
	if err != nil {
		return inport.MessageOutput{}, reject(inport.ReasonInvalidInput)
	}

	var pair domain.Pair
	if in.Partner != nil {
		// 相手を指定する形(MSG-06)。
		partner := domain.UserID(*in.Partner)
		pair, err = domain.NewPair(actor, partner)
		if err != nil {
			return inport.MessageOutput{}, reject(inport.ReasonPartnerIsSelf)
		}
		if !u.users.Exists(partner) {
			return inport.MessageOutput{}, reject(inport.ReasonNotFound)
		}
	} else {
		// 会話を指定する形。会話は、消えないため、引いてから保管するまでの間に、判定は、変わらない。
		conv, err := findJoinedConversation(ctx, u.store, actor, *in.ConversationID)
		if err != nil {
			return inport.MessageOutput{}, err
		}
		pair = conv.Pair
	}

	msg, created, err := u.store.Save(ctx, pair, domain.Draft{Sender: actor, SendID: sendID, Body: body, SentAt: sentAt})
	if err != nil {
		return inport.MessageOutput{}, failure("メッセージを保管できなかった", err)
	}
	if created {
		// 宛先は、届ける時点の、会話の参加者である(MSG-13)。送信者を含む。
		u.delivery.Deliver([]domain.UserID{pair.Low(), pair.High()}, msg)
	}
	return toOutput(msg), nil
}

// bodyReason は、本文の検証のエラーを、拒否の理由に直す(MSG-09)。
func bodyReason(err error) inport.Reason {
	switch {
	case errors.Is(err, domain.ErrBodyTooLong):
		return inport.ReasonBodyTooLong
	case errors.Is(err, domain.ErrBodyEmpty):
		return inport.ReasonBodyEmpty
	default:
		return inport.ReasonBodyInvalidChar
	}
}
