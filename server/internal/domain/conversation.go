package domain

import (
	"errors"
	"time"
)

// ErrSelfConversation は、自分自身を相手とする1on1会話を、作ろうとしたことを示す。
var ErrSelfConversation = errors.New("domain: conversation with oneself")

// DirectPair は、1on1会話の2人である。
// 2人を、識別子の文字列の昇順に並べて保持する。どちらが相手を選んでも、同じ値になる。
// この並びは、保管先の uuid の型の大小と一致する(どちらも、小文字の16進数の、先頭からの比較になる)。
type DirectPair struct {
	low  UserID
	high UserID
}

// NewDirectPair は、2人の組を作る。2人が同じ場合は、ErrSelfConversation を返す。
func NewDirectPair(a, b UserID) (DirectPair, error) {
	if a == b {
		return DirectPair{}, ErrSelfConversation
	}
	if a < b {
		return DirectPair{low: a, high: b}, nil
	}
	return DirectPair{low: b, high: a}, nil
}

// RestoreDirectPair は、保管した値から、2人の組を組み立てる。規則は、確かめない(low が、high より小さく、
// 2人が異なることは、保管先の行が保っている)。呼ぶのは、ポートを実装する adapter と、テスト用のポートの実装だけとする
// (規約)。
func RestoreDirectPair(low, high UserID) DirectPair {
	return DirectPair{low: low, high: high}
}

// Low は、2人のうち、識別子が小さい方を返す。
func (p DirectPair) Low() UserID { return p.low }

// High は、2人のうち、識別子が大きい方を返す。
func (p DirectPair) High() UserID { return p.high }

// ConversationID は、会話の識別子である。UUID の文字列(小文字)で表す。
type ConversationID string

// ErrInvalidConversationID は、会話の識別子の指定が、形式に合わないことを示す。
var ErrInvalidConversationID = errors.New("domain: invalid conversation id")

// ParseConversationID は、要求の文字列から、会話の識別子を読む(ADR-048)。
// 受け付けるのは、小文字の16進数とハイフンからなる、UUID の正規の形(36文字、8-4-4-4-12)だけである。
// 大文字を含む指定は、形式に合わないものとする(サーバーが届ける値は、小文字であり、端末は、届いた値を、
// そのまま使う)。版の桁は、確かめない(保管先の会話の識別子を、作り方によって選り分けない)。
func ParseConversationID(raw string) (ConversationID, error) {
	if len(raw) != 36 {
		return "", ErrInvalidConversationID
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", ErrInvalidConversationID
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return "", ErrInvalidConversationID
			}
		}
	}
	return ConversationID(raw), nil
}

// Conversation は、成立した1on1会話である。
type Conversation struct {
	ID   ConversationID
	Pair DirectPair
}

// ConversationSummary は、会話の一覧の1件である。利用者から見た、成立した1on1会話を表す。
type ConversationSummary struct {
	ID             ConversationID
	Peer           User      // 相手
	LastMessageSeq int64     // 最後のメッセージの連番
	LastMessageAt  time.Time // 最後のメッセージの、送信の日時(UTC)
}
