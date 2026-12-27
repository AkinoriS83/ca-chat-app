// Package usecase は、操作ごとの手順を置く(ユースケースの層)。
// import してよいのは、ドメイン、入力ポート、出力ポートである。
//
// 操作ごとに、型を1つ置き、入力ポートの口を、1つ実装する。拒否は、inport.Rejection で返す。
// 生成の関数は、入力ポートの口の型で返す。組み立てが、入力ポートを import せずに、ハンドラーへ渡せるようにするためである
// (構造の検査は、ユースケースの型の値を、そのままハンドラーへ渡す記述を、止める)。
// ドメインのエラーの値は、そのまま返さない。ほかのエラーは、すべて、処理の失敗である(CMN-07)。
package usecase

import (
	"context"
	"fmt"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// reject は、拒否のエラーを作る。
func reject(reason inport.Reason) error { return inport.Rejection{Reason: reason} }

// failure は、処理の失敗のエラーを作る(CMN-07)。文面に、入力の値を含めない(CMN-04)。
func failure(what string, err error) error {
	return fmt.Errorf("usecase: %s: %w", what, err)
}

// resolveActor は、操作する利用者を確かめる(仮実装、AUTH-03)。どの操作も、ほかの判定より先に呼ぶ。
//
// 名乗りがない要求と、居ない利用者を名乗る要求を、拒否する。秘密による照合は、行わない(AUTH-02)。
func resolveActor(users outport.Users, actor string) (domain.UserID, error) {
	id := domain.UserID(actor)
	if actor == "" || !users.Exists(id) {
		return "", reject(inport.ReasonUnknownUser)
	}
	return id, nil
}

// findJoinedConversation は、識別子の会話を引き、actor が、参加者であることを確かめる(CNV-06)。
//
// 形式が正しくない、存在しない、参加者でない、のどの場合も、同じ理由で拒否する。
func findJoinedConversation(ctx context.Context, store outport.MessageStore, actor domain.UserID, rawID string) (domain.Conversation, error) {
	id, err := domain.ParseConversationID(rawID)
	if err != nil {
		return domain.Conversation{}, reject(inport.ReasonNotFound)
	}
	conv, found, err := store.Find(ctx, id)
	if err != nil {
		return domain.Conversation{}, failure("会話を引けなかった", err)
	}
	if !found || !conv.Pair.Includes(actor) {
		return domain.Conversation{}, reject(inport.ReasonNotFound)
	}
	return conv, nil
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
