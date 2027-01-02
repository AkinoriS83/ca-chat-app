// Package usecase は、操作ごとの手順を置く(ユースケースの層)。
// import してよいのは、ドメイン、入力ポート、出力ポートである。
//
// 操作ごとに、型を1つ置き、入力ポートの口を、1つ実装する。拒否は、inport.Rejection で返す。
// ドメインのエラーの値は、そのまま返さない。ほかのエラーは、すべて、処理の失敗である(CMN-07)。
package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// reject は、拒否のエラーを作る。
func reject(reason inport.Reason) error { return inport.Rejection{Reason: reason} }

// authenticate は、伴うログイン状態から、要求を行った利用者を決め、op に入れる(AUTH-02、AUTH-03)。
// ログイン状態を要する、どの操作も、ほかの判定より先に呼ぶ。
//
// 資格がない、形式が正しくない、当たるログイン状態がない、期限を過ぎた、のどの場合も、同じ理由で拒否する。
func authenticate(ctx context.Context, sessions outport.Sessions, op *operation, rawToken string) (domain.Session, error) {
	session, found, err := findSession(ctx, sessions, rawToken)
	if err != nil {
		return domain.Session{}, op.fail("ログイン状態を引けなかった", err)
	}
	if !found || session.ExpiredAt(op.at) {
		return domain.Session{}, op.requireLogin()
	}
	op.actor = session.User
	return session, nil
}

// requireLogin は、ログイン状態による拒否を、記録して、返す(AUTH-03)。
func (o *operation) requireLogin() error {
	o.record(outport.EventLoginRequired)
	return reject(inport.ReasonLoginRequired)
}

// findSession は、資格に当たるログイン状態を引く。資格がない場合と、形式が正しくない場合は、見つからない。期限は、比べない。
func findSession(ctx context.Context, sessions outport.Sessions, rawToken string) (session domain.Session, found bool, err error) {
	token, err := domain.ParseToken(rawToken)
	if err != nil {
		return domain.Session{}, false, nil
	}
	return sessions.FindSession(ctx, token.Hash())
}

// 現在の秘密の照合での、連続した失敗による制限(AUTH-38)。
const (
	currentSecretWindow      = 15 * time.Minute
	currentSecretMaxAttempts = 5
)

// currentSecretAttempts は、現在の秘密の照合の失敗を数える単位と、値を返す。秘密の変更(AUTH-38)と、連絡先の変更の申し込み
// (AUTH-53)が、同じ単位を使い、合わせて数える。
func currentSecretAttempts(user domain.UserID) outport.Limit {
	return outport.Limit{Key: "change:user:" + string(user), Window: currentSecretWindow, Max: currentSecretMaxAttempts}
}

// findPartner は、識別名から、相手を引く(CNV-02)。
//
// 居ない場合は、見つからない(CNV-04)。自分自身は、相手にできない(CNV-03)。自分自身は、必ず居るため、引いた後に比べても、
// 判定の順(CNV-03、CNV-04)と、結果は、同じである。
func findPartner(ctx context.Context, accounts outport.Accounts, op *operation, rawHandle string) (domain.User, domain.Pair, error) {
	partner, err := findUserByHandle(ctx, accounts, op, rawHandle)
	if err != nil {
		return domain.User{}, domain.Pair{}, err
	}
	pair, err := pairWithActor(op, partner)
	return partner, pair, err
}

// findSpecifiedPartner は、相手を指定する送信と、ブロックのために、識別名の利用者が、rawID の利用者であることを確かめて、
// 要求を行った利用者との組を返す(MSG-06、BLK-01)。
//
// 識別名の利用者が、居ない場合と、rawID の利用者でない場合は、見つからない(MSG-12、BLK-05)。どちらも、自分自身のものである場合だけ、
// 相手にできないことを示す(MSG-11、BLK-04)。3つの場合は、重ならないため、引いた後に比べても、判定の順と、結果は、同じである。
func findSpecifiedPartner(ctx context.Context, accounts outport.Accounts, op *operation, rawHandle, rawID string) (domain.Pair, error) {
	partner, err := findUserByHandle(ctx, accounts, op, rawHandle)
	if err != nil {
		return domain.Pair{}, err
	}
	if partner.ID != domain.UserID(rawID) {
		return domain.Pair{}, reject(inport.ReasonNotFound)
	}
	return pairWithActor(op, partner)
}

// findUserByHandle は、識別名に、完全に一致する利用者を引く。識別名が、AUTH-05 に当たらない場合と、居ない場合は、見つからない。
func findUserByHandle(ctx context.Context, accounts outport.Accounts, op *operation, rawHandle string) (domain.User, error) {
	handle, err := domain.NewHandle(rawHandle)
	if err != nil {
		return domain.User{}, reject(inport.ReasonNotFound)
	}
	user, found, err := accounts.FindByHandle(ctx, handle)
	if err != nil {
		return domain.User{}, op.fail("相手を引けなかった", err)
	}
	if !found {
		return domain.User{}, reject(inport.ReasonNotFound)
	}
	return user, nil
}

// pairWithActor は、要求を行った利用者と、相手の組を作る。自分自身は、相手にできない。
func pairWithActor(op *operation, partner domain.User) (domain.Pair, error) {
	pair, err := domain.NewPair(op.actor, partner.ID)
	if err != nil {
		return domain.Pair{}, reject(inport.ReasonPartnerIsSelf)
	}
	return pair, nil
}

// findJoinedConversation は、識別子の会話を引き、要求を行った利用者が、参加者であることを確かめる(CNV-06)。
//
// 形式が正しくない、存在しない、参加者でない、のどの場合も、記録して、同じ理由で拒否する。
func findJoinedConversation(ctx context.Context, store outport.MessageStore, op *operation, rawID string) (domain.Conversation, error) {
	denied := func() (domain.Conversation, error) {
		op.record(outport.EventConversationDenied)
		return domain.Conversation{}, reject(inport.ReasonNotFound)
	}
	id, err := domain.ParseConversationID(rawID)
	if err != nil {
		return denied()
	}
	conv, found, err := store.Find(ctx, id)
	if err != nil {
		return domain.Conversation{}, op.fail("会話を引けなかった", err)
	}
	if !found || !conv.Pair.Includes(op.actor) {
		return denied()
	}
	return conv, nil
}

// directionTo は、要求を行った利用者から見た、partner との間の、ブロックの向きを引く。
func directionTo(ctx context.Context, blocks outport.Blocks, op *operation, partner domain.UserID) (domain.BlockDirection, error) {
	directions, err := blocks.Directions(ctx, op.actor, []domain.UserID{partner})
	if err != nil {
		return domain.BlockDirection{}, op.fail("ブロックの向きを引けなかった", err)
	}
	return directions[partner], nil
}

// rejectBlockedBy は、相手を指定する形の要求について、partner が、要求を行った利用者をブロックしていれば、記録して、
// 見つからないこととして拒否する(CNV-04、MSG-12、BLK-05)。相手が居ない場合と、同じ理由である。要求を行った利用者も、
// ブロックしている場合を含む。拒否しない場合は、引いた向きを返す。
func rejectBlockedBy(ctx context.Context, blocks outport.Blocks, op *operation, partner domain.UserID) (domain.BlockDirection, error) {
	direction, err := directionTo(ctx, blocks, op, partner)
	if err != nil {
		return domain.BlockDirection{}, err
	}
	if direction.BlockedBy {
		return domain.BlockDirection{}, op.denyByBlock(inport.ReasonNotFound)
	}
	return direction, nil
}

// denyByBlock は、ブロックの関係による拒否を、記録して、返す(CMN-12)。記録に、相手を含めない。
func (o *operation) denyByBlock(reason inport.Reason) error {
	o.record(outport.EventBlockDenied)
	return reject(reason)
}

// errPartnerMissing は、会話の相手が、居ない。利用者は、除かれないため、起きないはずである。
var errPartnerMissing = errors.New("会話の相手が、居ない")

// describeListed は、一覧の会話を、並びの通りに、端末へ渡すデータ構造に詰める(CNV-08、CNV-13)。
//
// 相手は、2人のうち、要求を行った利用者でない方である。プロフィール、ブロックの向き、プレゼンス(PRES-04)は、その時点の値を引く。
// プロフィールと、向きは、会話ごとに引かず、まとめて引く。識別名と、プレゼンスを示すかは、向きから決める。プレゼンスを示さない
// 相手の、登録の数は、引かない。
func describeListed(ctx context.Context, accounts outport.Accounts, blocks outport.Blocks, delivery outport.Delivery, op *operation, listed []domain.ListedConversation) ([]inport.ListedConversationOutput, error) {
	ids := make([]domain.UserID, 0, len(listed))
	for _, one := range listed {
		ids = append(ids, one.Conversation.Pair.Other(op.actor))
	}
	partners, err := accounts.FindByIDs(ctx, ids)
	if err != nil {
		return nil, op.fail("会話の相手を引けなかった", err)
	}
	directions, err := blocks.Directions(ctx, op.actor, ids)
	if err != nil {
		return nil, op.fail("ブロックの向きを引けなかった", err)
	}
	described := make([]inport.ListedConversationOutput, 0, len(listed))
	for i, one := range listed {
		partner, found := partners[ids[i]]
		if !found {
			return nil, op.fail("会話の相手を引けなかった", errPartnerMissing)
		}
		direction := directions[partner.ID]
		out := inport.ListedConversationOutput{
			ConversationID: one.Conversation.ID.String(),
			Partner:        toPartnerProfile(partner, direction.ShowsHandle()),
			LastSentAt:     one.LastSentAt,
			Blocking:       direction.Blocking,
		}
		if direction.ShowsPresence() {
			counted, revision := delivery.CountOf(partner.ID)
			presence := toPresence(domain.PresenceOf(counted), revision)
			out.PartnerPresence = &presence
		}
		described = append(described, out)
	}
	return described, nil
}

// toPresence は、プレゼンスと、順を示す値を、端末へ渡すデータ構造に詰め替える。
func toPresence(presence domain.Presence, revision outport.Revision) inport.PresenceOutput {
	return inport.PresenceOutput{Online: presence == domain.Online, Revision: uint64(revision)}
}

// toProfile は、利用者を、端末へ渡すデータ構造に詰め替える。
func toProfile(user domain.User) inport.ProfileOutput {
	return inport.ProfileOutput{ID: string(user.ID), Handle: user.Handle.String(), DisplayName: user.DisplayName.String()}
}

// toPartnerProfile は、相手のプロフィールを、端末へ渡すデータ構造に詰め替える。showsHandle が false の場合は、識別名を、示さない。
func toPartnerProfile(user domain.User, showsHandle bool) inport.PartnerOutput {
	out := inport.PartnerOutput{ID: string(user.ID), DisplayName: user.DisplayName.String()}
	if showsHandle {
		handle := user.Handle.String()
		out.Handle = &handle
	}
	return out
}

// toOutput は、ドメインのメッセージを、端末へ渡すデータ構造に詰め替える。
func toOutput(msg domain.Message) inport.MessageOutput {
	return inport.MessageOutput{
		ConversationID: msg.Conversation.String(),
		Position:       int64(msg.Position),
		Sender:         string(msg.Sender),
		SentAt:         msg.SentAt,
		Body:           msg.Body.String(),
	}
}
