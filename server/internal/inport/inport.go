// Package inport は、ハンドラーが呼ぶ口、端末へ届ける口、受け渡すデータ構造、拒否の理由を置く(入力ポートの層)。
// ほかの層を、import しない。
//
// 口のメソッドは、引数か戻り値に、このパッケージが定義する型を、必ず含める。
package inport

import (
	"context"
	"time"
)

// ApplyRegistration は、登録を申し込む(AUTH-08)。
type ApplyRegistration interface {
	Execute(ctx context.Context, in ApplyRegistrationInput) error
}

// CompleteRegistration は、登録を完了する(AUTH-11)。
type CompleteRegistration interface {
	Execute(ctx context.Context, in CompleteRegistrationInput) error
}

// Login は、ログインする(AUTH-19)。
type Login interface {
	Execute(ctx context.Context, in LoginInput) (LoginOutput, error)
}

// Logout は、ログアウトする(AUTH-25)。
type Logout interface {
	Execute(ctx context.Context, in LogoutInput) error
}

// CurrentUser は、ログイン状態を確かめ、ログインしている利用者を返す(AUTH-23)。
type CurrentUser interface {
	Execute(ctx context.Context, in CurrentUserInput) (ProfileOutput, error)
}

// ApplyReset は、再設定を申し込む(AUTH-28)。
type ApplyReset interface {
	Execute(ctx context.Context, in ApplyResetInput) error
}

// CompleteReset は、再設定を完了する(AUTH-30)。
type CompleteReset interface {
	Execute(ctx context.Context, in CompleteResetInput) error
}

// ChangeSecret は、認証に用いる秘密を変更する(AUTH-36)。
type ChangeSecret interface {
	Execute(ctx context.Context, in ChangeSecretInput) error
}

// EditProfile は、プロフィールを編集する(AUTH-43)。結果は、変更後のプロフィールである。
type EditProfile interface {
	Execute(ctx context.Context, in EditProfileInput) (ProfileOutput, error)
}

// ApplyContactChange は、連絡先の変更を申し込む(AUTH-49)。
type ApplyContactChange interface {
	Execute(ctx context.Context, in ApplyContactChangeInput) error
}

// ConfirmContactChange は、連絡先の確認を完了する(AUTH-51)。
type ConfirmContactChange interface {
	Execute(ctx context.Context, in ConfirmContactChangeInput) error
}

// PurgeExpired は、有効期限を過ぎた申し込みと、ログイン状態、期間を過ぎた計数の記録を消す(AUTH-10、AUTH-29、AUTH-50)。時間で呼ばれる。
type PurgeExpired interface {
	Execute(ctx context.Context, in PurgeExpiredInput) error
}

// FindConversation は、相手との1on1会話を求める(CNV-02)。
type FindConversation interface {
	Execute(ctx context.Context, in FindConversationInput) (FindConversationOutput, error)
}

// ListConversations は、会話の一覧を取得する(CNV-08)。
type ListConversations interface {
	Execute(ctx context.Context, in ListConversationsInput) (ListConversationsOutput, error)
}

// ReadListedConversation は、一覧の1件分を取得する(CNV-13)。
type ReadListedConversation interface {
	Execute(ctx context.Context, in ReadListedConversationInput) (ListedConversationOutput, error)
}

// SendMessage は、メッセージを送信する(MSG-05)。
type SendMessage interface {
	Execute(ctx context.Context, in SendMessageInput) (MessageOutput, error)
}

// ReadHistory は、会話の履歴を取得する(MSG-15)。
type ReadHistory interface {
	Execute(ctx context.Context, in ReadHistoryInput) (ReadHistoryOutput, error)
}

// BlockPartner は、相手をブロックする(BLK-01)。既にブロックしていた場合も、エラーにしない。
type BlockPartner interface {
	Execute(ctx context.Context, in BlockPartnerInput) error
}

// UnblockPartner は、ブロックを解除する(BLK-06)。
type UnblockPartner interface {
	Execute(ctx context.Context, in UnblockPartnerInput) error
}

// ListBlockedPartners は、ブロックしている相手の一覧を取得する(BLK-10)。
type ListBlockedPartners interface {
	Execute(ctx context.Context, in ListBlockedPartnersInput) (ListBlockedPartnersOutput, error)
}

// Subscribe は、配信を受け始める(MSG-13、PRES-04)。Subscription は、その接続について、ハンドラーが、出来事を知らせる関数の組である。
type Subscribe interface {
	Execute(ctx context.Context, in SubscribeInput, sink DeliverySink) (SubscribeOutput, Subscription, error)
}

// Subscription は、1つの配信の接続について、出来事を知らせる関数の組(ADR-0020)。Execute が、エラーを返した場合は、空である。
//
// 接続ごとに、1つの処理から、Established、Disconnected、Released の順に、それぞれ、多くとも1度、呼ぶ。
// どれも、エラーを返さない。サーバーが停止する時は、呼ばない。
type Subscription struct {
	// Established は、接続を受け付けたことを知らせる(PRES-01)。接続を受け付けた場合にだけ、呼ぶ。
	Established func(ctx context.Context)

	// Disconnected は、接続が切れたこと(受け付けの失敗を含む)を知らせる。以後、口には、何も届かない。
	// releaseAt は、数えるのをやめる時点である(PRES-02)。過ぎている場合は、待たずに、Released を呼ぶ。
	Disconnected func(ctx context.Context) (releaseAt time.Time)

	// Released は、releaseAt まで待った後に、呼ぶ。それより前に呼んだ場合は、何も起きない。
	Released func(ctx context.Context)
}

// DeliverySink は、入力ポートが定義する、端末へ届ける口。ハンドラーが、配信の接続ごとに実装する。
// どの操作も、呼び出した側を、待たせない。
type DeliverySink interface {
	// Deliver は、届ける内容を、端末へ渡す。
	Deliver(out DeliveryOutput)

	// Terminate は、ログイン状態が無効になり、以後、届けないことを伝える(AUTH-26)。
	Terminate()
}

// Caller は、要求に伴うもの。
type Caller struct {
	// Token は、ログイン状態を示す資格。ない場合は、空である。形式は、確かめていない(AUTH-03)。
	Token string
	// Source は、送信元。頻度の上限を数える単位と、記録に使う(CMN-11、CMN-12)。
	Source string
}

// ApplyRegistrationInput は、ApplyRegistration の入力。nil は、項目がないことを表す。
type ApplyRegistrationInput struct {
	Caller
	Contact *string
	// Language は、添えられた表示言語。nil は、項目がないか、文字列でないことを表す。
	// 対応する言語を示すかは、確かめていない(LNG-07)。
	Language *string
}

// CompleteRegistrationInput は、CompleteRegistration の入力。nil は、項目がないことを表す。
type CompleteRegistrationInput struct {
	Caller
	Confirmation *string
	Handle       *string
	DisplayName  *string
	Secret       *string
}

// LoginInput は、Login の入力。nil は、項目がないことを表す。
type LoginInput struct {
	Caller
	Contact *string
	Secret  *string
}

// LoginOutput は、Login の結果。
type LoginOutput struct {
	// Token は、与えた、ログイン状態を示す資格。
	Token string
	// ExpiresAt は、ログイン状態の有効期限(AUTH-24)。
	ExpiresAt time.Time
	User      ProfileOutput
}

// ProfileOutput は、利用者のプロフィール。ID は、システムが決めた、利用者を識別する値である。
type ProfileOutput struct {
	ID          string
	Handle      string
	DisplayName string
}

// LogoutInput は、Logout の入力。
type LogoutInput struct{ Caller }

// CurrentUserInput は、CurrentUser の入力。
type CurrentUserInput struct{ Caller }

// ApplyResetInput は、ApplyReset の入力。nil は、項目がないことを表す。Language は、ApplyRegistrationInput と同じである。
type ApplyResetInput struct {
	Caller
	Contact  *string
	Language *string
}

// CompleteResetInput は、CompleteReset の入力。nil は、項目がないことを表す。Language は、ApplyRegistrationInput と同じである。
type CompleteResetInput struct {
	Caller
	// Reset は、再設定のための資格。形式は、確かめていない。
	Reset    *string
	Secret   *string
	Language *string
}

// ChangeSecretInput は、ChangeSecret の入力。nil は、項目がないことを表す。
type ChangeSecretInput struct {
	Caller
	Current *string
	New     *string
}

// EditProfileInput は、EditProfile の入力。nil は、項目がないことを表す。伴わない項目は、変えない。
type EditProfileInput struct {
	Caller
	Handle      *string
	DisplayName *string
}

// ApplyContactChangeInput は、ApplyContactChange の入力。nil は、項目がないことを表す。Language は、ApplyRegistrationInput と同じである。
type ApplyContactChangeInput struct {
	Caller
	// Current は、現在の秘密。
	Current *string
	// Contact は、新しい連絡先。
	Contact  *string
	Language *string
}

// ConfirmContactChangeInput は、ConfirmContactChange の入力。nil は、項目がないことを表す。
type ConfirmContactChangeInput struct {
	Caller
	// Change は、変更のための資格。形式は、確かめていない。
	Change *string
}

// PurgeExpiredInput は、PurgeExpired の入力。項目は、ない。
type PurgeExpiredInput struct{}

// FindConversationInput は、FindConversation の入力。
type FindConversationInput struct {
	Caller
	// Partner は、相手の識別名。指定がない場合は、空である。
	Partner string
}

// FindConversationOutput は、FindConversation の結果。
type FindConversationOutput struct {
	Partner     ProfileOutput
	Established bool
	// ConversationID は、Established が true の場合にだけ、入る。
	ConversationID string
	// Blocking は、要求を行った利用者が、相手をブロックしていることを示す(CNV-02)。
	Blocking bool
}

// ListConversationsInput は、ListConversations の入力。
type ListConversationsInput struct {
	Caller
	// After は、続きの位置を示す値。nil は、指定がないことを表す。形式は、確かめていない。
	After *string
}

// ListConversationsOutput は、ListConversations の結果。
type ListConversationsOutput struct {
	// Conversations は、CNV-08 の並びである。
	Conversations []ListedConversationOutput
	// Next は、続きの位置を示す値。nil は、続きが、残っていないことを表す。
	Next *string
}

// ReadListedConversationInput は、ReadListedConversation の入力。
type ReadListedConversationInput struct {
	Caller
	ConversationID string
}

// PresenceOutput は、端末へ渡すプレゼンス(PRES-04)。
type PresenceOutput struct {
	// Online は、オンラインであるか。false は、オフラインである。
	Online bool
	// Revision は、順を示す値。同じ利用者のプレゼンスについて、大きいほど、後に定めたものである。
	Revision uint64
}

// ListedConversationOutput は、一覧の1件。連絡先は、持たない(CNV-08)。
type ListedConversationOutput struct {
	ConversationID string
	Partner        PartnerOutput
	// PartnerPresence は、相手の、応答を作る時点のプレゼンス。nil は、示さないことを表す(PRES-04)。
	PartnerPresence *PresenceOutput
	// LastSentAt は、最後の送信の日時。
	LastSentAt time.Time
	// Blocking は、要求を行った利用者が、相手をブロックしていることを示す。
	Blocking bool
}

// SendMessageInput は、SendMessage の入力。nil は、指定がないことを表す(MSG-10)。
type SendMessageInput struct {
	Caller
	ConversationID *string
	// Partner は、相手の識別名。
	Partner *string
	// PartnerID は、相手を識別する値。形式は、確かめていない。
	PartnerID *string
	SendID    *string
	Body      *string
}

// BlockPartnerInput は、BlockPartner の入力。nil は、指定がないことを表す(BLK-03)。項目は、SendMessageInput の、
// 同じ名前のものと同じである。
type BlockPartnerInput struct {
	Caller
	ConversationID *string
	Partner        *string
	PartnerID      *string
}

// UnblockPartnerInput は、UnblockPartner の入力。
type UnblockPartnerInput struct {
	Caller
	// PartnerID は、相手を識別する値。指定がない場合は、空である。形式は、確かめていない。
	PartnerID string
}

// ListBlockedPartnersInput は、ListBlockedPartners の入力。After は、ListConversationsInput と同じである。
type ListBlockedPartnersInput struct {
	Caller
	After *string
}

// ListBlockedPartnersOutput は、ListBlockedPartners の結果。ブロックした時点と、連絡先は、持たない(BLK-10)。
type ListBlockedPartnersOutput struct {
	// Partners は、BLK-10 の並びである。
	Partners []PartnerOutput
	// Next は、ListConversationsOutput と同じである。
	Next *string
}

// PartnerOutput は、相手のプロフィール。
type PartnerOutput struct {
	ID string
	// Handle は、識別名。nil は、示さないことを表す(CNV-08、BLK-10)。
	Handle      *string
	DisplayName string
}

// ReadHistoryInput は、ReadHistory の入力。
type ReadHistoryInput struct {
	Caller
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
type SubscribeInput struct{ Caller }

// SubscribeOutput は、Subscribe の結果。
type SubscribeOutput struct {
	// ExpiresAt は、ログイン状態の有効期限。この時点から、口には、何も届かない(AUTH-24、AUTH-26)。
	ExpiresAt time.Time
}

// DeliveryOutput は、配信で、端末へ届ける内容。Message と Presence の、どちらか1つだけが、入る。
type DeliveryOutput struct {
	// Message は、メッセージ(MSG-13)。
	Message *MessageDeliveryOutput
	// Presence は、プレゼンスの変化(PRES-04)。
	Presence *PresenceDeliveryOutput
}

// PresenceDeliveryOutput は、端末へ届ける、プレゼンスの変化。
type PresenceDeliveryOutput struct {
	// UserID は、プレゼンスが変わった利用者の、利用者を識別する値。
	UserID string
	// PresenceOutput は、変わった後のプレゼンス。
	PresenceOutput
}

// MessageDeliveryOutput は、端末へ届けるメッセージと、その会話の参加者。
type MessageDeliveryOutput struct {
	// Participants は、会話の参加者の、利用者を識別する値。
	Participants [2]string
	Message      MessageOutput
}

// MessageOutput は、端末へ渡すメッセージ。送信の完了、履歴、配信で使う(MSG-07、MSG-13、MSG-15)。
type MessageOutput struct {
	ConversationID string
	Position       int64
	// Sender は、送信者の、利用者を識別する値。
	Sender string
	SentAt time.Time
	Body   string
}

// Reason は、拒否の理由。
type Reason int

// 拒否の理由。同じ応答にすると、仕様が定めた拒否(AUTH-03、AUTH-15、AUTH-22、AUTH-34、AUTH-57、CNV-06、CNV-14、MSG-12、MSG-16、BLK-05、BLK-07。MSG-17 の2つの場合)は、理由を、1つにする。
const (
	// ReasonCrossOrigin は、別の出所からの要求である(CMN-03)。ハンドラーが作る。
	ReasonCrossOrigin Reason = iota + 1
	// ReasonUnreadable は、内容を読み取れない要求である(CMN-10)。ハンドラーが作る。
	ReasonUnreadable
	// ReasonLoginRequired は、ログインが要る。有効なログイン状態を伴わない(AUTH-03)。
	ReasonLoginRequired
	// ReasonBodyInvalidChar は、本文に、使えない文字がある(MSG-09。MSG-01、MSG-03)。MSG-01 は、ハンドラーも作る。
	ReasonBodyInvalidChar
	// ReasonBodyTooLong は、本文が、長すぎる(MSG-09。MSG-02)。
	ReasonBodyTooLong
	// ReasonBodyEmpty は、本文が、空である(MSG-09。MSG-04)。
	ReasonBodyEmpty
	// ReasonInvalidInput は、入力が正しくない(AUTH-12、AUTH-20、AUTH-31、AUTH-37、AUTH-46、AUTH-52、CNV-11、MSG-10、MSG-17、BLK-03、BLK-11)。
	ReasonInvalidInput
	// ReasonPartnerIsSelf は、相手が、自分自身である(CNV-03、MSG-11、BLK-04)。
	ReasonPartnerIsSelf
	// ReasonNotFound は、見つからない(CNV-04、CNV-06、CNV-14、MSG-12、MSG-16、BLK-05、BLK-07)。
	ReasonNotFound
	// ReasonRateLimited は、頻度の上限を超えた(CMN-11。AUTH-13、AUTH-14、AUTH-32、AUTH-33、AUTH-45、AUTH-55、AUTH-56、CNV-07、MSG-20、MSG-21、BLK-02)。
	ReasonRateLimited
	// ReasonConfirmationInvalid は、確認のための資格が、無効である(AUTH-15)。
	ReasonConfirmationInvalid
	// ReasonProfileInvalid は、識別名、表示名、認証に用いる秘密のいずれかが、正しくない(AUTH-16、AUTH-47)。Rejection.Profile を伴う。
	ReasonProfileInvalid
	// ReasonHandleTaken は、識別名が、利用者に使われている(AUTH-17、AUTH-48)。
	ReasonHandleTaken
	// ReasonLoginBlocked は、連続した失敗によって、ログインが制限されている(AUTH-21)。
	ReasonLoginBlocked
	// ReasonLoginFailed は、連絡先か、秘密が、正しくない(AUTH-22)。
	ReasonLoginFailed
	// ReasonResetInvalid は、再設定のための資格が、無効である(AUTH-34)。
	ReasonResetInvalid
	// ReasonSecretTooShort は、新しい秘密が、短すぎる(AUTH-35、AUTH-37)。
	ReasonSecretTooShort
	// ReasonSecretTooLong は、新しい秘密が、長すぎる(AUTH-35、AUTH-37)。
	ReasonSecretTooLong
	// ReasonSecretUnchanged は、新しい秘密が、現在の秘密と、同じ値である(AUTH-41、AUTH-42)。
	ReasonSecretUnchanged
	// ReasonChangeBlocked は、連続した失敗によって、現在の秘密の照合が制限されている(AUTH-38、AUTH-53)。
	ReasonChangeBlocked
	// ReasonCurrentSecretWrong は、現在の秘密が、正しくない(AUTH-39、AUTH-54)。
	ReasonCurrentSecretWrong
	// ReasonContactInvalid は、新しい連絡先が、ないか、正しくない(AUTH-52)。
	ReasonContactInvalid
	// ReasonContactChangeInvalid は、変更のための資格が、無効である(AUTH-57)。
	ReasonContactChangeInvalid
	// ReasonBlocking は、要求を行った利用者が、相手をブロックしている(MSG-22)。
	ReasonBlocking
	// ReasonSendRefused は、送信を受け付けない(MSG-23)。相手にブロックされていることを、示さない。
	ReasonSendRefused
)

// FieldReason は、項目ごとの、正しくない理由。ゼロ値は、その項目が、正しいことを表す。
type FieldReason int

// 項目ごとの、正しくない理由(AUTH-05〜07)。
const (
	// FieldTooShort は、短すぎる。
	FieldTooShort FieldReason = iota + 1
	// FieldTooLong は、長すぎる。
	FieldTooLong
	// FieldInvalidChar は、使えない文字がある。
	FieldInvalidChar
	// FieldEmpty は、空である。
	FieldEmpty
)

// ProfileErrors は、登録の完了と、プロフィールの編集の、項目ごとの理由(AUTH-16、AUTH-47)。編集では、Secret は、入らない。
type ProfileErrors struct {
	Handle      FieldReason
	DisplayName FieldReason
	Secret      FieldReason
}

// Rejection は、拒否を表すエラー。口が返す、ほかのエラーは、すべて、処理の失敗である(CMN-07)。
type Rejection struct {
	Reason Reason
	// Profile は、ReasonProfileInvalid の場合にだけ、入る。
	Profile ProfileErrors
}

// Error は、拒否であることだけを示す。入力の値を含めない(CMN-04)。
func (r Rejection) Error() string { return "要求を、拒否した" }
