// Package eventlog は、出来事を、記録に出力する(出力側のアダプター。CMN-12)。
// import してよいのは、出力ポートと、ドメインである。
//
// 出力する値は、受け取った出来事の項目だけである。どの出来事を記録するかは、ユースケースが決める。
package eventlog

import (
	"context"
	"io"
	"log/slog"

	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Log は、outport.EventLog を、標準ライブラリの log/slog で実装する。1件を、1行の、テキストの形で出力する。
type Log struct {
	handler slog.Handler
}

var _ outport.EventLog = (*Log)(nil)

// New は、w に出力する Log を作る。
func New(w io.Writer) *Log { return &Log{handler: slog.NewTextHandler(w, nil)} }

// Record は、出来事を、1行で出力する。時刻は、出来事の時刻とする。ない項目は、出力しない。
func (l *Log) Record(event outport.Event) {
	record := slog.NewRecord(event.At, level(event.Kind), string(event.Kind), 0)
	add := func(key, value string) {
		if value != "" {
			record.AddAttrs(slog.String(key, value))
		}
	}
	add("operation", event.Operation)
	add("source", event.Source)
	add("actor", string(event.Actor))
	add("subject", string(event.Subject))
	if event.Err != nil {
		add("error", event.Err.Error())
	}
	// 記録に書けないことを、伝える先はない。
	_ = l.handler.Handle(context.Background(), record)
}

// level は、出来事の種類から、記録の重さを決める。
func level(kind outport.EventKind) slog.Level {
	switch kind {
	case outport.EventFailure:
		return slog.LevelError
	case outport.EventLoginSucceeded, outport.EventSecretReset, outport.EventSecretChanged,
		outport.EventProfileChanged, outport.EventContactChangeApplied, outport.EventContactReplaced:
		return slog.LevelInfo
	default:
		return slog.LevelWarn
	}
}
