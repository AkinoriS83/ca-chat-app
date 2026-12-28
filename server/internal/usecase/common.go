// Package usecase は、操作ごとの手順を置く(ユースケースの層)。
// import してよいのは、ドメイン、入力ポート、出力ポートである。
//
// 操作ごとに、型を1つ置き、入力ポートの口を、1つ実装する。拒否は、inport.Rejection で返す。
// ドメインのエラーの値は、そのまま返さない。ほかのエラーは、すべて、処理の失敗である(CMN-07)。
package usecase

import (
	"context"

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

// findPartner は、識別名から、相手を引く(CNV-02、MSG-05)。完全に一致する識別名だけが、当たる。
//
// 識別名が、AUTH-05 に当たらない場合と、居ない場合は、見つからない(CNV-04、MSG-12)。自分自身は、相手にできない(CNV-03、MSG-11)。
// 自分自身は、必ず居るため、引いた後に比べても、判定の順(CNV-03、CNV-04)と、結果は、同じである。
func findPartner(ctx context.Context, accounts outport.Accounts, op *operation, rawHandle string) (domain.User, domain.Pair, error) {
	handle, err := domain.NewHandle(rawHandle)
	if err != nil {
		return domain.User{}, domain.Pair{}, reject(inport.ReasonNotFound)
	}
	partner, found, err := accounts.FindByHandle(ctx, handle)
	if err != nil {
		return domain.User{}, domain.Pair{}, op.fail("相手を引けなかった", err)
	}
	if !found {
		return domain.User{}, domain.Pair{}, reject(inport.ReasonNotFound)
	}
	pair, err := domain.NewPair(op.actor, partner.ID)
	if err != nil {
		return domain.User{}, domain.Pair{}, reject(inport.ReasonPartnerIsSelf)
	}
	return partner, pair, nil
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

// toProfile は、利用者を、端末へ渡すデータ構造に詰め替える。
func toProfile(user domain.User) inport.ProfileOutput {
	return inport.ProfileOutput{ID: string(user.ID), Handle: user.Handle.String(), DisplayName: user.DisplayName.String()}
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
