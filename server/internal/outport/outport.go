// Package outport は、ユースケースが、外側に求めるインターフェイスを置く(出力ポートの層)。
// import してよいのは、ドメインだけである。
//
// 操作の約束は、コメントに書く。約束は、アダプターが実現し、アダプターのテストで確かめる。
// 約束を、加える・変えるときは、アダプターのテストも、加える・変える。
package outport

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// Users は、利用者が居るかを返す。背後に、固定ユーザーがある(仮実装、AUTH-01)。
type Users interface {
	// Exists は、id の利用者が居るかを返す。空の識別子は、居ない。待たず、失敗しない。
	Exists(id domain.UserID) bool
}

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

// MessageSink は、出力ポートが定義する、端末へ届ける口。ユースケースが実装する。
type MessageSink interface {
	// Deliver は、メッセージを、端末へ渡す。呼び出した側を、待たせない。
	Deliver(msg domain.Message)
}

// Delivery は、配信の宛先を保持し、届ける。
type Delivery interface {
	// Register は、口を、利用者に結び付ける。同じ利用者に、複数の口を、登録できる。
	// unregister は、その口だけを除く。何度呼んでもよい。
	Register(user domain.UserID, sink MessageSink) (unregister func())

	// Deliver は、宛先の利用者に結び付いた、すべての口へ渡す。会話と、参加関係を、知らない。
	// 呼び出した側を、待たせない(口が、待たせない)。
	Deliver(recipients []domain.UserID, msg domain.Message)
}
