// Package pgstore は、会話とメッセージ、利用者と申し込み(登録、再設定、連絡先の変更)、ログイン状態、ブロックを、PostgreSQL に保管する(出力側のアダプター)。
// import してよいのは、出力ポート、ドメイン、問い合わせを発行する口(sqldb)である。
//
// SQL と、保管先に固有の記述は、このパッケージの外に、出さない(ADR-0004)。文は、定数で書き、値は、すべて、
// プレースホルダーで渡す。定数の文の中に、値を書かない。
// ドメインの型について使うのは、値の取り出しと、再現のための関数(Restore…)だけである。規則による判定は、行わない。
// エラーの文面に、入力の値を含めない(CMN-04)。重複を許さない制約に当たりうる書き込みのうち、新しい行を入れるものは、
// エラーにならない文で書く。既にある行の、制約のある項目を書き換えるものは、口の、制約に当たったことを返す読み方
// (Row.ScanUnique)で行う。制約のエラーは、キーの値(連絡先など)を持つためである。
//
// 会話とメッセージは、このファイルに、利用者と、登録の申し込みは、accounts.go に、再設定の申し込みと、秘密の置き換えは、
// secrets.go に、連絡先の変更の申し込みと、連絡先の置き換えは、contacts.go に、ログイン状態は、sessions.go に、ブロックは、blocks.go に置く。
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 表の定義。サーバーは、起動時に、表がなければ作る(ADR-0004)。
const (
	// user_low と user_high は、Pair が並べ直した順の、2人である。
	createConversations = `
CREATE TABLE IF NOT EXISTS conversations (
  id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_low  TEXT NOT NULL,
  user_high TEXT NOT NULL,
  UNIQUE (user_low, user_high)                -- 同じ2人の会話を、1つにする(CNV-05)
)`

	// 後の側の利用者から、会話を引く索引(CNV-08)。先の側からは、2人の組の制約の索引で引ける。
	createConversationsUserHighIndex = `CREATE INDEX IF NOT EXISTS conversations_user_high ON conversations (user_high)`

	createMessages = `
CREATE TABLE IF NOT EXISTS messages (
  conversation_id UUID        NOT NULL REFERENCES conversations (id),
  position        BIGINT      NOT NULL,
  sender_id       TEXT        NOT NULL,
  send_id         UUID        NOT NULL,
  body            TEXT        NOT NULL,
  sent_at         TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (conversation_id, position),    -- 順序と、履歴の取得の索引(MSG-07、MSG-15)
  UNIQUE (sender_id, send_id)                 -- 同じ送信を、1つにする(MSG-08)
)`

	// 会話の、最後の送信の日時を求める索引(CNV-08)。
	createMessagesSentAtIndex = `CREATE INDEX IF NOT EXISTS messages_conversation_id_sent_at ON messages (conversation_id, sent_at)`
)

// schemaLockKey は、表を作る間に取る、保管先の排他の番号。このアプリが、表を作るためにだけ使う。
const schemaLockKey int64 = 7203158846201

// 問い合わせの文。
const (
	// 保管先の排他を取る。同じ番号を取ったトランザクションが終わるまで、待つ。
	lockSchema = `SELECT pg_advisory_xact_lock($1)`

	selectConversationByPair = `SELECT id FROM conversations WHERE user_low = $1 AND user_high = $2`

	selectConversationByID = `SELECT user_low, user_high FROM conversations WHERE id = $1`

	// 制約に当たれば(同じ2人の会話が、既にあれば)、何もしない。
	insertConversation = `
INSERT INTO conversations (user_low, user_high) VALUES ($1, $2)
ON CONFLICT (user_low, user_high) DO NOTHING`

	// 会話の行を、ロックして引く。同じ会話への、同時の保管を、順に行わせる。
	lockConversation = `SELECT id FROM conversations WHERE user_low = $1 AND user_high = $2 FOR UPDATE`

	// 順序は、その会話の順序の最大に、1を加えて決める。会話の行を、ロックした後に、実行する。
	// 送信の制約に当たれば(同じ送信者の、同じ送信の識別子のメッセージが、既にあれば)、何もしない。
	insertMessage = `
INSERT INTO messages (conversation_id, position, sender_id, send_id, body, sent_at)
SELECT $1, COALESCE(MAX(position), 0) + 1, $2, $3, $4, $5 FROM messages WHERE conversation_id = $1
ON CONFLICT (sender_id, send_id) DO NOTHING
RETURNING position, sent_at`

	selectMessageBySend = `
SELECT conversation_id, position, sender_id, body, sent_at FROM messages
WHERE sender_id = $1 AND send_id = $2`

	selectMessageExists = `SELECT 1 FROM messages WHERE conversation_id = $1 AND position = $2`

	selectLatestMessages = `
SELECT position, sender_id, body, sent_at FROM messages
WHERE conversation_id = $1
ORDER BY position DESC LIMIT $2`

	selectMessagesBefore = `
SELECT position, sender_id, body, sent_at FROM messages
WHERE conversation_id = $1 AND position < $2
ORDER BY position DESC LIMIT $3`

	// 利用者が参加者である会話と、その最後の送信の日時。最大は、会話ごとに、副問い合わせで引く。
	// 結合して、集約する書き方では、メッセージの表の、全件を読む。
	listedConversations = `
SELECT id, user_low, user_high, last_sent_at FROM (
  SELECT c.id, c.user_low, c.user_high,
    (SELECT MAX(m.sent_at) FROM messages m WHERE m.conversation_id = c.id) AS last_sent_at
  FROM conversations c WHERE c.user_low = $1 OR c.user_high = $1
) AS listed`

	selectFirstListed = listedConversations + `
ORDER BY last_sent_at DESC, id DESC LIMIT $2`

	selectListedAfter = listedConversations + `
WHERE (last_sent_at, id) < ($2, $3)
ORDER BY last_sent_at DESC, id DESC LIMIT $4`

	selectLastSentAt = `SELECT sent_at FROM messages WHERE conversation_id = $1 ORDER BY sent_at DESC LIMIT 1`

	// 利用者が、先の側である会話の相手と、後の側である会話の相手。2人は、並べ直した順に、異なる列に入るため、
	// 同じ相手が、両方に現れることは、ない。
	selectPartners = `
SELECT user_high FROM conversations WHERE user_low = $1
UNION ALL
SELECT user_low FROM conversations WHERE user_high = $1`

	// 上の文の相手を、指定した集まりに限る。2人の順は、ドメインが決めるため、文の中で比べず、2つの側に分けて引く。
	selectEstablishedAmong = `
SELECT user_high FROM conversations WHERE user_low = $1 AND user_high = ANY($2)
UNION ALL
SELECT user_low FROM conversations WHERE user_high = $1 AND user_low = ANY($2)`
)

// errDuplicateSend は、同じ送信のメッセージを、既に保管していたことを、トランザクションの外へ伝える。
var errDuplicateSend = errors.New("pgstore: 同じ送信のメッセージを、既に保管している")

// Store は、outport.MessageStore、outport.Accounts、outport.Sessions、outport.Blocks を実装する。
type Store struct {
	db *sqldb.DB
}

var _ outport.MessageStore = (*Store)(nil)

// Open は、保管先を開き、表がなければ作る。
//
// url は、接続の指定であり、パスワードを、含めない。パスワードは、password で渡す。
func Open(ctx context.Context, url, password string) (*Store, error) {
	db, err := sqldb.Open(ctx, url, password)
	if err != nil {
		return nil, err
	}
	if err := createTables(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pgstore: 表を作れなかった: %w", err)
	}
	return &Store{db: db}, nil
}

// createTables は、表がなければ作る。
//
// 1つのトランザクションの中で、保管先の排他を取ってから作る。複数のプロセスが、同時に開いた場合に、
// CREATE TABLE IF NOT EXISTS が、失敗するためである。排他は、トランザクションの終わりに、解かれる。
//
// 索引を作る文は、索引が既にある場合も、その表への書き込みを止める排他を取る。ほかのプロセスが動いている間に開いても、
// デッドロックにならないように、複数の表に書き込む操作の順に揃える。連絡先の置き換えは、連絡先の変更の申し込み、
// 再設定の申し込みの順に、再設定の完了は、再設定の申し込み、ログイン状態の順に、メッセージの保管は、会話、メッセージの順に、
// 書き込む。ブロックの操作は、ほかの表に、書き込まない。
func createTables(ctx context.Context, db *sqldb.DB) error {
	return db.InTx(ctx, func(tx *sqldb.Tx) error {
		if _, err := tx.Exec(ctx, lockSchema, schemaLockKey); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createConversations); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createConversationsUserHighIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createMessages); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createMessagesSentAtIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createUsers); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createApplications); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createApplicationsIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createContactChanges); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createResetApplications); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createResetApplicationsIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createSessions); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createSessionsIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createSessionsUserIndex); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, createBlocks); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, createBlocksIndex)
		return err
	})
}

// Close は、保管先を閉じる。
func (s *Store) Close() error { return s.db.Close() }

// FindByPair は、2人の間に成立している会話を返す。
func (s *Store) FindByPair(ctx context.Context, pair domain.Pair) (domain.Conversation, bool, error) {
	var id string
	found, err := s.db.QueryRow(ctx, selectConversationByPair, string(pair.Low()), string(pair.High())).Scan(&id)
	if err != nil {
		return domain.Conversation{}, false, fmt.Errorf("pgstore: 会話を引けなかった: %w", err)
	}
	if !found {
		return domain.Conversation{}, false, nil
	}
	return domain.Conversation{ID: domain.RestoreConversationID(id), Pair: pair}, true, nil
}

// Find は、識別子の会話を返す。
func (s *Store) Find(ctx context.Context, id domain.ConversationID) (domain.Conversation, bool, error) {
	var low, high string
	found, err := s.db.QueryRow(ctx, selectConversationByID, id.String()).Scan(&low, &high)
	if err != nil {
		return domain.Conversation{}, false, fmt.Errorf("pgstore: 会話を引けなかった: %w", err)
	}
	if !found {
		return domain.Conversation{}, false, nil
	}
	return domain.Conversation{ID: id, Pair: domain.RestorePair(domain.UserID(low), domain.UserID(high))}, true, nil
}

// Save は、pair の2人の間の会話に、メッセージを保管する。約束は、outport.MessageStore にある。
//
// 順は、次の通りである。会話を入れる(制約に当たれば、何もしない)。会話の行を、ロックして引く。
// メッセージを入れる(送信の制約に当たれば、何もしない)。入らなかった場合は、取り消してから、最初に保管したメッセージを引いて返す。
// 取り消すのは、先に入れた会話を、残さないためである(CNV-05)。
func (s *Store) Save(ctx context.Context, pair domain.Pair, draft domain.Draft) (domain.Message, bool, error) {
	var msg domain.Message
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		low, high := string(pair.Low()), string(pair.High())
		if _, err := tx.Exec(ctx, insertConversation, low, high); err != nil {
			return fmt.Errorf("pgstore: 会話を保管できなかった: %w", err)
		}
		var convID string
		found, err := tx.QueryRow(ctx, lockConversation, low, high).Scan(&convID)
		if err != nil {
			return fmt.Errorf("pgstore: 会話を引けなかった: %w", err)
		}
		if !found {
			return errors.New("pgstore: 保管した会話が、見つからない")
		}
		var position int64
		var sentAt time.Time
		inserted, err := tx.QueryRow(ctx, insertMessage,
			convID, string(draft.Sender), draft.SendID.String(), draft.Body.String(), draft.SentAt,
		).Scan(&position, &sentAt)
		if err != nil {
			return fmt.Errorf("pgstore: メッセージを保管できなかった: %w", err)
		}
		if !inserted {
			return errDuplicateSend
		}
		msg = domain.Message{
			Conversation: domain.RestoreConversationID(convID),
			Position:     domain.Position(position),
			Sender:       draft.Sender,
			Body:         draft.Body,
			SentAt:       sentAt.UTC(),
		}
		return nil
	})
	if errors.Is(err, errDuplicateSend) {
		first, err := s.findBySend(ctx, draft.Sender, draft.SendID)
		if err != nil {
			return domain.Message{}, false, err
		}
		return first, false, nil
	}
	if err != nil {
		return domain.Message{}, false, err
	}
	return msg, true, nil
}

// findBySend は、送信者と、送信の識別子から、最初に保管したメッセージを引く。
func (s *Store) findBySend(ctx context.Context, sender domain.UserID, sendID domain.SendID) (domain.Message, error) {
	var (
		convID, senderID, body string
		position               int64
		sentAt                 time.Time
	)
	found, err := s.db.QueryRow(ctx, selectMessageBySend, string(sender), sendID.String()).
		Scan(&convID, &position, &senderID, &body, &sentAt)
	if err != nil {
		return domain.Message{}, fmt.Errorf("pgstore: 同じ送信のメッセージを、引けなかった: %w", err)
	}
	if !found {
		return domain.Message{}, errors.New("pgstore: 同じ送信のメッセージが、見つからない")
	}
	return restoreMessage(domain.RestoreConversationID(convID), position, senderID, body, sentAt), nil
}

// History は、会話の履歴を返す。約束は、outport.MessageStore にある。
func (s *Store) History(ctx context.Context, id domain.ConversationID, before *domain.Position, limit int) ([]domain.Message, bool, bool, error) {
	var msgs []domain.Message
	each := func(scan func(dest ...any) error) error {
		var (
			senderID, body string
			position       int64
			sentAt         time.Time
		)
		if err := scan(&position, &senderID, &body, &sentAt); err != nil {
			return err
		}
		msgs = append(msgs, restoreMessage(id, position, senderID, body, sentAt))
		return nil
	}

	// limit より1件多く引いて、より古いメッセージが、残っているかを決める。
	var err error
	if before == nil {
		err = s.db.Query(ctx, each, selectLatestMessages, id.String(), limit+1)
	} else {
		var one int
		anchorFound, aerr := s.db.QueryRow(ctx, selectMessageExists, id.String(), int64(*before)).Scan(&one)
		if aerr != nil {
			return nil, false, false, fmt.Errorf("pgstore: 起点のメッセージを、引けなかった: %w", aerr)
		}
		if !anchorFound {
			return nil, false, false, nil
		}
		err = s.db.Query(ctx, each, selectMessagesBefore, id.String(), int64(*before), limit+1)
	}
	if err != nil {
		return nil, false, false, fmt.Errorf("pgstore: 履歴を引けなかった: %w", err)
	}

	more := len(msgs) > limit
	if more {
		msgs = msgs[:limit]
	}
	// 新しい側から引いたものを、順序の昇順に並べ直す。
	slices.Reverse(msgs)
	return msgs, more, true, nil
}

// ListByParticipant は、利用者が参加者である会話を、一覧の並びで返す。約束は、outport.MessageStore にある。
func (s *Store) ListByParticipant(ctx context.Context, user domain.UserID, after *domain.ListPosition, limit int) ([]domain.ListedConversation, bool, error) {
	var listed []domain.ListedConversation
	each := func(scan func(dest ...any) error) error {
		var (
			id, low, high string
			lastSentAt    time.Time
		)
		if err := scan(&id, &low, &high, &lastSentAt); err != nil {
			return err
		}
		listed = append(listed, domain.ListedConversation{
			Conversation: domain.Conversation{
				ID:   domain.RestoreConversationID(id),
				Pair: domain.RestorePair(domain.UserID(low), domain.UserID(high)),
			},
			LastSentAt: lastSentAt.UTC(),
		})
		return nil
	}

	// limit より1件多く引いて、より後ろの会話が、残っているかを決める。
	var err error
	if after == nil {
		err = s.db.Query(ctx, each, selectFirstListed, string(user), limit+1)
	} else {
		err = s.db.Query(ctx, each, selectListedAfter, string(user), after.LastSentAt, after.ID.String(), limit+1)
	}
	if err != nil {
		return nil, false, fmt.Errorf("pgstore: 会話の一覧を、引けなかった: %w", err)
	}

	more := len(listed) > limit
	if more {
		listed = listed[:limit]
	}
	return listed, more, nil
}

// LastSentAt は、会話の、最後の送信の日時を返す。約束は、outport.MessageStore にある。
func (s *Store) LastSentAt(ctx context.Context, id domain.ConversationID) (time.Time, bool, error) {
	var at time.Time
	found, err := s.db.QueryRow(ctx, selectLastSentAt, id.String()).Scan(&at)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("pgstore: 最後の送信の日時を、引けなかった: %w", err)
	}
	if !found {
		return time.Time{}, false, nil
	}
	return at.UTC(), true, nil
}

// PartnersOf は、利用者と、成立している会話を共有する利用者を、すべて返す。約束は、outport.MessageStore にある。
func (s *Store) PartnersOf(ctx context.Context, user domain.UserID) ([]domain.UserID, error) {
	var partners []domain.UserID
	each := func(scan func(dest ...any) error) error {
		var partner string
		if err := scan(&partner); err != nil {
			return err
		}
		partners = append(partners, domain.UserID(partner))
		return nil
	}
	if err := s.db.Query(ctx, each, selectPartners, string(user)); err != nil {
		return nil, fmt.Errorf("pgstore: 会話の相手を、引けなかった: %w", err)
	}
	return partners, nil
}

// EstablishedAmong は、others のうち、利用者と、成立している会話を共有する利用者を返す。約束は、outport.MessageStore にある。
func (s *Store) EstablishedAmong(ctx context.Context, user domain.UserID, others []domain.UserID) ([]domain.UserID, error) {
	var established []domain.UserID
	each := func(scan func(dest ...any) error) error {
		var partner string
		if err := scan(&partner); err != nil {
			return err
		}
		established = append(established, domain.UserID(partner))
		return nil
	}
	if err := s.db.Query(ctx, each, selectEstablishedAmong, string(user), rawUserIDs(others)); err != nil {
		return nil, fmt.Errorf("pgstore: 会話が成立している相手を、引けなかった: %w", err)
	}
	return established, nil
}

// rawUserIDs は、利用者の識別子の集まりを、問い合わせに渡す形で返す。
func rawUserIDs(ids []domain.UserID) []string {
	raw := make([]string, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, string(id))
	}
	return raw
}

// restoreMessage は、保管した値から、メッセージを再現する。検証を、やり直さない。
func restoreMessage(conv domain.ConversationID, position int64, sender, body string, sentAt time.Time) domain.Message {
	return domain.Message{
		Conversation: conv,
		Position:     domain.Position(position),
		Sender:       domain.UserID(sender),
		Body:         domain.RestoreBody(body),
		SentAt:       sentAt.UTC(),
	}
}
