package wsdelivery

import (
	"encoding/json"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// 配信の内容(通信の形式の JSON)を組み立てる。内容は、届ける相手ごとに作る(ADR-048)。

// encodeMessageEvent は、recipient に届ける MessageEvent の JSON を組み立てる。送信者が recipient 自身であるか
// (own)と、recipient から見た相手(peer)の、番号を持つプロフィールを含める(ADR-048、ADR-049)。
func encodeMessageEvent(recipient, peer domain.User, msg domain.Message) ([]byte, bool) {
	data, err := json.Marshal(openapi.MessageEvent{
		Type:    openapi.MessageEventTypeMessage,
		Message: toMessage(recipient.ID, msg),
		Peer:    toProfile(peer),
	})
	if err != nil {
		return nil, false
	}
	return data, true
}

// encodePresenceEvent は、PresenceEvent の JSON を組み立てる。届ける相手と、その利用者の間の、会話の識別子と、
// オンラインかどうかだけを含める(PS-13、ADR-048)。
func encodePresenceEvent(conversation domain.ConversationID, online bool) ([]byte, bool) {
	data, err := json.Marshal(openapi.PresenceEvent{
		Type:     openapi.PresenceEventTypePresence,
		Presence: openapi.Presence{ConversationId: string(conversation), Online: online},
	})
	if err != nil {
		return nil, false
	}
	return data, true
}

// encodeProfileEvent は、ProfileEvent の JSON を組み立てる。conversation が空であれば、本人に届けるものとし、
// 会話の識別子を含めない(DD-23)。
func encodeProfileEvent(subject domain.User, conversation domain.ConversationID) ([]byte, bool) {
	event := openapi.ProfileEvent{Type: openapi.ProfileEventTypeProfile, Profile: toProfile(subject)}
	if conversation != "" {
		id := string(conversation)
		event.ConversationId = &id
	}
	data, err := json.Marshal(event)
	if err != nil {
		return nil, false
	}
	return data, true
}

// toMessage は、domain のメッセージを、recipient に届ける、通信の形式に変換する。
// 同じ変換が、HTTP の操作を受ける adapter(httpapi)にもある。2つの adapter は、互いに import できない
// ためである。食い違いは、サーバーの振る舞いのテストで検出する(ADR-005 の Consequences)。
// 送信者と、届ける相手の識別子を比べるだけであり、domain の判定は、呼ばない(ADR-048)。
func toMessage(recipient domain.UserID, msg domain.Message) openapi.Message {
	return openapi.Message{
		ConversationId: string(msg.ConversationID),
		Own:            msg.SenderID == recipient,
		Seq:            msg.Seq,
		SendId:         msg.SendID.String(),
		Body:           msg.Body.String(),
		SentAt:         msg.SentAt.UTC(),
	}
}

// toProfile は、domain の利用者を、番号を持つ、通信の形式に変換する(ADR-049)。
func toProfile(user domain.User) openapi.Profile {
	return openapi.Profile{Handle: user.Handle.String(), DisplayName: user.DisplayName.String(), Revision: user.ProfileRevision}
}
