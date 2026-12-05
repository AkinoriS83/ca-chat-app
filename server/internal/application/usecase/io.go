// Package usecase は、ユースケースと、その入力・出力のデータ構造を置く。
// 入力と出力には、domain の型を含めない(ADR-005「型参照の範囲」)。
package usecase

import (
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
)

// MessageView は、ユースケースが出力するメッセージである。送信者の識別名と表示名は、持たない(ADR-048、ADR-049)。
type MessageView struct {
	ConversationID string // 会話の識別子
	Seq            int64
	Own            bool   // 送信者が、操作した利用者であるか
	SendID         string // 送信の識別子(ADR-036)。送信者が誰であっても含める
	Body           string
	SentAt         time.Time
}

// ProfileView は、ユースケースが出力する、プロフィールの番号を持つ利用者である(ADR-049)。
// 本人と、成立した会話の相手についてだけ出力する。連絡先は、含めない。
type ProfileView struct {
	Handle      string
	DisplayName string
	Revision    int64
}

// SendMessageInput は、「メッセージを送る」の入力である。Peer は、識別名である。Source は、送信元である。
type SendMessageInput struct {
	Actor  Actor  // 操作を行う利用者
	Source string // 送信元
	Peer   string // 相手
	SendID string // 送信の識別子
	Body   string // 本文
	// Malformed は、要求が、形式に合わないことを示す。SendID と Body は、空である。
	// 形式に合わない要求も、adapter は拒否せずに、ユースケースを呼ぶ。ログイン状態の確認を、
	// 形式の確認より先に行うためである(RL-15)。
	Malformed bool
}

// SendConversationMessageInput は、「メッセージを送る」の、識別子による指定の入力である(ADR-048)。
// Conversation は、会話の識別子の指定である。そのほかの項目は、SendMessageInput と同じである。
type SendConversationMessageInput struct {
	Actor        Actor
	Source       string
	Conversation string
	SendID       string
	Body         string
	Malformed    bool
}

// SendMessageOutput は、「メッセージを送る」の出力である。
type SendMessageOutput struct {
	Message MessageView
}

// ReadHistoryInput は、「会話の履歴を読む」の入力である。Peer は、識別名である。
type ReadHistoryInput struct {
	Actor  Actor  // 操作を行う利用者
	Source string // 送信元
	Peer   string // 相手
	// Before は、取得を始める位置の指定(この連番より前)である。HasBefore が偽の場合は、最新のメッセージから読む。
	Before    string
	HasBefore bool
	// After は、古い方から取得する位置の指定(この連番より後)である(切断からの復帰。RC-08)。
	// HasBefore と HasAfter が、ともに真の入力は、形式が正しくないものとして拒否する(RC-13)。
	After    string
	HasAfter bool
	// Malformed は、位置の指定が、形式に合わないことを示す(同じ名前の指定が、複数ある)。
	// adapter は拒否せずに、ユースケースを呼ぶ(SendMessageInput と同じ扱い)。
	Malformed bool
}

// ReadConversationHistoryInput は、「会話の履歴を読む」の、識別子による指定の入力である(ADR-048)。
// Conversation は、会話の識別子の指定である。そのほかの項目は、ReadHistoryInput と同じである。
type ReadConversationHistoryInput struct {
	Actor        Actor
	Source       string
	Conversation string
	Before       string
	HasBefore    bool
	After        string
	HasAfter     bool
	Malformed    bool
}

// ReadHistoryOutput は、「会話の履歴を読む」の出力である。識別子による指定でも、同じ型を返す。
// ConversationID と Peer は、Established が真の場合だけ、値を持つ(ADR-048、ADR-049)。
type ReadHistoryOutput struct {
	Established    bool
	ConversationID string
	Peer           ProfileView
	Messages       []MessageView // 連番の順
	HasOlder       bool          // 返したものより古いメッセージがあるか。入力が HasAfter を持つ場合は、判定しない
	HasNewer       bool          // 返したものより新しいメッセージがあるか。入力が HasAfter を持つ場合だけ、判定する
}

// ConversationView は、ユースケースが出力する、会話の一覧の1件である。
// 連絡先と、利用者の識別子は、含めない(CH-08)。会話の識別子は、含める(ADR-048)。
type ConversationView struct {
	ConversationID string
	Peer           ProfileView
	LastMessageSeq int64
	LastMessageAt  time.Time
}

// ListConversationsInput は、「会話の一覧を取得する」の入力である。
type ListConversationsInput struct {
	Actor  Actor  // 操作を行う利用者
	Source string // 送信元
	// Cursor は、取得を始める位置の指定である。HasCursor が偽の場合は、先頭から読む。
	Cursor    string
	HasCursor bool
	// Malformed は、位置の指定が、形式に合わないことを示す(ReadHistoryInput と同じ扱い)。
	Malformed bool
}

// ListConversationsOutput は、「会話の一覧を取得する」の出力である。
type ListConversationsOutput struct {
	Conversations []ConversationView // 最後のメッセージの日時が、新しい順
	NextCursor    string             // 続きを始める位置。続きがない場合は、空
}

// AcceptConnectionInput は、「リアルタイムの接続を受け付ける」の入力である。
type AcceptConnectionInput struct {
	Actor  Actor  // 操作を行う利用者
	Source string // 送信元
	// Malformed は、WebSocket の接続を確立する要求でないことを示す(SendMessageInput と同じ扱い)。
	Malformed bool
	// Connection は、接続への書き込み口である。
	// 入力に、port の型を含めるのは、ADR-005 が定める例外である。
	Connection port.ConnectionSink
}

// AcceptConnectionOutput は、「リアルタイムの接続を受け付ける」の出力である。
type AcceptConnectionOutput struct {
	// Self は、接続を登録した後に読んだ、本人のプロフィールである(ADR-049)。
	Self ProfileView
	// Presences は、プレゼンスの一覧である。接続した利用者と、成立した会話を共有する、すべての利用者を含む。
	// 利用者自身は、含めない。順は、定めない(ADR-040)。
	Presences []PresenceView
}

// PresenceView は、ユースケースが出力する、利用者のプレゼンスである。接続した利用者と、その利用者の間の、
// 会話の識別子と、オンラインかどうかだけを持つ(PS-13、ADR-048)。
type PresenceView struct {
	ConversationID string
	Online         bool
}

// CloseConnectionInput は、「接続の終わりを受ける」の入力である。
type CloseConnectionInput struct {
	Connection port.ConnectionSink
}

// Actor は、操作を行う利用者である。ユースケースを呼ぶ adapter が、要求から取り出して、
// そのまま渡す(ADR-019)。添えられていなければ、空の文字列である。確かめるのは、usecase である。
type Actor struct {
	Credential string // ログイン状態を示す資格
	SessionID  string // ログイン状態の識別子
}

// UserView は、ユースケースが出力する利用者である。識別名と表示名だけを持つ(RL-27)。
type UserView struct {
	Handle      string
	DisplayName string
}

// RequestSignupInput は、「登録を申し込む」の入力である。Source は、送信元である。
//
// DisplayLanguage は、要求に添えられた、端末の表示言語の指定である。添えられていない場合は、空の文字列である。
// 案内の言語を選ぶことにだけ使う。対応する言語でない指定でも、拒否しない(ML-D5)。
type RequestSignupInput struct {
	Contact         string
	DisplayLanguage string
	Source          string
}

// CompleteSignupInput は、「登録を完了する」の入力である。Credential は、確認のための資格である。
type CompleteSignupInput struct {
	Credential  string
	Handle      string
	DisplayName string
	Secret      string
	Source      string
}

// LoginInput は、「ログインする」の入力である。
type LoginInput struct {
	Credential string // 要求に付いていた、ログイン状態を示す資格。なければ、空
	Contact    string
	Secret     string
	Source     string
}

// LoginOutput は、「ログインする」の出力である。資格を含む出力は、これだけである(ADR-019)。
type LoginOutput struct {
	Credential string // 新しく与えた資格。adapter は、Cookie にだけ載せる
	SessionID  string
	ExpiresAt  time.Time
	User       ProfileView
}

// CurrentSessionInput は、「現在のログイン状態を確かめる」の入力である。
type CurrentSessionInput struct {
	Credential string
	Source     string
}

// CurrentSessionOutput は、「現在のログイン状態を確かめる」の出力である。
// SessionID と User は、Authenticated が真の場合だけ、値を持つ。
type CurrentSessionOutput struct {
	Authenticated bool
	SessionID     string
	User          ProfileView
}

// LogoutInput は、「ログアウトする」の入力である。
type LogoutInput struct {
	Actor  Actor
	Source string
}

// FindPeerInput は、「相手を特定する」の入力である。Handle は、相手の識別名である。
type FindPeerInput struct {
	Actor  Actor
	Source string
	Handle string
}

// FindPeerOutput は、「相手を特定する」の出力である。識別名は、相手が最後に保存した通りである。
// ConversationID と Revision は、Established が真の場合だけ、値を持つ(ADR-048、ADR-049)。
type FindPeerOutput struct {
	Peer           UserView
	Established    bool
	ConversationID string
	Revision       int64
}

// RequestSecretResetInput は、「秘密の再設定を申し込む」の入力である。DisplayLanguage の扱いは、
// RequestSignupInput と同じである。
type RequestSecretResetInput struct {
	Contact         string
	DisplayLanguage string
	Source          string
}

// CompleteSecretResetInput は、「秘密の再設定を完了する」の入力である。Credential は、再設定の資格、Secret は、
// 新しい秘密である。
type CompleteSecretResetInput struct {
	Credential string
	Secret     string
	Source     string
}

// ChangeSecretInput は、「秘密を変更する」の入力である。
type ChangeSecretInput struct {
	Actor         Actor
	Source        string
	CurrentSecret string // 現在の秘密。照合だけを行う
	Secret        string // 新しい秘密
	// Malformed は、要求が、形式に合わないことを示す(SendMessageInput と同じ扱い)。
	Malformed bool
}

// ReadOwnContactInput は、「本人の連絡先を取得する」の入力である。
type ReadOwnContactInput struct {
	Actor  Actor
	Source string
}

// ReadOwnContactOutput は、「本人の連絡先を取得する」の出力である。連絡先を運ぶ出力は、これだけである(ADR-046)。
type ReadOwnContactOutput struct {
	Contact string
}

// RequestContactChangeInput は、「連絡先の変更を申し込む」の入力である。Contact は、新しい連絡先である。
// DisplayLanguage の扱いは、RequestSignupInput と同じである。
type RequestContactChangeInput struct {
	Actor           Actor
	Source          string
	CurrentSecret   string
	Contact         string
	DisplayLanguage string
	// Malformed は、要求が、形式に合わないことを示す(SendMessageInput と同じ扱い)。
	Malformed bool
}

// CompleteContactChangeInput は、「連絡先の変更を完了する」の入力である。Credential は、変更の資格である。
type CompleteContactChangeInput struct {
	Actor      Actor
	Source     string
	Credential string
	// Malformed は、要求が、形式に合わないことを示す(SendMessageInput と同じ扱い)。
	Malformed bool
}

// SaveProfileInput は、「プロフィールを保存する」の入力である(UC-05)。Has が偽の項目は、変えない(PF-D5)。
type SaveProfileInput struct {
	Actor          Actor
	Source         string
	Handle         string
	HasHandle      bool
	DisplayName    string
	HasDisplayName bool
	// Malformed は、要求が、形式に合わないことを示す(SendMessageInput と同じ扱い)。
	Malformed bool
}

// SaveProfileOutput は、「プロフィールを保存する」の出力である。保存の後の、本人のプロフィールである。
type SaveProfileOutput struct {
	Profile ProfileView
}
