// Package outport は、ユースケースが、外側に求めるインターフェイスを置く(出力ポートの層)。
// import してよいのは、ドメインだけである。
//
// 操作の約束は、コメントに書く。約束は、アダプターが実現し、アダプターのテストで確かめる。
// 約束を、加える・変えるときは、アダプターのテストも、加える・変える。
package outport

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// MessageStore は、会話と、メッセージを保管する。
type MessageStore interface {
	// FindByPair は、2人の間に成立している会話を返す。成立していなければ、found が false になる。
	FindByPair(ctx context.Context, pair domain.Pair) (conv domain.Conversation, found bool, err error)

	// Find は、識別子の会話を返す。存在しなければ、found が false になる。
	Find(ctx context.Context, id domain.ConversationID) (conv domain.Conversation, found bool, err error)

	// Save は、pair の2人の間の会話に、メッセージを保管する。
	//
	//   - 1つのトランザクションで行う。失敗した場合は、会話も、メッセージも、残さない。
	//   - 2人の間に、会話がなければ、成立させて、識別子を割り当てる。同じ2人の会話は、同時の保管でも、1つである(CNV-05)。
	//   - Position は、会話ごとの、1 から始まる連番とし、保管した順に、1ずつ増える。同時の保管でも、重複しない(MSG-07)。
	//   - SentAt は、draft の値を、そのまま保管する。
	//   - 同じ送信者の、同じ送信の識別子のメッセージを、既に保管していた場合(同時の要求を含む)は、新たに保管せず、
	//     会話も成立させず、最初に保管したメッセージを返し、created を false にする(MSG-08)。
	//     この判定は、送信者と、送信の識別子だけで行う(pair と、本文が、先の保管と異なっていても、同じ送信として扱う)。
	Save(ctx context.Context, pair domain.Pair, draft domain.Draft) (msg domain.Message, created bool, err error)

	// History は、会話の履歴を返す(MSG-15)。
	//
	//   - before がない(nil)場合は、最新のメッセージから遡って、limit 件までを返す。anchorFound は、true である。
	//   - before がある場合は、その順序のメッセージが、その会話になければ、anchorFound を false にして、何も返さない。
	//     あれば、それより古いメッセージを、新しい側から、limit 件まで返す。
	//   - msgs は、順序の昇順とする。
	//   - more は、返したものより古いメッセージが、残っているかを示す。
	History(ctx context.Context, id domain.ConversationID, before *domain.Position, limit int) (msgs []domain.Message, more bool, anchorFound bool, err error)

	// ListByParticipant は、user が参加者である会話を、最後の送信の日時(その会話のメッセージの、SentAt のうち、
	// 最も新しいもの)が新しい順に返す(CNV-08)。
	//
	//   - 返すのは、user を、Pair に含む会話だけである。after が、どの値であっても、変わらない(AC-2、AC-5)。
	//   - 最後の送信の日時が同じ会話は、会話の識別子の降順に並べる。保管データが変わらない限り、並びは、呼ぶたびに、同じである。
	//   - after がない(nil)場合は、並びの先頭から、ある場合は、並びの中で、その位置(最後の送信の日時、会話の識別子)より
	//     後ろの会話を、limit 件まで返す。after に当たる会話が、あるかどうかは、問わない。
	//   - more は、返したものより後ろに、会話が残っているかを示す。
	ListByParticipant(ctx context.Context, user domain.UserID, after *domain.ListPosition, limit int) (listed []domain.ListedConversation, more bool, err error)

	// LastSentAt は、会話の、最後の送信の日時を返す。その会話のメッセージがなければ、found が false になる。
	LastSentAt(ctx context.Context, id domain.ConversationID) (at time.Time, found bool, err error)

	// PartnersOf は、user と、成立している会話(CNV-05)を共有する利用者を、すべて返す。重複は、ない。順は、定めない。
	PartnersOf(ctx context.Context, user domain.UserID) ([]domain.UserID, error)

	// EstablishedAmong は、others のうち、user と、成立している会話(CNV-05)を共有する利用者を返す。重複は、ない。順は、定めない。
	// others の数に依らず、1回の読み取りで引く。others は、重なっていてもよく、空でもよい。
	EstablishedAmong(ctx context.Context, user domain.UserID, others []domain.UserID) ([]domain.UserID, error)
}

// Blocks は、ブロックを保管する。ブロックの関係によって、結果を絞らず、項目を隠さない(ADR-0021)。
type Blocks interface {
	// Block は、blocker が、blocked をブロックしていることを、at の時点とともに保管する(BLK-01)。
	//
	//   - 既に保管していた場合(同時の保管を含む)は、何も変えず(時点を含む)、エラーにしない。保管は、組ごとに、1つである。
	//   - blocked が居ること、blocker と異なること、逆の向きのブロックは、確かめない(ユースケースが、先に判定する)。
	Block(ctx context.Context, blocker, blocked domain.UserID, at time.Time) error

	// Unblock は、その保管を消し、消した場合に、removed を true にする。同時の解除のうち、true になるのは、1つである(BLK-06)。
	Unblock(ctx context.Context, blocker, blocked domain.UserID) (removed bool, err error)

	// ListBlocked は、blocker がブロックしている相手を、ブロックした時点が新しい順に返す(BLK-10)。
	//
	//   - 返すのは、blocker のブロックだけである。after が、どの値であっても、変わらない(AC-3)。
	//   - 同じ時点の間も、並びは定まり、保管データが変わらない限り、呼ぶたびに、同じである。
	//   - after がない(nil)場合は、並びの先頭から、ある場合は、並びの中で、その位置より後ろの相手を、limit 件まで返す。
	//     after に当たる相手が、居るかどうかは、問わない。
	//   - more は、返したものより後ろに、相手が残っているかを示す。
	ListBlocked(ctx context.Context, blocker domain.UserID, after *domain.BlockListPosition, limit int) (blocked []domain.BlockedPartner, more bool, err error)

	// Directions は、viewer と、others のそれぞれとの間の、ブロックの向きを、viewer から見た値で返す。
	//
	//   - others の数に依らず、1回の読み取りで引く。others は、重なっていてもよく、空でもよい。
	//   - どちらの向きのブロックもない相手は、結果に含めない(引くと、ゼロ値になる)。
	Directions(ctx context.Context, viewer domain.UserID, others []domain.UserID) (map[domain.UserID]domain.BlockDirection, error)
}

// DeliverySink は、出力ポートが定義する、端末へ届ける口。ユースケースが実装する。どの操作も、呼び出した側を、待たせない。
type DeliverySink interface {
	// Deliver は、届けるものを、端末へ渡す。
	Deliver(item Delivered)

	// Terminate は、口が結び付いたログイン状態の、終わりを伝える(AUTH-26)。1つの口に、1度だけ呼ばれる。
	Terminate()
}

// Delivered は、届けるもの。Message と Presence の、どちらか1つだけが、入る。
type Delivered struct {
	// Message は、メッセージ(MSG-13)。
	Message *DeliveredMessage
	// Presence は、プレゼンスの変化(PRES-04)。
	Presence *DeliveredPresence
}

// DeliveredMessage は、届けるメッセージと、その会話(参加者を含む)。
type DeliveredMessage struct {
	Conversation domain.Conversation
	Message      domain.Message
}

// DeliveredPresence は、届けるプレゼンスの変化。
type DeliveredPresence struct {
	// User は、プレゼンスが変わった利用者。
	User domain.UserID
	// Presence は、変わった後のプレゼンス。
	Presence domain.Presence
	Revision Revision
}

// Revision は、順を示す値(PRES-04)。大きいほど、新しい。比べるのは、端末だけである。
type Revision uint64

// RegistrationID は、登録を識別する値。アダプターが決める。
type RegistrationID uint64

// PresenceShift は、登録を変える操作の結果。
type PresenceShift struct {
	// Before と After は、その登録の利用者の、数える登録(成り立った段階と、切れた段階)の数。操作の前と、後である。
	Before, After int
	// Revision は、操作の後の、順を示す値。
	Revision Revision
}

// Delivery は、配信の宛先を保持し、届ける。宛先の登録は、プレゼンスの状態を兼ねる(ADR-0020)。
//
// 登録は、次の段階を持つ。1つの操作は、1つの段階の移り変わりだけを行う。
//
//   - 登録した: 届ける先にするが、数えない。
//   - 成り立った: 届ける先にし、数える。
//   - 切れた: 届ける先にせず、数える。
//
// 操作に共通する約束は、次の通りである。
//
//   - 登録を変える操作は、登録の変更、前と後の数、順を示す値を進めることを、割り込まれずに行う。同時の操作の間でも、
//     ある利用者の数が、0 と、1以上の間を移ることは、ちょうど1つの操作の結果に現れる。
//   - 順を示す値は、登録を変えた操作のたびに、1つ進む。ある操作が返した値より、後に引いた CountOf の値は、小さくない。
//   - 当たる登録がない場合(その段階の登録がない場合と、Terminate が、先に除いた場合を含む)は、何も変えず、
//     順を示す値も、進めない。found がある操作は、found を false にする。
//   - 数と、順を示す値を、比べない。時刻を、持たない。どの操作も、呼び出した側を、待たせない。
type Delivery interface {
	// Register は、口を、利用者と、ログイン状態に結び付け、登録した段階で加える。
	// 同じ利用者と、同じログイン状態に、複数の口を、登録できる。
	Register(user domain.UserID, session domain.SessionID, sink DeliverySink) RegistrationID

	// Establish は、登録した段階の登録を、成り立った段階に進める。以後、数える。
	Establish(id RegistrationID) (shift PresenceShift, found bool)

	// Disconnect は、成り立った段階の登録を、切れた段階に進める。以後、その口には、届けない。数は、変わらない。
	Disconnect(id RegistrationID) (shift PresenceShift, found bool)

	// Remove は、登録を、段階に依らず、除く。口には、何も伝えない。
	Remove(id RegistrationID) (shift PresenceShift, found bool)

	// Terminate は、session の登録を、段階に依らず、すべて除き、届ける先であった口(登録した、成り立った)に、
	// 終わりを伝える(AUTH-26)。以後、その口には、届けない。当たる登録がなければ、Before と After が等しい結果を返す。
	//
	// ログイン状態は、1人の利用者に属するため、除く登録は、どれも、同じ利用者のものである。
	Terminate(session domain.SessionID) PresenceShift

	// CountOf は、user の、数える登録の数と、その時点の、順を示す値を返す。順を示す値を、進めない。
	CountOf(user domain.UserID) (counted int, revision Revision)

	// Deliver は、宛先の利用者の、届ける先である口へ、item を、中身を見ずに渡す。
	// 宛先が、届けるものを受け取ってよい利用者であるかを、確かめない。
	Deliver(recipients []domain.UserID, item Delivered)
}

// Accounts は、利用者と、登録の申し込み、再設定の申し込み、連絡先の変更の申し込みを保管する。秘密を置き換える操作は、ログイン状態も除く。
// 引数の連絡先と識別名は、検証を通った値である。
type Accounts interface {
	// FindByContact は、連絡先に当たる利用者と、保管した秘密の値を返す。居なければ、found が false になる。
	FindByContact(ctx context.Context, contact domain.Contact) (user domain.User, secret domain.StoredSecret, found bool, err error)

	// FindByHandle は、識別名に当たる利用者を返す。居なければ、found が false になる。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)

	// FindByID は、識別子の利用者を返す。居なければ、found が false になる。
	FindByID(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)

	// FindByIDs は、ids の利用者を、識別子ごとに返す。数に依らず、1回の読み取りで引く。居ない利用者は、結果に含めず、
	// エラーにしない。ids は、重なっていてもよく、空でもよい。
	FindByIDs(ctx context.Context, ids []domain.UserID) (users map[domain.UserID]domain.User, err error)

	// SaveApplication は、連絡先の申し込みを保管する。同じ連絡先の申し込みが、既にあれば、置き換える
	// (以前の資格は、使えなくなる。AUTH-08)。同時の保管でも、連絡先ごとに、1つである。
	// 連絡先が、登録済みでないことは、確かめない。
	SaveApplication(ctx context.Context, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) error

	// FindApplication は、資格の計算した値に当たる申し込みを返す。なければ、found が false になる。期限は、比べない。
	FindApplication(ctx context.Context, token domain.TokenHash) (app domain.Application, found bool, err error)

	// CompleteRegistration は、申し込みを除き、その連絡先の利用者を作る。
	//
	//   - 1つのトランザクションで行う。RegistrationCompleted のほかの結果と、失敗では、何も変えない(申し込みは、残る)。
	//   - 申し込みが、ない場合は、RegistrationApplicationGone を返す。同じ資格による、同時の要求のうち、
	//     利用者を作れるのは、1つである(AUTH-11)。
	//   - 連絡先が、利用者に使われている場合は、RegistrationContactTaken を、識別名が、使われている場合は、
	//     RegistrationHandleTaken を返す。両方に当たる場合は、RegistrationContactTaken である(AUTH-15、AUTH-17)。
	//   - 期限と、入力は、確かめない(ユースケースが、先に判定する)。
	CompleteRegistration(ctx context.Context, token domain.TokenHash, handle domain.Handle, name domain.DisplayName, secret domain.StoredSecret) (RegistrationResult, error)

	// DeleteExpiredApplications は、期限が、now 以前の申し込みを、すべて除く(AUTH-10)。
	DeleteExpiredApplications(ctx context.Context, now time.Time) error

	// FindSecretByID は、識別子の利用者の、保管した秘密の値を返す。居なければ、found が false になる。
	FindSecretByID(ctx context.Context, id domain.UserID) (secret domain.StoredSecret, found bool, err error)

	// SaveResetApplication は、利用者の連絡先が、contact と一致する場合に、再設定の申し込みを保管する。同じ利用者の申し込みが、
	// 既にあれば、置き換える(以前の資格は、使えなくなる。AUTH-28)。同時の保管でも、利用者ごとに、1つである。
	//
	//   - 一致しない場合(利用者を引いた後に、連絡先が、置き換えられた)は、何も変えずに、saved を false で返す(AUTH-51)。
	//     比べるのは、一致だけである。
	//   - 確かめてから、確定するまで、その利用者の連絡先を、ほかの操作に、置き換えさせない。
	SaveResetApplication(ctx context.Context, user domain.UserID, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) (saved bool, err error)

	// FindResetApplication は、資格の計算した値に当たる、再設定の申し込みと、その利用者の、保管した秘密の値を返す。
	// なければ、found が false になる。期限は、比べない。
	FindResetApplication(ctx context.Context, token domain.TokenHash) (reset domain.ResetApplication, secret domain.StoredSecret, found bool, err error)

	// CompleteReset は、再設定の申し込みを除き、その利用者の秘密を、replacement に置き換え、その利用者の、
	// すべてのログイン状態を除く(AUTH-30)。
	//
	//   - 1つのトランザクションで行う。SecretReplaced のほかの結果と、失敗では、何も変えない(申し込みは、残る)。
	//   - 申し込みが、ない場合は、SecretTargetGone を返す。同じ資格による、同時の要求のうち、置き換えるのは、
	//     1つである(AUTH-40)。
	//   - 保管している秘密が、expected と一致しない場合は、SecretStale を返す。比べるのは、一致だけである。
	//   - 確かめてから、確定するまで、その利用者の秘密を、ほかの操作に、置き換えさせない。確定の前に、同じ利用者について
	//     始まった ReplaceSession は、確定を待ち、ログイン状態を作らない(AUTH-40)。
	//   - Removed は、除いたログイン状態である。
	//   - 期限と、入力は、確かめない(ユースケースが、先に判定する)。
	CompleteReset(ctx context.Context, token domain.TokenHash, expected, replacement domain.StoredSecret) (SecretReplacement, error)

	// ChangeSecret は、利用者の秘密を、replacement に置き換え、keep を除く、その利用者の、すべてのログイン状態を除く(AUTH-36)。
	//
	//   - 1つのトランザクションで行う。SecretReplaced のほかの結果と、失敗では、何も変えない。
	//   - 保管している秘密が、expected と一致しない場合は、SecretStale を返す。
	//   - keep が、その利用者のログイン状態として、ない場合は、SecretTargetGone を返す。両方に当たる場合は、
	//     SecretStale である。
	//   - 排他と、Removed は、CompleteReset と同じである。keep は、Removed に含まれない。
	ChangeSecret(ctx context.Context, user domain.UserID, keep domain.SessionID, expected, replacement domain.StoredSecret) (SecretReplacement, error)

	// DeleteExpiredResetApplications は、期限が、now 以前の、再設定の申し込みを、すべて除く(AUTH-29)。
	DeleteExpiredResetApplications(ctx context.Context, now time.Time) error

	// UpdateProfile は、利用者の、識別名と表示名のうち、nil でないものを置き換え、置き換えた後の利用者を返す(AUTH-43)。
	//
	//   - 1つの文で行う。ProfileUpdated のほかの結果と、失敗では、何も変えない。以前の値は、残さない。
	//   - 識別名が、ほかの利用者に使われている場合(同時の、編集と、登録の完了を含む)は、ProfileHandleTaken を返す。
	//     重複は、保管先の制約で確かめる。その利用者の、現在の識別名と同じ値は、当たらない。
	//   - 入力は、確かめない。両方が nil の呼び出しは、しない(ユースケースが、先に判定する)。
	//   - 利用者が居ない場合は、エラーを返す。
	UpdateProfile(ctx context.Context, user domain.UserID, handle *domain.Handle, name *domain.DisplayName) (updated domain.User, result ProfileUpdateResult, err error)

	// SaveContactChange は、利用者の、連絡先の変更の申し込みを保管する。同じ利用者の申し込みが、既にあれば、置き換える
	// (以前の資格は、使えなくなる。AUTH-49)。同時の保管でも、利用者ごとに、1つである。
	// newContact が、利用者の連絡先でないことと、保管した秘密は、確かめない。
	SaveContactChange(ctx context.Context, user domain.UserID, newContact domain.Contact, token domain.TokenHash, expiresAt time.Time) error

	// DeleteContactChange は、利用者の、連絡先の変更の申し込みを除く。ない場合も、エラーにしない(AUTH-49)。
	DeleteContactChange(ctx context.Context, user domain.UserID) error

	// FindContactChange は、資格の計算した値と、利用者の、両方に当たる申し込みを返す。なければ(ほかの利用者の申し込みの
	// 資格である場合を含む)、found が false になる(AUTH-57)。期限は、比べない。
	FindContactChange(ctx context.Context, user domain.UserID, token domain.TokenHash) (change domain.ContactChange, found bool, err error)

	// ReplaceContact は、資格と利用者に当たる申し込みを除き、その利用者の連絡先を、申し込みの新しい連絡先に置き換え、
	// その利用者の、再設定の申し込みを除く(AUTH-51)。
	//
	//   - 1つのトランザクションで行う。ContactReplaced のほかの結果と、失敗では、何も変えない(申し込みは、残る)。
	//   - 申し込みが、ない場合は、ContactChangeGone を返す。同じ資格による、同時の要求のうち、置き換えるのは、1つである。
	//   - 新しい連絡先が、利用者に使われている場合(同時の、別の利用者の置き換えと、登録の完了を含む)は、ContactTaken を返す。
	//   - 確定の前に、同じ利用者について始まった SaveResetApplication は、確定を待ち、保管しない。先に確定していた、
	//     再設定の申し込みは、除く。以前の連絡先は、残さない。
	//   - 期限は、確かめない(ユースケースが、先に判定する)。
	ReplaceContact(ctx context.Context, user domain.UserID, token domain.TokenHash) (ContactReplaceResult, error)

	// DeleteExpiredContactChanges は、期限が、now 以前の、連絡先の変更の申し込みを、すべて除く(AUTH-50)。
	DeleteExpiredContactChanges(ctx context.Context, now time.Time) error
}

// ProfileUpdateResult は、Accounts.UpdateProfile の結果。ゼロ値は、どの結果でもない(エラーとともに返す)。
type ProfileUpdateResult int

const (
	// ProfileUpdated は、置き換えた。
	ProfileUpdated ProfileUpdateResult = iota + 1
	// ProfileHandleTaken は、識別名が、ほかの利用者に使われている。
	ProfileHandleTaken
)

// ContactReplaceResult は、Accounts.ReplaceContact の結果。ゼロ値は、どの結果でもない(エラーとともに返す)。
type ContactReplaceResult int

const (
	// ContactReplaced は、置き換えた。
	ContactReplaced ContactReplaceResult = iota + 1
	// ContactChangeGone は、資格と利用者に当たる申し込みが、ない。
	ContactChangeGone
	// ContactTaken は、新しい連絡先が、利用者に使われている。
	ContactTaken
)

// SecretReplacement は、秘密を置き換える操作(Accounts.CompleteReset、Accounts.ChangeSecret)の結果。
type SecretReplacement struct {
	Result SecretReplaceResult
	// Removed は、除いたログイン状態。Result が SecretReplaced の場合にだけ、入る。
	Removed []domain.SessionID
}

// SecretReplaceResult は、秘密を置き換えたかどうか。ゼロ値は、どの結果でもない(エラーとともに返す)。
type SecretReplaceResult int

const (
	// SecretReplaced は、置き換えた。
	SecretReplaced SecretReplaceResult = iota + 1
	// SecretTargetGone は、判定の前提にした対象(再設定の申し込み、操作した端末のログイン状態)が、ない。
	SecretTargetGone
	// SecretStale は、保管している秘密が、判定に使った値と、一致しない。
	SecretStale
)

// RegistrationResult は、Accounts.CompleteRegistration の結果。ゼロ値は、どの結果でもない(エラーとともに返す)。
type RegistrationResult int

const (
	// RegistrationCompleted は、利用者を作った。
	RegistrationCompleted RegistrationResult = iota + 1
	// RegistrationApplicationGone は、資格に当たる申し込みが、ない。
	RegistrationApplicationGone
	// RegistrationContactTaken は、申し込みの連絡先が、利用者に使われている。
	RegistrationContactTaken
	// RegistrationHandleTaken は、識別名が、利用者に使われている。
	RegistrationHandleTaken
)

// Sessions は、ログイン状態を保管する。保管するのは、資格の計算した値だけである。
type Sessions interface {
	// FindSession は、資格の計算した値に当たるログイン状態を返す。なければ、found が false になる。期限は、比べない。
	FindSession(ctx context.Context, token domain.TokenHash) (session domain.Session, found bool, err error)

	// ReplaceSession は、利用者の、保管している秘密が、expected と一致する場合に、old があれば、除き、新しいログイン状態を
	// 作って、返す。1つのトランザクションで行う(AUTH-23)。old が、既にない場合も、作る。
	//
	//   - 一致しない場合は、何も変えずに、created を false で返す(AUTH-40)。
	//   - 確かめてから、確定するまで、その利用者の秘密を、ほかの操作に、置き換えさせない。同じ利用者の ReplaceSession どうしは、
	//     待たない。
	ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expected domain.StoredSecret, expiresAt time.Time) (session domain.Session, created bool, err error)

	// DeleteSession は、ログイン状態を除く。既にない場合も、エラーにしない。
	DeleteSession(ctx context.Context, id domain.SessionID) error

	// DeleteExpiredSessions は、期限が、now 以前のログイン状態を、すべて除く。
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

// SecretHasher は、認証に用いる秘密を、保管する値に計算し、照合する(AUTH-18)。
//
// 同時に行う計算の数に、上限がある。超えた計算は、空くまで待ち、ctx が先に終われば、エラーを返す。
type SecretHasher interface {
	// Hash は、保管する値を計算する。同じ秘密でも、呼ぶたびに、異なる値を返す。
	Hash(ctx context.Context, secret domain.Secret) (domain.StoredSecret, error)

	// Verify は、stored が持つ条件で計算して、比べる。secret は、検証していない値である。
	// stored が、ゼロ値の場合も、Hash と同じ条件の計算を、1回行って、false を返す(応答までの時間を、揃えるため。AUTH-22)。
	Verify(ctx context.Context, stored domain.StoredSecret, secret string) (match bool, err error)
}

// Notifier は、連絡先へ、案内を送る(AUTH-09)。送り終えてから、戻る。sentAt は、その操作の時刻である。
//
// 文面と、日時の表記は、アダプターが、lang の言語で作る(LNG-06、LNG-07)。日時は、協定世界時で示す。
//
// 送れなかった場合は、エラーを返す。エラーの文面に、宛先と、行き先を含めない(CMN-04)。
type Notifier interface {
	// SendConfirmation は、確認の案内を送る。link は、登録を続ける画面を開く行き先であり、確認のための資格を含む。
	// expiresAt は、申し込みの有効期限(AUTH-10)の時点である。
	SendConfirmation(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error

	// SendAlreadyRegistered は、登録済みの案内を送る。
	SendAlreadyRegistered(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error

	// SendReset は、再設定の案内を送る。link は、再設定を続ける画面を開く行き先であり、再設定のための資格を含む。
	// expiresAt は、申し込みの有効期限(AUTH-29)の時点である。
	SendReset(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error

	// SendResetCompleted は、再設定の完了の案内を送る。
	SendResetCompleted(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error

	// SendContactChange は、連絡先の変更の案内を送る。to は、新しい連絡先である。link は、確認を完了する画面を開く行き先であり、
	// 変更のための資格を含む。expiresAt は、申し込みの有効期限(AUTH-50)の時点である。
	SendContactChange(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error
}

// Limit は、数える単位(Key)と、期間、回数。値は、ユースケースが渡す。
type Limit struct {
	Key    string
	Window time.Duration
	Max    int
}

// Limiter は、頻度の上限と、連続した失敗を数える。確かめることと、数えることを、割り込まれずに行う。時計を、持たない。
// 待たず、失敗しない。Allow と、CountAttempt が数えた数は、同じ Key でも、別のものである。
type Limiter interface {
	// Allow は、すべての単位について、直前の Window のうちに数えた数が、Max より少なければ、すべてに、1回数えて、
	// true を返す。どれかが、達していれば、どれにも数えずに、false を返す(CMN-11)。
	// 数えた時点から、Window ちょうどが過ぎたものは、数に入れない。
	Allow(now time.Time, limits ...Limit) (allowed bool)

	// CountAttempt は、数えた数が、Max より少なければ、1回数えて、true を返す。達していれば、数えずに、false を返す。
	// 数えた数は、最後に数えた時点から、Window ちょうどが過ぎると、0 に戻る(AUTH-21)。
	CountAttempt(now time.Time, limit Limit) (allowed bool)

	// Clear は、CountAttempt が数えた数を、0 に戻す。
	Clear(key string)

	// Purge は、期間を過ぎた記録を、すべての単位について、除く(PRV-1)。
	Purge(now time.Time)
}

// EventLog は、出来事を、記録に出力する(CMN-12)。待たせず、失敗を返さない。
type EventLog interface {
	Record(event Event)
}

// EventKind は、出来事の種類。
type EventKind string

const (
	// EventFailure は、処理の失敗(CMN-07)。
	EventFailure EventKind = "failure"
	// EventLoginSucceeded は、ログインの成功(AUTH-19)。
	EventLoginSucceeded EventKind = "login_succeeded"
	// EventLoginFailed は、照合の失敗による、ログインの拒否(AUTH-22)。
	EventLoginFailed EventKind = "login_failed"
	// EventLoginBlocked は、連続した失敗の制限による、ログインの拒否(AUTH-21)。
	EventLoginBlocked EventKind = "login_blocked"
	// EventLoginRequired は、ログイン状態による拒否(AUTH-03)。
	EventLoginRequired EventKind = "login_required"
	// EventConversationDenied は、参加関係による拒否(CNV-06)。
	EventConversationDenied EventKind = "conversation_denied"
	// EventBlockDenied は、ブロックの関係による拒否(CNV-04、MSG-12、MSG-22、MSG-23、BLK-05)。どちらがブロックしているかを、分けない。
	EventBlockDenied EventKind = "block_denied"
	// EventRateLimited は、頻度の上限の超過(CMN-11)。
	EventRateLimited EventKind = "rate_limited"
	// EventSecretReset は、再設定の完了(AUTH-30)。
	EventSecretReset EventKind = "secret_reset"
	// EventSecretChanged は、秘密の変更(AUTH-36)。
	EventSecretChanged EventKind = "secret_changed"
	// EventSecretChangeFailed は、照合の失敗による、秘密の変更の拒否(AUTH-39)。
	EventSecretChangeFailed EventKind = "secret_change_failed"
	// EventSecretChangeBlocked は、連続した失敗の制限による、秘密の変更の拒否(AUTH-38)。
	EventSecretChangeBlocked EventKind = "secret_change_blocked"
	// EventProfileChanged は、プロフィールの変更(AUTH-43)。
	EventProfileChanged EventKind = "profile_changed"
	// EventContactChangeApplied は、連絡先の変更の申し込みの受け付け(AUTH-49)。案内を送るかどうかを、分けない。
	EventContactChangeApplied EventKind = "contact_change_applied"
	// EventContactChangeFailed は、照合の失敗による、連絡先の変更の申し込みの拒否(AUTH-54)。
	EventContactChangeFailed EventKind = "contact_change_failed"
	// EventContactChangeBlocked は、連続した失敗の制限による、連絡先の変更の申し込みの拒否(AUTH-53)。
	EventContactChangeBlocked EventKind = "contact_change_blocked"
	// EventContactReplaced は、連絡先の置き換え(AUTH-51)。
	EventContactReplaced EventKind = "contact_replaced"
	// EventContactChangeInvalid は、無効な資格による、連絡先の確認の完了の拒否(AUTH-57)。無効の場合を、分けない。
	EventContactChangeInvalid EventKind = "contact_change_invalid"
)

// Event は、記録する出来事。Actor と Subject は、ない場合に、空である。入力の値を、含めない(CMN-04)。
type Event struct {
	At        time.Time
	Kind      EventKind
	Operation string        // 操作の名前(定数)
	Source    string        // 送信元。時間で呼ばれた操作では、空である
	Actor     domain.UserID // 要求を行った利用者
	Subject   domain.UserID // ログインした利用者、入力された連絡先に当たる利用者、または、秘密を置き換えた利用者(再設定の完了)
	Err       error         // 処理の失敗の場合の、エラー
}
