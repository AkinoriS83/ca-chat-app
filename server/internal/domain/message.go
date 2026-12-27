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
