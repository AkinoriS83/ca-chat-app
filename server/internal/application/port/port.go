// Package port は、application が定義し、adapter が実装するインターフェイス(ポート)を置く。
// ポートの境界では、domain の型を、そのまま使う(ADR-005)。
package port

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// UserDirectory は、登録を完了した利用者を調べる。
type UserDirectory interface {
	// FindByHandle は、識別名が一致する利用者を探す。大文字と小文字を、区別しない。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)
	// FindByID は、識別子が一致する利用者を探す(ADR-041)。
	FindByID(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)
	// FindByContact は、連絡先が一致する利用者と、保管した秘密を探す。
	FindByContact(ctx context.Context, contact domain.Contact) (user domain.User, secret domain.SecretHash, found bool, err error)
	// FindAccount は、識別子が一致する利用者の、利用者、連絡先、保管した秘密を返す(ADR-046)。
	// 本人のユースケースだけが使う。
	FindAccount(ctx context.Context, id domain.UserID) (account domain.Account, found bool, err error)
	// ReplaceProfile は、edit が持つ項目を、1つの操作で置き換える(ADR-049)。内容が変わる場合にだけ、
	// プロフィールの番号を1増やして、changed に真を返す。返す user は、操作の後のプロフィールである。
	// 識別名が使われていれば(大文字と小文字を区別しない)、ErrHandleTaken を返す。
	ReplaceProfile(ctx context.Context, id domain.UserID, edit domain.ProfileEdit) (user domain.User, changed bool, found bool, err error)
}

// ConversationReader は、保管先の読み取りである。トランザクションの外で使う。
type ConversationReader interface {
	// FindConversation は、成立した会話を、識別子で読む(ADR-048)。成立していない会話は、見つからないものとする。
	FindConversation(ctx context.Context, id domain.ConversationID) (conv domain.Conversation, found bool, err error)
	FindDirect(ctx context.Context, pair domain.DirectPair) (conv domain.Conversation, found bool, err error)
	// ListMessages は、会話の、position より前のメッセージのうち、新しい方から、limit 件までを、連番の順に返す。
	ListMessages(ctx context.Context, id domain.ConversationID, position domain.HistoryPosition, limit int) ([]domain.Message, error)
	// ListMessagesAfter は、会話の、position より後のメッセージのうち、古い方から、limit 件までを、連番の順に返す。
	ListMessagesAfter(ctx context.Context, id domain.ConversationID, position domain.HistoryAfterPosition, limit int) ([]domain.Message, error)
	// ListDirectConversations は、user が参加する、成立した1on1会話のうち、position より後ろのものを、
	// 最後のメッセージの日時が新しい順に、limit 件まで返す。同じ日時の間は、会話の識別子の降順とする。
	// メッセージのない会話は、含めない(D-3)。
	ListDirectConversations(ctx context.Context, user domain.UserID, position domain.ConversationListPosition, limit int) ([]domain.ConversationSummary, error)
	FindMessageBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (msg domain.Message, found bool, err error)
	// ListDirectPeers は、user と、成立した1on1会話を共有する利用者の、すべてを、その会話の識別子とともに返す。
	// 分割しない。順は、定めない(ADR-041、ADR-048)。メッセージのない会話の相手は、含めない(D-3)。
	ListDirectPeers(ctx context.Context, user domain.UserID) ([]domain.DirectPeer, error)
}

// Transactor は、一体として行う操作を、1つの関数として受ける。
// fn がエラーを返すと、その中で行った操作を、すべて取り消す。返さなければ、確定する(ADR-012)。
// 確定は、ctx の取り消しに従わない。fn がエラーを返さずに戻った後は、ctx が取り消されても、確定を試みる。
type Transactor interface {
	InTransaction(ctx context.Context, fn func(ctx context.Context, w ConversationWriter) error) error
	// InSignupTransaction は、登録の完了を、一体として行う(ADR-016)。取り消しと確定は、InTransaction と同じである。
	InSignupTransaction(ctx context.Context, fn func(ctx context.Context, w SignupWriter) error) error
	// InAccountTransaction は、秘密と連絡先の置き換えを、一体として行う(ADR-044)。取り消しと確定は、
	// InTransaction と同じである。fn は、最初に、AccountWriter.SerializeReplacements を呼ぶ。
	InAccountTransaction(ctx context.Context, fn func(ctx context.Context, w AccountWriter) error) error
}

// AccountWriter は、秘密と連絡先の置き換えの、トランザクションの中でだけ行える操作である(ADR-044)。
// InAccountTransaction が、fn に渡す。
type AccountWriter interface {
	// SerializeReplacements は、その利用者についての置き換えを、直列にする。トランザクションが終わるまで、
	// その利用者の、ほかの置き換え、条件付きの、ログイン状態の作成、再設定の申し込みを置く操作を、待たせる。
	SerializeReplacements(ctx context.Context, user domain.UserID) error
	// ConfirmSession は、ログイン状態が、now の時点で、有効であるかを返す。
	ConfirmSession(ctx context.Context, session domain.SessionID, now time.Time) (valid bool, err error)
	// ConfirmSecret は、保管した秘密が、verified のままであるかを返す。
	ConfirmSecret(ctx context.Context, user domain.UserID, verified domain.SecretHash) (unchanged bool, err error)
	// ReplaceSecret は、保管した秘密を置き換える。
	ReplaceSecret(ctx context.Context, user domain.UserID, secret domain.SecretHash) error
	// RevokeSessions は、その利用者のログイン状態を、except を除いて、無効にし、無効にしたものの識別子を返す。
	// except が空であれば、すべてを無効にする。
	RevokeSessions(ctx context.Context, user domain.UserID, except domain.SessionID) (revoked []domain.SessionID, err error)
	// ConsumeSecretReset は、資格に当たる、now の時点で有効な、再設定の申し込みを、使用済みにして返す。
	ConsumeSecretReset(ctx context.Context, credential string, now time.Time) (reset domain.SecretReset, found bool, err error)
	// ConsumeContactChange は、資格と、利用者の、両方が一致する、now の時点で有効な、変更の申し込みを、
	// 使用済みにして返す。
	ConsumeContactChange(ctx context.Context, credential string, user domain.UserID, now time.Time) (change domain.ContactChange, found bool, err error)
	// ReplaceContact は、連絡先を置き換える。連絡先が登録済みであれば、ErrContactTaken を返す。
	ReplaceContact(ctx context.Context, user domain.UserID, contact domain.Contact) error
	// DiscardSecretResets は、その利用者の、再設定の申し込みを消す。
	DiscardSecretResets(ctx context.Context, user domain.UserID) error
}

// SignupWriter は、登録の完了の、トランザクションの中でだけ行える操作である。
// InSignupTransaction が、fn に渡す。
type SignupWriter interface {
	// ConsumeSignup は、資格に当たる、now の時点で有効な申し込みを、使用済みにして、返す。
	ConsumeSignup(ctx context.Context, credential string, now time.Time) (signup domain.Signup, found bool, err error)
	// CreateUser は、利用者を作る。識別名が使われていれば(大文字と小文字を区別しない)、ErrHandleTaken を返す。
	// 連絡先が登録済みであれば、ErrContactTaken を返す。
	CreateUser(ctx context.Context, contact domain.Contact, handle domain.Handle, name domain.DisplayName, secret domain.SecretHash) (domain.User, error)
}

var (
	// ErrHandleTaken は、識別名が、使われていることを示す。
	ErrHandleTaken = errors.New("port: handle taken")
	// ErrContactTaken は、連絡先が、登録済みであることを示す。
	ErrContactTaken = errors.New("port: contact taken")
)

// ConversationWriter は、トランザクションの中でだけ行える操作である。
// InTransaction が、fn に渡す。
type ConversationWriter interface {
	// EstablishDirect は、会話を成立させる。既に成立していれば、その会話を返す。
	EstablishDirect(ctx context.Context, pair domain.DirectPair) (domain.Conversation, error)
	// SerializeAppends は、その会話への追記を、直列にする。
	// トランザクションが終わるまで、他の追記を待たせる。
	SerializeAppends(ctx context.Context, id domain.ConversationID) error
	// AppendMessage は、メッセージを追記する。連番と送信の日時を付けて返す。
	// 同じ送信者の、同じ送信の識別子のメッセージが保管済みであれば、ErrDuplicateSend を返す。
	// その会話の、最後のメッセージの連番と日時を、追記したメッセージのものに改める(ADR-031)。
	AppendMessage(ctx context.Context, id domain.ConversationID, sender domain.UserID, sendID domain.SendID, body domain.Body) (domain.Message, error)
}

// ErrDuplicateSend は、同じ送信者の、同じ送信の識別子のメッセージが、保管済みであることを示す。
var ErrDuplicateSend = errors.New("port: duplicate send")

// MessageDelivery は、配信である。
// 保管が確定したメッセージを、participants がアプリを開いている端末のすべてに届ける。
// 内容は、届ける参加者ごとに作る(送信者が、その参加者自身か。その参加者から見た相手のプロフィール。ADR-048、ADR-049)。
// 送信待ちの列に加えるまでを、呼び出しの中で終える。端末への書き込みは、待たない。
// 配信が届かなくても、保管と完了の応答は取り消さないため、エラーを返さない。
// now の時点で、期限を過ぎたログイン状態による接続には、届けずに、閉じる(RL-18)。
type MessageDelivery interface {
	Deliver(ctx context.Context, now time.Time, participants []domain.User, msg domain.Message)
}

// ConnectionSink は、接続への書き込み口である。接続の受け付けの adapter が実装する。
// 接続は、書き込み口の値そのもので識別する。
type ConnectionSink interface {
	// Send は、1通を、送信待ちの列に加える。待たずに戻る。
	// 列が一杯で、加えられなかった場合は、false を返す。
	Send(data []byte) (queued bool)
	// Close は、接続を閉じる。何度呼んでもよい。
	Close()
	// CloseSessionEnded は、ログイン状態が無効になったことを伝えて、接続を閉じる。何度呼んでもよい。
	// 閉じる理由を、引数で渡す形にしないのは、受け付けの adapter が、ポートの型を import できないためである。
	CloseSessionEnded()
}

// ConnectionRegistry は、接続中の端末の登録と解除である。配信の adapter が実装する。
// 接続を、利用者に加えて、ログイン状態と対応付ける(ADR-014)。
// 登録した接続は、プレゼンスの判定に数える(ADR-039)。
type ConnectionRegistry interface {
	// Register は、接続を登録する。その利用者が、オフラインであった場合は、オンラインとし、真を返す。
	Register(ctx context.Context, session domain.Session, sink ConnectionSink) (cameOnline bool)
	// Unregister は、接続の終わりである。その接続を、now から、猶予の間にある接続とする。
	// 判定した状態は、変えない。登録されていない接続には、何もしない。
	Unregister(ctx context.Context, sink ConnectionSink, now time.Time)
	// Cancel は、登録の取り消しである。接続を、猶予に入れずに、数えなくする(ADR-039)。
	// 登録されていない接続には、何もしない。
	Cancel(ctx context.Context, sink ConnectionSink)
}

// PresenceTracker は、プレゼンスの、判定した状態を扱う。配信の adapter が実装する(ADR-039)。
type PresenceTracker interface {
	// Expire は、now の時点で、猶予が過ぎた接続と、ログイン状態の期限を過ぎた、猶予の間にある接続を、数えなくする。
	// 届け終えていない利用者(この回に変わった利用者を含む)の、すべてを返す。
	Expire(ctx context.Context, now time.Time) (undelivered []domain.UserID)
	// Lookup は、users のそれぞれの、判定した状態を、同じ順で返す。
	Lookup(ctx context.Context, users []domain.User) []domain.Presence
}

// PresenceDelivery は、プレゼンスの配信である。配信の adapter が実装する(ADR-040)。
// どちらの操作も、送信待ちの列に加える時点の、判定した状態を運ぶ。列に加えるまでを、呼び出しの中で終え、
// エラーを返さない(MessageDelivery と同じ)。now の時点で、期限を過ぎたログイン状態による接続には、
// 届けずに、閉じる。列に加えられなかった接続は、閉じる。
type PresenceDelivery interface {
	// Announce は、subject の状態を、recipients の、登録されている接続に、宛先ごとに、その宛先と subject の間の
	// 会話の識別子を添えて届け、subject を、届け終えたものとする。recipients が空でも、届け終えたものとする。
	Announce(ctx context.Context, now time.Time, subject domain.UserID, recipients []domain.DirectPeer)
	// Introduce は、会話の成立のときの配信である。a の接続に、b の状態を、b の接続に、a の状態を、どちらも、
	// 成立した会話の識別子を添えて届ける。届け終えたものとは、しない。
	Introduce(ctx context.Context, now time.Time, conversation domain.ConversationID, a, b domain.UserID)
}

// ProfileDelivery は、プロフィールの変更の配信である。配信の adapter が実装する(ADR-049)。
// 列に加えるまでを、呼び出しの中で終え、エラーを返さない(MessageDelivery と同じ)。now の時点で、
// 期限を過ぎたログイン状態による接続には、届けずに、閉じる。
type ProfileDelivery interface {
	// DeliverProfile は、subject の接続には、本人のプロフィールとして、recipients の接続には、宛先と subject の間の
	// 会話の識別子を添えて、subject のプロフィール(番号を含む)を届ける。
	DeliverProfile(ctx context.Context, now time.Time, subject domain.User, recipients []domain.DirectPeer)
}

// SessionStore は、ログイン状態を保持する(ADR-016)。
// 資格そのものは、保管しない。実装が、資格の要約で保管し、要約で引く(ADR-014)。
// 時刻を要する操作は、now を、引数で受ける。実装は、自分では、時刻を読まない。
type SessionStore interface {
	// Create は、保管した秘密が、verified のままであれば、資格に当たるログイン状態を作る。確かめることと、作ることを、
	// 1回の操作で行い、秘密の置き換えと直列にする(ADR-044)。作られなかった場合は、created に偽を返す。
	Create(ctx context.Context, credential string, user domain.UserID, verified domain.SecretHash, expiresAt time.Time) (session domain.Session, created bool, err error)
	// Find は、資格に当たる、now の時点で有効なログイン状態と、その利用者を探す。
	Find(ctx context.Context, credential string, now time.Time) (session domain.Session, user domain.User, found bool, err error)
	// Revoke は、資格に当たるログイン状態を、無効にする。
	Revoke(ctx context.Context, credential string) (id domain.SessionID, found bool, err error)
	// DeleteExpired は、now の時点で、期限を過ぎたログイン状態を消す。
	DeleteExpired(ctx context.Context, now time.Time) error
}

// SignupStore は、登録の申し込みを保持する(ADR-016)。資格の扱いは、SessionStore と同じである。
type SignupStore interface {
	// Put は、申し込みを置く。同じ連絡先の、以前の申し込みを置き換える。
	Put(ctx context.Context, contact domain.Contact, credential string, expiresAt time.Time) error
	// Find は、資格に当たる、now の時点で有効な申し込みを探す。
	Find(ctx context.Context, credential string, now time.Time) (signup domain.Signup, found bool, err error)
	// DeleteExpired は、now の時点で、期限を過ぎた申し込みを消す。
	DeleteExpired(ctx context.Context, now time.Time) error
}

// SecretResetStore は、秘密の再設定の申し込みを保持する(ADR-045)。資格の扱いは、SessionStore と同じである。
type SecretResetStore interface {
	// PlaceForContact は、連絡先が、登録されている利用者のものであれば、その利用者の申し込みを置き
	// (以前のものを、置き換える)、利用者を返す。調べることと、置くことを、1回の操作で行い、連絡先の置き換えと
	// 直列にする(ADR-044)。
	PlaceForContact(ctx context.Context, contact domain.Contact, credential string, expiresAt time.Time) (user domain.UserID, placed bool, err error)
	// Find は、資格に当たる、now の時点で有効な申し込みを探す。
	Find(ctx context.Context, credential string, now time.Time) (reset domain.SecretReset, found bool, err error)
	// DeleteExpired は、now の時点で、期限を過ぎた申し込みを消す。
	DeleteExpired(ctx context.Context, now time.Time) error
}

// ContactChangeStore は、連絡先の変更の申し込みを保持する(ADR-045)。資格の扱いは、SessionStore と同じである。
type ContactChangeStore interface {
	// Put は、申し込みを置く。同じ利用者の、以前の申し込みを置き換える。
	Put(ctx context.Context, user domain.UserID, newContact domain.Contact, credential string, expiresAt time.Time) error
	// Discard は、その利用者の申し込みを消す。なければ、何もしない。
	Discard(ctx context.Context, user domain.UserID) error
	// DeleteExpired は、now の時点で、期限を過ぎた申し込みを消す。
	DeleteExpired(ctx context.Context, now time.Time) error
}

// SessionConnections は、ログイン状態による接続を閉じる。配信の adapter が実装する(ADR-014)。
type SessionConnections interface {
	// CloseBySession は、そのログイン状態による接続を、すべて閉じる。そのログイン状態による、猶予の間にある接続も、
	// 数えなくする。オフラインになった利用者を返す(ADR-039)。
	CloseBySession(ctx context.Context, id domain.SessionID) (wentOffline []domain.UserID)
	// CloseExpired は、now の時点で、期限を過ぎたログイン状態による接続を、すべて閉じる。
	CloseExpired(ctx context.Context, now time.Time)
}

// CredentialSource は、資格(ログイン状態を示す資格、確認のための資格)を作る(ADR-019)。
type CredentialSource interface {
	NewCredential() (string, error)
}

// SecretHasher は、秘密を、保管する形に変え、照合する(ADR-015)。
type SecretHasher interface {
	Hash(ctx context.Context, secret domain.Secret) (domain.SecretHash, error)
	// Verify は、入力された秘密を、保管した秘密と照合する。入力は、規則で検証していない文字列である。
	Verify(ctx context.Context, secret string, stored domain.SecretHash) (matched bool, err error)
	// VerifyDummy は、照合する相手がないログインで、Verify と同じ重さの計算を、1回行う(RL-13)。
	VerifyDummy(ctx context.Context) error
}

// CommonSecretList は、秘密が、よく使われる秘密の一覧にあるかを確かめる(ADR-017)。
type CommonSecretList interface {
	Contains(secret domain.Secret) bool
}

// NoticeSender は、連絡先へ、案内を送る(ADR-018)。案内は、language の文言で送る(ADR-024)。
// 返すエラーは、宛先を含まない形に、作り直したものとする。
type NoticeSender interface {
	// SendSignupNotice は、登録を続けるための案内を送る。
	SendSignupNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error
	// SendAlreadyRegisteredNotice は、登録済みであることを伝える案内を送る。
	SendAlreadyRegisteredNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage) error
	// SendSecretResetNotice は、秘密の再設定を続けるための案内を送る。
	SendSecretResetNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error
	// SendContactChangeNotice は、新しい連絡先の確認を続けるための案内を送る。
	SendContactChangeNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error
}

// PendingNotices は、案内を待つ申し込みを預かる(ADR-043)。1つのサーバーの中だけで保持する状態であり、
// ポートを実装する adapter の中に置く(RL-39)。
type PendingNotices interface {
	// Hold は、案内を待つ申し込みを、預かる。預かる数が、上限に達していれば、預からずに、偽を返す。
	Hold(ctx context.Context, notice domain.PendingNotice) (held bool)
	// Take は、預かった順に、1件を取り出す。なければ、偽を返す。
	Take(ctx context.Context) (notice domain.PendingNotice, found bool)
}

// AttemptLimiter は、上限を数える(ADR-016)。
// メモリの上の実装は、ctx と error を使わない。共有の保管先を使う実装に差し替えるとき、
// 内側の層を変えないために、持つ。計数を確かめられなかった操作は、受け付けない。
type AttemptLimiter interface {
	// Admit は、limits のすべてが、上限に達していないことを確かめ、達していなければ、それぞれに、1回と数える。
	// 達しているものがあれば、どれも数えずに、最初に当たったものを返す。
	Admit(ctx context.Context, now time.Time, limits ...domain.Limit) (exceeded domain.Limit, admitted bool, err error)
	// Forgive は、Admit が数えた1回を、戻す。
	Forgive(ctx context.Context, limit domain.Limit) error
	// Reset は、計数を、0に戻す。
	Reset(ctx context.Context, limit domain.Limit) error
}

// Clock は、時刻の源である。期限と上限の判定は、ここから得た時刻に揃える。
type Clock interface {
	Now() time.Time
}

// EventRecorder は、出来事を記録する(R-6、ADR-021)。
// 記録の失敗は、操作の結果を変えないため、エラーを返さない。
type EventRecorder interface {
	Record(ctx context.Context, event domain.Event)
}
