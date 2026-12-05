package usecase

import (
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errSenderNotParticipant は、保管したメッセージの送信者が、会話の参加者でないことを示す。
// 保管先の内容が壊れている場合にだけ起こる。完了できなかったものとして扱う。
var errSenderNotParticipant = errors.New("usecase: message sender is not a participant")

// toMessageView は、domain のメッセージを、出力のデータ構造に詰め替える。
// viewer は、出力を受ける利用者(操作した利用者)、peer は、会話の相手である。Own は、送信者が viewer であるかである
// (ADR-048)。送信者が、2人のどちらでもない場合は、エラーを返す。
func toMessageView(msg domain.Message, viewer, peer domain.User) (MessageView, error) {
	if msg.SenderID != viewer.ID && msg.SenderID != peer.ID {
		return MessageView{}, errSenderNotParticipant
	}
	return MessageView{
		ConversationID: string(msg.ConversationID),
		Seq:            msg.Seq,
		Own:            msg.SenderID == viewer.ID,
		SendID:         msg.SendID.String(),
		Body:           msg.Body.String(),
		SentAt:         msg.SentAt,
	}, nil
}

// toUserView は、domain の利用者を、出力のデータ構造に詰め替える。連絡先と、プロフィールの番号は、含めない。
func toUserView(user domain.User) UserView {
	return UserView{Handle: user.Handle.String(), DisplayName: user.DisplayName.String()}
}

// toProfileView は、domain の利用者を、番号を持つ、出力のデータ構造に詰め替える(ADR-049)。
// 本人と、成立した会話の相手にだけ使う。
func toProfileView(user domain.User) ProfileView {
	return ProfileView{Handle: user.Handle.String(), DisplayName: user.DisplayName.String(), Revision: user.ProfileRevision}
}

// toPresenceView は、domain のプレゼンスを、出力のデータ構造に詰め替える。会話の識別子と、オンラインかどうかだけを
// 含める(PS-13、ADR-048)。
func toPresenceView(conversation domain.ConversationID, p domain.Presence) PresenceView {
	return PresenceView{ConversationID: string(conversation), Online: p.Online}
}
