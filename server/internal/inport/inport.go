// Package inport は、ハンドラーが呼ぶ口、端末へ届ける口、受け渡すデータ構造、拒否の理由を置く(入力ポートの層)。
// ほかの層を、import しない。
//
// 口のメソッドは、引数か戻り値に、このパッケージが定義する型を、必ず含める。
package inport

import (
	"context"
	"time"
)

// FindConversation は、相手との1on1会話を求める(CNV-02)。
type FindConversation interface {
	Execute(ctx context.Context, in FindConversationInput) (FindConversationOutput, error)
}

// SendMessage は、メッセージを送信する(MSG-05)。
type SendMessage interface {
	Execute(ctx context.Context, in SendMessageInput) (MessageOutput, error)
}

// ReadHistory は、会話の履歴を取得する(MSG-15)。
type ReadHistory interface {
	Execute(ctx context.Context, in ReadHistoryInput) (ReadHistoryOutput, error)
}

// Subscribe は、配信を受け始める(MSG-13)。unsubscribe は、登録を解除する。何度呼んでもよい。
type Subscribe interface {
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (unsubscribe func(), err error)
}

// DeliverySink は、入力ポートが定義する、端末へ届ける口。ハンドラーが、配信の接続ごとに実装する。
type DeliverySink interface {
	// Deliver は、メッセージを、端末へ渡す。呼び出した側を、待たせない。
	Deliver(out MessageOutput)
}

// 入力のデータ構造の Actor は、名乗られた利用者の識別子である(仮実装、AUTH-02)。名乗りがない場合は、空である。

// FindConversationInput は、FindConversation の入力。
type FindConversationInput struct {
	Actor   string
	Partner string
}

// FindConversationOutput は、FindConversation の結果。
type FindConversationOutput struct {
	Established bool
	// ConversationID は、Established が true の場合にだけ、入る。
	ConversationID string
}

// SendMessageInput は、SendMessage の入力。nil は、指定がないことを表す(MSG-10)。
type SendMessageInput struct {
	Actor          string
	ConversationID *string
	Partner        *string
	SendID         *string
	Body           *string
}

// ReadHistoryInput は、ReadHistory の入力。
type ReadHistoryInput struct {
	Actor          string
	ConversationID string
	// Before は、起点のメッセージの順序。nil は、指定がないことを表す。
	Before *string
}

// ReadHistoryOutput は、ReadHistory の結果。
type ReadHistoryOutput struct {
	// Messages は、順序の昇順である。
	Messages []MessageOutput
	// HasMore は、より古いメッセージが、残っているかを示す。
	HasMore bool
}

// SubscribeInput は、Subscribe の入力。
type SubscribeInput struct {
	Actor string
}

// MessageOutput は、端末へ渡すメッセージ。送信の完了、履歴、配信で使う(MSG-07、MSG-13、MSG-15)。
type MessageOutput struct {
	ConversationID string
	Position       int64
	Sender         string
	SentAt         time.Time
	Body           string
}

// Reason は、拒否の理由。
type Reason int

// 拒否の理由。同じ応答にすると、仕様が定めた拒否(CNV-06、MSG-12、MSG-16。MSG-17 の2つの場合)は、理由を、1つにする。
const (
	// ReasonCrossOrigin は、別の出所からの要求である(CMN-03)。ハンドラーが作る。
	ReasonCrossOrigin Reason = iota + 1
	// ReasonUnreadable は、内容を読み取れない要求である(CMN-10)。ハンドラーが作る。
	ReasonUnreadable
	// ReasonUnknownUser は、利用者を確かめられない(AUTH-03)。
	ReasonUnknownUser
	// ReasonBodyInvalidChar は、本文に、使えない文字がある(MSG-09。MSG-01、MSG-03)。MSG-01 は、ハンドラーも作る。
	ReasonBodyInvalidChar
	// ReasonBodyTooLong は、本文が、長すぎる(MSG-09。MSG-02)。
	ReasonBodyTooLong
	// ReasonBodyEmpty は、本文が、空である(MSG-09。MSG-04)。
	ReasonBodyEmpty
	// ReasonInvalidInput は、入力が正しくない(MSG-10、MSG-17)。
	ReasonInvalidInput
	// ReasonPartnerIsSelf は、相手が、自分自身である(CNV-03、MSG-11)。
	ReasonPartnerIsSelf
	// ReasonNotFound は、見つからない(CNV-04、CNV-06、MSG-12、MSG-16)。
	ReasonNotFound
)

// Rejection は、拒否を表すエラー。口が返す、ほかのエラーは、すべて、処理の失敗である(CMN-07)。
type Rejection struct {
	Reason Reason
}

// Error は、拒否であることだけを示す。入力の値を含めない(CMN-04)。
func (r Rejection) Error() string { return "要求を、拒否した" }
