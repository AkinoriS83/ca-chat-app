package domain

import "time"

// Conversation は、成立している会話(CNV-05)。
type Conversation struct {
	ID   ConversationID
	Pair Pair
}

// Draft は、保管する前のメッセージ。
type Draft struct {
	Sender UserID
	SendID SendID
	Body   Body
	// SentAt は、送信の日時。システムが、要求を受け付けた時点である(MSG-07)。
	SentAt time.Time
}

// Message は、保管したメッセージ。送信の識別子は、読むものがないため、持たない。
type Message struct {
	Conversation ConversationID
	Position     Position
	Sender       UserID
	Body         Body
	SentAt       time.Time
}

// ListedConversation は、会話の一覧の1件のうち、保管から求まるもの(CNV-08)。
type ListedConversation struct {
	Conversation Conversation
	// LastSentAt は、最後の送信の日時。その会話のメッセージの、送信の日時のうち、最も新しいものである。
	LastSentAt time.Time
}

// Position は、一覧の並びの中の、この会話の位置を返す。
func (l ListedConversation) Position() ListPosition {
	return ListPosition{LastSentAt: l.LastSentAt, ID: l.Conversation.ID}
}
