package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 送信の、頻度の上限。どちらも、利用者ごとに数える。
const (
	// 送信(MSG-20)。
	sendWindow    = time.Minute
	sendMaxByUser = 60
	// 相手の指定を伴う送信(MSG-21)。相手を識別する値を得ていた者が、識別名を確かめる手段になることを、抑える。
	sendPartnerWindow    = time.Hour
	sendPartnerMaxByUser = 30
)

// SendMessage は、メッセージを送信する(MSG-05)。inport.SendMessage を実装する。
type SendMessage struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	limiter  outport.Limiter
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.SendMessage = (*SendMessage)(nil)

// NewSendMessage は、SendMessage を作る。now は、現在の時刻を返す関数である。
func NewSendMessage(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, limiter outport.Limiter, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *SendMessage {
	return &SendMessage{sessions: sessions, accounts: accounts, store: store, blocks: blocks, limiter: limiter, delivery: delivery, log: log, now: now}
}

// Execute は、メッセージを保管し、会話の参加者へ届けて、保管したメッセージを返す。
//
//   - 送信の日時は、手順の最初に、1度だけ取り、ミリ秒までに切り捨てる(MSG-07)。保管した値と、端末へ渡す値を、同じにするためである。
//   - 判定の順は、ログイン状態(AUTH-03)、頻度の上限(MSG-20、MSG-21)、本文(MSG-09)、送信の形(MSG-10)、
//     相手(MSG-11、MSG-12)または会話(MSG-12)、ブロックの関係(MSG-22、MSG-23)である。頻度の上限は、後の判定で拒否する
//     送信も、数える(CMN-11)。同じ送信(MSG-08)の送り直しも、ブロックの関係にある間は、拒否する。
//   - 保管に失敗した場合は、届けずに、処理の失敗を返す(CMN-07、MSG-13)。
//   - 届けるのは、新たに保管した場合だけである。同じ送信として扱った場合(MSG-08)は、届けずに、
//     最初に保管したメッセージを返す。
//   - 届ける処理は、送信の完了を、待たせない(口が、待たせない)。
func (u *SendMessage) Execute(ctx context.Context, in inport.SendMessageInput) (inport.MessageOutput, error) {
	now := u.now()
	sentAt := now.UTC().Truncate(time.Millisecond)
	op := &operation{log: u.log, name: "send_message", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.MessageOutput{}, err
	}

	// 相手の指定は、識別名と、相手を識別する値の、どちらかがあれば、伴うものとする(MSG-21)。
	hasPartner := in.Partner != nil || in.PartnerID != nil
	limits := []outport.Limit{{Key: "send:user:" + string(op.actor), Window: sendWindow, Max: sendMaxByUser}}
	if hasPartner {
		limits = append(limits, outport.Limit{Key: "send_partner:user:" + string(op.actor), Window: sendPartnerWindow, Max: sendPartnerMaxByUser})
	}
	if !u.limiter.Allow(now, limits...) {
		op.record(outport.EventRateLimited)
		return inport.MessageOutput{}, reject(inport.ReasonRateLimited)
	}

	// MSG-09: 本文があれば、検証する。本文がないことは、送信の形の誤り(MSG-10)である。
	var body domain.Body
	if in.Body != nil {
		var err error
		if body, err = domain.NewBody(*in.Body); err != nil {
			return inport.MessageOutput{}, reject(bodyReason(err))
		}
	}

	// MSG-10: 会話と相手の、一方だけがある。相手の指定は、識別名と、相手を識別する値の、両方がある。本文がある。
	// 送信の識別子があり、形式が正しい。
	if (in.ConversationID != nil) == hasPartner || (in.Partner == nil) != (in.PartnerID == nil) || in.Body == nil || in.SendID == nil {
		return inport.MessageOutput{}, reject(inport.ReasonInvalidInput)
	}
	sendID, err := domain.ParseSendID(*in.SendID)
	if err != nil {
		return inport.MessageOutput{}, reject(inport.ReasonInvalidInput)
	}

	var pair domain.Pair
	var direction domain.BlockDirection
	if hasPartner {
		// 相手を指定する形(MSG-06)。保管するのは、利用者を識別する値であり、引いた後に、識別名が替わっても、
		// 届く相手は、変わらない(ADR-0014)。
		if pair, err = findSpecifiedPartner(ctx, u.accounts, op, *in.Partner, *in.PartnerID); err != nil {
			return inport.MessageOutput{}, err
		}
		if direction, err = rejectBlockedBy(ctx, u.blocks, op, pair.Other(op.actor)); err != nil {
			return inport.MessageOutput{}, err
		}
	} else {
		// 会話を指定する形。会話は、消えないため、引いてから保管するまでの間に、参加者の判定は、変わらない。
		conv, err := findJoinedConversation(ctx, u.store, op, *in.ConversationID)
		if err != nil {
			return inport.MessageOutput{}, err
		}
		pair = conv.Pair
		if direction, err = directionTo(ctx, u.blocks, op, pair.Other(op.actor)); err != nil {
			return inport.MessageOutput{}, err
		}
	}
	// 双方がブロックしている場合は、MSG-22 を、先に判定する。MSG-23 に当たるのは、会話を指定する形だけである。
	// 判定の後に確定したブロックは、保管の時に、確かめ直さない(ADR-0021)。
	if direction.Blocking {
		return inport.MessageOutput{}, op.denyByBlock(inport.ReasonBlocking)
	}
	if direction.BlockedBy {
		return inport.MessageOutput{}, op.denyByBlock(inport.ReasonSendRefused)
	}

	msg, created, err := u.store.Save(ctx, pair, domain.Draft{Sender: op.actor, SendID: sendID, Body: body, SentAt: sentAt})
	if err != nil {
		return inport.MessageOutput{}, op.fail("メッセージを保管できなかった", err)
	}
	if created {
		// 宛先は、届ける時点の、会話の参加者である(MSG-13)。送信者を含む。
		conv := domain.Conversation{ID: msg.Conversation, Pair: pair}
		u.delivery.Deliver([]domain.UserID{pair.Low(), pair.High()}, outport.Delivered{
			Message: &outport.DeliveredMessage{Conversation: conv, Message: msg},
		})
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
