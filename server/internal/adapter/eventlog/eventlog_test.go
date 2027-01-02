package eventlog

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

var at = time.Date(2026, 12, 28, 1, 2, 3, 456000000, time.UTC)

func record(events ...outport.Event) string {
	var out bytes.Buffer
	log := New(&out)
	for _, event := range events {
		log.Record(event)
	}
	return out.String()
}

// CMN-12: 1件を、1行で出力する。時刻は、出来事の時刻である。
func TestRecord(t *testing.T) {
	got := record(outport.Event{
		At: at, Kind: outport.EventFailure, Operation: "login", Source: "192.0.2.1",
		Actor: "actor-id", Subject: "subject-id", Err: errors.New("failed"),
	})
	want := `time=2026-12-28T01:02:03.456Z level=ERROR msg=failure operation=login source=192.0.2.1 actor=actor-id subject=subject-id error=failed` + "\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// ない項目は、出力しない。
func TestRecordOmitsAbsentItems(t *testing.T) {
	got := record(outport.Event{At: at, Kind: outport.EventLoginRequired, Operation: "logout", Source: "192.0.2.1"})
	want := `time=2026-12-28T01:02:03.456Z level=WARN msg=login_required operation=logout source=192.0.2.1` + "\n"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// 記録の重さ。成功した操作は INFO、処理の失敗は ERROR、拒否は WARN とする。
func TestRecordLevel(t *testing.T) {
	for kind, want := range map[outport.EventKind]string{
		outport.EventFailure: "ERROR", outport.EventLoginSucceeded: "INFO", outport.EventLoginFailed: "WARN", outport.EventBlockDenied: "WARN",
		outport.EventSecretReset: "INFO", outport.EventSecretChanged: "INFO",
		outport.EventSecretChangeFailed: "WARN", outport.EventSecretChangeBlocked: "WARN",
		outport.EventProfileChanged: "INFO", outport.EventContactChangeApplied: "INFO", outport.EventContactReplaced: "INFO",
		outport.EventContactChangeFailed: "WARN", outport.EventContactChangeBlocked: "WARN", outport.EventContactChangeInvalid: "WARN",
	} {
		if got := record(outport.Event{At: at, Kind: kind}); !strings.Contains(got, " level="+want+" msg="+string(kind)+"\n") {
			t.Errorf("%s の重さが違う: %q", kind, got)
		}
	}
}

// 空白、改行、引用符、「=」を含む値は、引用され、1件が、1行のままである。値から、別の項目や、別の行を、作れない。
func TestRecordKeepsOneLine(t *testing.T) {
	got := record(
		outport.Event{At: at, Kind: outport.EventFailure, Err: errors.New("1行目\n2行目\r\u2028 actor=\"偽\" level=INFO")},
		outport.Event{At: at, Kind: outport.EventLoginSucceeded, Source: "a\nb"},
	)
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 2 || strings.ContainsAny(got, "\r\u2028") {
		t.Fatalf("1件が、1行でない: %q", got)
	}
	if want := `error="1行目\n2行目\r\u2028 actor=\"偽\" level=INFO"`; !strings.HasSuffix(lines[0], want) {
		t.Errorf("引用が違う: %s", lines[0])
	}
	if want := `level=INFO msg=login_succeeded source="a\nb"`; !strings.HasSuffix(lines[1], want) {
		t.Errorf("引用が違う: %s", lines[1])
	}
}
