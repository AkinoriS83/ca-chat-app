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
}

// MessageSink は、出力ポートが定義する、端末へ届ける口。ユースケースが実装する。どの操作も、呼び出した側を、待たせない。
type MessageSink interface {
	// Deliver は、会話(参加者を含む)と、メッセージを、端末へ渡す(MSG-13)。
	Deliver(conv domain.Conversation, msg domain.Message)

	// Terminate は、口が結び付いたログイン状態の、終わりを伝える(AUTH-26)。1つの口に、1度だけ呼ばれる。
	Terminate()
}

// Delivery は、配信の宛先を保持し、届ける。
type Delivery interface {
	// Register は、口を、利用者と、ログイン状態に結び付ける。同じ利用者と、同じログイン状態に、複数の口を、登録できる。
	// unregister は、その口だけを除く。何度呼んでもよい。
	Register(user domain.UserID, session domain.SessionID, sink MessageSink) (unregister func())

	// Deliver は、宛先の利用者に結び付いた、すべての口へ渡す。宛先が、会話の参加者であるかを、確かめない。
	// 呼び出した側を、待たせない(口が、待たせない)。
	Deliver(recipients []domain.UserID, conv domain.Conversation, msg domain.Message)

	// Terminate は、session に結び付いた口を、すべて除き、それぞれに、終わりを伝える(AUTH-26)。
	// 以後、その口には、届けない。当たる口がない場合は、何もしない。呼び出した側を、待たせない。
	Terminate(session domain.SessionID)
}

// Accounts は、利用者と、登録の申し込みを保管する。引数の連絡先と識別名は、検証を通った値である。
type Accounts interface {
	// FindByContact は、連絡先に当たる利用者と、保管した秘密の値を返す。居なければ、found が false になる。
	FindByContact(ctx context.Context, contact domain.Contact) (user domain.User, secret domain.StoredSecret, found bool, err error)

	// FindByHandle は、識別名に当たる利用者を返す。居なければ、found が false になる。
	FindByHandle(ctx context.Context, handle domain.Handle) (user domain.User, found bool, err error)

	// FindByID は、識別子の利用者を返す。居なければ、found が false になる。
	FindByID(ctx context.Context, id domain.UserID) (user domain.User, found bool, err error)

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
}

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

	// ReplaceSession は、old があれば、除き、新しいログイン状態を作って、返す。1つのトランザクションで行う(AUTH-23)。
	// old が、既にない場合も、作る。
	ReplaceSession(ctx context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expiresAt time.Time) (domain.Session, error)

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
	// EventRateLimited は、頻度の上限の超過(CMN-11)。
	EventRateLimited EventKind = "rate_limited"
)

// Event は、記録する出来事。Actor と Subject は、ない場合に、空である。入力の値を、含めない(CMN-04)。
type Event struct {
	At        time.Time
	Kind      EventKind
	Operation string        // 操作の名前(定数)
	Source    string        // 送信元。時間で呼ばれた操作では、空である
	Actor     domain.UserID // 要求を行った利用者
	Subject   domain.UserID // ログインした利用者、または、入力された連絡先に当たる利用者
	Err       error         // 処理の失敗の場合の、エラー
}
