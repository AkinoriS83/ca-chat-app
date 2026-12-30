package usecase

import (
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// operation は、1回の操作について、出来事を記録する(CMN-12)。どのユースケースも、手順の最初に、1つ作る。
//
// 記録する値は、操作の名前、時刻、送信元、利用者の識別子と、エラーの文面だけである。入力の値を、記録しない(CMN-04)。
type operation struct {
	log    outport.EventLog
	name   string
	at     time.Time
	source string
	// actor は、要求を行った利用者。確かめられるまで、空である。
	actor domain.UserID
	// subject は、ログインで、入力された連絡先に当たる利用者と、再設定の完了で、秘密を置き換えた利用者。
	// 居ない場合と、ほかの操作では、空である。
	subject domain.UserID
}

// event は、操作に共通する値を入れた、出来事を作る。
func (o *operation) event(kind outport.EventKind) outport.Event {
	return outport.Event{At: o.at, Kind: kind, Operation: o.name, Source: o.source, Actor: o.actor, Subject: o.subject}
}

// record は、出来事を記録する。
func (o *operation) record(kind outport.EventKind) { o.log.Record(o.event(kind)) }

// fail は、処理の失敗を記録して、そのエラーを返す(CMN-07)。文面に、入力の値を含めない(CMN-04)。
func (o *operation) fail(what string, err error) error {
	failed := fmt.Errorf("usecase: %s: %w", what, err)
	event := o.event(outport.EventFailure)
	event.Err = failed
	o.log.Record(event)
	return failed
}
