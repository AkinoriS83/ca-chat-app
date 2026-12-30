package smtpnotice

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const (
	testFrom = "no-reply@localhost"
	testTo   = "himitsu.contact+tag@example.test"
	testLink = "http://localhost:8080/#confirm=0123456789abcdef"
)

var (
	sentAt    = time.Date(2026, 12, 28, 19, 30, 45, 0, time.FixedZone("JST", 9*60*60))
	expiresAt = time.Date(2026, 12, 29, 19, 30, 59, 999999999, time.FixedZone("JST", 9*60*60))
)

// received は、受け口が受け取ったもの。
type received struct {
	from, to string
	data     string
}

// behavior は、受け口の振る舞い。命令の名前(接続の直後は CONNECT、内容の終わりは END)で指す。
type behavior struct {
	silentAt string // この命令に、応答しない
	rejectAt string // この命令を、宛先を含む文面で、拒否する
}

// startServer は、要る応答だけを返す、小さな受け口を動かし、その場所と、受け取ったものを返す。
func startServer(t *testing.T, b behavior) (addr string, got <-chan received) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	out := make(chan received, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		serve(conn, b, out)
	}()
	return listener.Addr().String(), out
}

func serve(conn net.Conn, b behavior, out chan<- received) {
	r := bufio.NewReader(conn)
	// reply は、応答を返し、続けてよいかを返す。応答しない場合は、相手が閉じるまで、待つ。
	reply := func(command, ok string) bool {
		switch command {
		case b.silentAt:
			_, _ = io.Copy(io.Discard, r)
			return false
		case b.rejectAt:
			ok = "550 rejected <" + testTo + "> " + testLink
		}
		_, err := io.WriteString(conn, ok+"\r\n")
		return err == nil
	}
	if !reply("CONNECT", "220 test") {
		return
	}
	var mail received
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		command, _, _ := strings.Cut(line, " ")
		answer := "250 ok"
		switch command {
		case "MAIL":
			mail.from = line
		case "RCPT":
			mail.to = line
		case "DATA":
			answer = "354 go"
		case "QUIT":
			answer = "221 bye"
		}
		if !reply(command, answer) {
			return
		}
		if command == "DATA" && b.rejectAt != "DATA" {
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				mail.data += line
			}
			if !reply("END", "250 accepted") {
				return
			}
			out <- mail
		}
	}
}

func contact(t *testing.T) domain.Contact {
	t.Helper()
	c, err := domain.NewContact(testTo)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// parse は、受け取ったメールを読み、件名と、本文を戻す。
func parse(t *testing.T, data string) (header mail.Header, subject, body string) {
	t.Helper()
	for _, line := range strings.SplitAfter(data, "\r\n") {
		if len(line) > 1000 || strings.ContainsFunc(line, func(r rune) bool { return r > 0x7e }) {
			t.Errorf("ASCII でない、または、長すぎる行がある: %q", line)
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	subject, err = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
	if err != nil {
		t.Fatal(err)
	}
	return msg.Header, subject, string(raw)
}

func wantReceived(t *testing.T, got <-chan received) received {
	t.Helper()
	select {
	case m := <-got:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("メールが、届かない")
		return received{}
	}
}

func wantHeader(t *testing.T, header mail.Header) {
	t.Helper()
	want := map[string]string{
		"From": "<" + testFrom + ">", "To": "<" + testTo + ">", "Date": "Mon, 28 Dec 2026 10:30:45 +0000",
		"Mime-Version": "1.0", "Content-Type": "text/plain; charset=utf-8", "Content-Transfer-Encoding": "base64",
	}
	for name, value := range want {
		if got := header.Get(name); got != value {
			t.Errorf("ヘッダー %s が違う: got %q, want %q", name, got, value)
		}
	}
	if len(header) != len(want)+1 { // 件名を加えた数
		t.Errorf("定めのないヘッダーがある: %v", header)
	}
}

// AUTH-09、LNG-07: 確認の案内。行き先と、有効期限の日時(協定世界時。分に満たない部分は、切り捨てる)を、渡された言語で示す。
func TestSendConfirmation(t *testing.T) {
	for name, tt := range map[string]struct {
		lang    domain.Language
		subject string
		body    []string
	}{
		"日本語": {domain.Japanese(), "登録の手続きのご案内", []string{
			"チャットへの、登録の申し込みがありました。",
			"",
			"次の行き先を開いて、登録を続けてください。",
			testLink,
			"",
			"有効期限: 2026/12/29 10:30(協定世界時)",
			"この案内に、心当たりがない場合は、何もしなくて構いません。",
			"",
		}},
		"英語": {domain.English(), "Continue your sign-up", []string{
			"We received a request to sign up for Chat.",
			"",
			"Open the link below to continue signing up.",
			testLink,
			"",
			"This link expires at: Dec 29, 2026, 10:30 (UTC)",
			"If you did not make this request, you can ignore this email.",
			"",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, got := startServer(t, behavior{})
			if err := New(addr, testFrom).SendConfirmation(context.Background(), sentAt, contact(t), tt.lang, testLink, expiresAt); err != nil {
				t.Fatal(err)
			}
			m := wantReceived(t, got)
			if m.from != "MAIL FROM:<"+testFrom+">" || m.to != "RCPT TO:<"+testTo+">" {
				t.Errorf("差出人か、宛先が違う: %q %q", m.from, m.to)
			}
			header, subject, body := parse(t, m.data)
			wantHeader(t, header)
			if subject != tt.subject {
				t.Errorf("件名が違う: %q", subject)
			}
			if want := strings.Join(tt.body, "\r\n"); body != want {
				t.Errorf("本文が違う:\ngot  %q\nwant %q", body, want)
			}
		})
	}
}

// AUTH-09、LNG-07: 登録済みの案内。
func TestSendAlreadyRegistered(t *testing.T) {
	for name, tt := range map[string]struct {
		lang    domain.Language
		subject string
		body    []string
	}{
		"日本語": {domain.Japanese(), "登録の申し込みについて", []string{
			"チャットへの、登録の申し込みがありました。",
			"",
			"このメールアドレスは、既に登録されています。登録したときのパスワードで、ログインできます。",
			"",
			"この案内に、心当たりがない場合は、何もしなくて構いません。",
			"",
		}},
		"英語": {domain.English(), "About your sign-up request", []string{
			"We received a request to sign up for Chat.",
			"",
			"This email address is already registered. You can log in with the password you set when you signed up.",
			"",
			"If you did not make this request, you can ignore this email.",
			"",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, got := startServer(t, behavior{})
			if err := New(addr, testFrom).SendAlreadyRegistered(context.Background(), sentAt, contact(t), tt.lang); err != nil {
				t.Fatal(err)
			}
			header, subject, body := parse(t, wantReceived(t, got).data)
			wantHeader(t, header)
			if subject != tt.subject {
				t.Errorf("件名が違う: %q", subject)
			}
			if want := strings.Join(tt.body, "\r\n"); body != want {
				t.Errorf("本文が違う:\ngot  %q\nwant %q", body, want)
			}
			if strings.Contains(body, testTo) {
				t.Error("本文が、宛先を含む")
			}
		})
	}
}

// AUTH-09、AUTH-29、LNG-07: 再設定の案内。行き先と、有効期限の日時(協定世界時)を、渡された言語で示す。
func TestSendReset(t *testing.T) {
	for name, tt := range map[string]struct {
		lang    domain.Language
		subject string
		body    []string
	}{
		"日本語": {domain.Japanese(), "パスワードの再設定のご案内", []string{
			"チャットの、パスワードの再設定の申し込みがありました。",
			"",
			"次の行き先を開いて、新しいパスワードを設定してください。",
			testLink,
			"",
			"有効期限: 2026/12/29 10:30(協定世界時)",
			"この案内に、心当たりがない場合は、何もしなくて構いません。パスワードは、変わりません。",
			"",
		}},
		"英語": {domain.English(), "Reset your password", []string{
			"We received a request to reset your Chat password.",
			"",
			"Open the link below to set a new password.",
			testLink,
			"",
			"This link expires at: Dec 29, 2026, 10:30 (UTC)",
			"If you did not make this request, you can ignore this email. Your password will not change.",
			"",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, got := startServer(t, behavior{})
			if err := New(addr, testFrom).SendReset(context.Background(), sentAt, contact(t), tt.lang, testLink, expiresAt); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, wantReceived(t, got), tt.subject, tt.body)
		})
	}
}

// AUTH-09、AUTH-30、LNG-07: 再設定の完了の案内。行き先を、含まない。
func TestSendResetCompleted(t *testing.T) {
	for name, tt := range map[string]struct {
		lang    domain.Language
		subject string
		body    []string
	}{
		"日本語": {domain.Japanese(), "パスワードが再設定されました", []string{
			"チャットのパスワードが、再設定されました。",
			"",
			"この再設定に、心当たりがない場合は、チャットを開いて、パスワードの再設定を、申し込み直してください。",
			"",
		}},
		"英語": {domain.English(), "Your password was reset", []string{
			"Your Chat password was reset.",
			"",
			"If you did not do this, open Chat and request a password reset again.",
			"",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, got := startServer(t, behavior{})
			if err := New(addr, testFrom).SendResetCompleted(context.Background(), sentAt, contact(t), tt.lang); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, wantReceived(t, got), tt.subject, tt.body)
		})
	}
}

// AUTH-09、AUTH-50、LNG-07: 連絡先の変更の案内。行き先と、有効期限の日時(協定世界時)を、渡された言語で示す。
func TestSendContactChange(t *testing.T) {
	for name, tt := range map[string]struct {
		lang    domain.Language
		subject string
		body    []string
	}{
		"日本語": {domain.Japanese(), "メールアドレスの変更のご案内", []string{
			"チャットで、このメールアドレスへの、メールアドレスの変更の申し込みがありました。",
			"",
			"次の行き先を開いて、変更を完了してください。",
			testLink,
			"",
			"有効期限: 2026/12/29 10:30(協定世界時)",
			"この案内に、心当たりがない場合は、何もしなくて構いません。このメールアドレスは、登録されません。",
			"",
		}},
		"英語": {domain.English(), "Confirm your new email address", []string{
			"We received a request to change a Chat account's email address to this address.",
			"",
			"Open the link below to complete the change.",
			testLink,
			"",
			"This link expires at: Dec 29, 2026, 10:30 (UTC)",
			"If you did not make this request, you can ignore this email. This email address will not be registered.",
			"",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			addr, got := startServer(t, behavior{})
			if err := New(addr, testFrom).SendContactChange(context.Background(), sentAt, contact(t), tt.lang, testLink, expiresAt); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, wantReceived(t, got), tt.subject, tt.body)
		})
	}
}

// wantNotice は、ヘッダー、件名、本文を確かめる。本文が、宛先を含まないことを、合わせて確かめる。
func wantNotice(t *testing.T, m received, subject string, lines []string) {
	t.Helper()
	header, gotSubject, body := parse(t, m.data)
	wantHeader(t, header)
	if gotSubject != subject {
		t.Errorf("件名が違う: %q", gotSubject)
	}
	if want := strings.Join(lines, "\r\n"); body != want {
		t.Errorf("本文が違う:\ngot  %q\nwant %q", body, want)
	}
	if strings.Contains(body, testTo) {
		t.Error("本文が、宛先を含む")
	}
}

// LNG-06、AUTH-09: 日時の表記。協定世界時で示し、分に満たない部分を、切り捨てる。
func TestFormatMinute(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	for _, tt := range []struct {
		at     time.Time
		ja, en string
	}{
		{time.Date(2026, 12, 29, 14, 5, 0, 0, time.UTC), "2026/12/29 14:05", "Dec 29, 2026, 14:05"},
		{time.Date(2027, 1, 5, 9, 3, 59, 999999999, time.UTC), "2027/01/05 09:03", "Jan 5, 2027, 09:03"},
		{time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), "2027/05/01 00:00", "May 1, 2027, 00:00"},
		// 協定世界時では、前の日になる。
		{time.Date(2027, 1, 1, 8, 59, 59, 0, jst), "2026/12/31 23:59", "Dec 31, 2026, 23:59"},
	} {
		if got := formatMinute(domain.Japanese(), tt.at); got != tt.ja {
			t.Errorf("日本語: got %q, want %q", got, tt.ja)
		}
		if got := formatMinute(domain.English(), tt.at); got != tt.en {
			t.Errorf("英語: got %q, want %q", got, tt.en)
		}
	}
	for i, name := range []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"} {
		at := time.Date(2026, time.Month(i+1), 2, 3, 4, 0, 0, time.UTC)
		if got, want := formatMinute(domain.English(), at), name+" 2, 2026, 03:04"; got != want {
			t.Errorf("月の名前: got %q, want %q", got, want)
		}
	}
}

// 受け口が、どの段階で応答しなくなっても、期限で、エラーになる。
func TestSendTimesOut(t *testing.T) {
	for _, stage := range []string{"CONNECT", "EHLO", "MAIL", "RCPT", "DATA", "END"} {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()
			addr, _ := startServer(t, behavior{silentAt: stage})
			n := New(addr, testFrom)
			n.timeout = 200 * time.Millisecond
			start := time.Now()
			err := n.SendConfirmation(context.Background(), sentAt, contact(t), domain.Japanese(), testLink, expiresAt)
			if !errors.Is(err, errTimeout) {
				t.Errorf("エラーが違う: %v", err)
			}
			if took := time.Since(start); took < n.timeout || took > 3*time.Second {
				t.Errorf("期限で、終わっていない: %v", took)
			}
		})
	}
}

// 要求の文脈が、先に終わった場合も、期限を待たずに、終わる。
func TestSendStopsWithContext(t *testing.T) {
	addr, _ := startServer(t, behavior{silentAt: "MAIL"})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := New(addr, testFrom).SendAlreadyRegistered(ctx, sentAt, contact(t), domain.Japanese()); err == nil {
		t.Error("失敗しなかった")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("文脈の終わりで、終わっていない: %v", took)
	}
}

// 期限は、端末が応答を待つ時間(CMN-08。10秒)より、短い。
func TestTimeoutIsShorterThanClientWait(t *testing.T) {
	if n := New("127.0.0.1:1", testFrom); n.timeout <= 0 || n.timeout >= 10*time.Second {
		t.Errorf("期限が違う: %v", n.timeout)
	}
}

// CMN-04: 受け口が、宛先と行き先を含む文面で拒否しても、エラーは、定めた文面だけを持つ。元のエラーを、包まない。
func TestSendRejected(t *testing.T) {
	for stage, want := range map[string]error{
		"CONNECT": errGreeting, "MAIL": errSender, "RCPT": errRcpt, "DATA": errContent, "END": errContent,
	} {
		t.Run(stage, func(t *testing.T) {
			addr, _ := startServer(t, behavior{rejectAt: stage})
			err := New(addr, testFrom).SendConfirmation(context.Background(), sentAt, contact(t), domain.Japanese(), testLink, expiresAt)
			if err != want {
				t.Fatalf("エラーが違う: got %v, want %v", err, want)
			}
			if errors.Unwrap(err) != nil || strings.Contains(err.Error(), testTo) || strings.Contains(err.Error(), "confirm=") {
				t.Errorf("エラーが、受け口の応答を含む: %v", err)
			}
		})
	}
}

// 受け付けられた後の、終わりの挨拶の失敗は、送れなかったことに、ならない。
func TestSendIgnoresQuitFailure(t *testing.T) {
	addr, got := startServer(t, behavior{rejectAt: "QUIT"})
	if err := New(addr, testFrom).SendAlreadyRegistered(context.Background(), sentAt, contact(t), domain.Japanese()); err != nil {
		t.Errorf("受け付けられたのに、失敗した: %v", err)
	}
	wantReceived(t, got)
}

// 送り先に、接続できない場合。
func TestSendCannotConnect(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	if err := New(addr, testFrom).SendAlreadyRegistered(context.Background(), sentAt, contact(t), domain.Japanese()); err != errConnect {
		t.Errorf("エラーが違う: %v", err)
	}
}
