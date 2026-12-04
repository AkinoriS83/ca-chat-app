package domain

import "time"

// Message は、保管したメッセージである。
type Message struct {
	ConversationID ConversationID
	Seq            int64 // 会話ごとの連番。メッセージの順序(ADR-010)
	SenderID       UserID
	SendID         SendID
	Body           Body
	SentAt         time.Time // 保管先が付けた、送信の日時(UTC)
}

// First は、会話の最初のメッセージであるか(連番が1であるか)を返す。連番は、会話ごとに、1から付く
// (ADR-010)。会話は、最初のメッセージによって、成立する(D-3)。
func (m Message) First() bool {
	return m.Seq == 1
}
