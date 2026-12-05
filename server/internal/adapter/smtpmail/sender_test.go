package smtpmail

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const (
	testFrom   = "no-reply@chat.example"
	testOrigin = "http://localhost:5173"
)

// mailpit は、ローカルの開発環境の Mailpit である(ADR-018)。make db-up が起動する。
// 接続先は、環境変数(SMTP_ADDR、MAILPIT_UI_PORT)から読む。make test-server が、.env から与える。
type mailpit struct {
	smtpAddr string
	apiBase  string
}

func requireMailpit(t *testing.T) mailpit {
	t.Helper()
	smtpAddr, uiPort := os.Getenv("SMTP_ADDR"), os.Getenv("MAILPIT_UI_PORT")
	if smtpAddr == "" || uiPort == "" {
		t.Fatal("SMTP_ADDR と MAILPIT_UI_PORT が、与えられていません。make test-server を使ってください")
	}
	return mailpit{smtpAddr: smtpAddr, apiBase: "http://127.0.0.1:" + uiPort}
}

// mustSender は、埋め込んだ文言の一式で、Sender を作る。
func mustSender(t *testing.T, addr string) *Sender {
	t.Helper()
	sender, err := NewSender(addr, testFrom, testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

// uniqueContact は、テストごとの宛先を作る。Mailpit は、テストの間で共有されるためである。
func uniqueContact(t *testing.T) domain.Contact {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return domain.RestoreContact("smtpmail-test-" + hex.EncodeToString(b) + "@example.com")
}

type receivedMail struct {
	Subject string
	Text    string
	From    struct{ Address string }
	To      []struct{ Address string }
	raw     string
}

func (m mailpit) get(t *testing.T, path string, v any) []byte {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(m.apiBase + path)
	if err != nil {
		t.Fatalf("Mailpit の API に、届きません。make db-up で起動してください: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit の API の応答が違う: %s %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if v != nil {
		if err := json.Unmarshal(body, v); err != nil {
			t.Fatal(err)
		}
	}
	return body
}

// received は、宛先を指定して、届いた案内を読む。
func (m mailpit) received(t *testing.T, to domain.Contact) []receivedMail {
	t.Helper()
	var list struct {
		Messages []struct{ ID string }
	}
	m.get(t, "/api/v1/search?query="+url.QueryEscape("to:"+to.String()), &list)

	mails := make([]receivedMail, 0, len(list.Messages))
	for _, item := range list.Messages {
		var mail receivedMail
		m.get(t, "/api/v1/message/"+item.ID, &mail)
		mail.raw = string(m.get(t, "/api/v1/message/"+item.ID+"/raw", nil))
		mails = append(mails, mail)
	}
	return mails
}

func (m mailpit) one(t *testing.T, to domain.Contact) receivedMail {
	t.Helper()
	mails := m.received(t, to)
	if len(mails) != 1 {
		t.Fatalf("届いた案内の数が違う: %d", len(mails))
	}
	mail := mails[0]
	if mail.From.Address != testFrom || len(mail.To) != 1 || mail.To[0].Address != to.String() {
		t.Fatalf("送信元か、宛先が違う: %+v", mail)
	}
	return mail
}

// RL-01、RL-11、ML-15、ML-16: 登録を続けるための案内が、渡された言語の件名と本文で、1通届く。
// 内容は、登録を続けるためのアドレス、有効期限、心当たりがない場合のことである。どちらの言語の案内も、
// 同じ段落の並びであり、アドレスと資格を、同じく含む。訪問者が入力した内容(連絡先)は、宛先のほかに、現れない。
// 有効期限は、協定世界時で、UTC と添えて示す。協定世界時での日付が、渡した時刻の基準での日付と異なる時刻で、確かめる。
func TestSendSignupNotice(t *testing.T) {
	const credential = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"
	const link = "http://localhost:5173/#signup=" + credential
	// 協定世界時では、前の日(2026-11-27)の 23:05 である。
	expiresAt := time.Date(2026, 11, 28, 8, 5, 0, 0, time.FixedZone("JST", 9*3600))
	tests := []struct {
		name     string
		language domain.DisplayLanguage
		subject  string
		body     string
	}{
		{
			"日本語", domain.DisplayLanguageJapanese, "登録の確認",
			"登録の申し込みを受け付けました。\r\n" +
				"\r\n" +
				"次のアドレスを開いて、登録を続けてください。\r\n" +
				link + "\r\n" +
				"\r\n" +
				"このアドレスは、申し込みから24時間、有効です(2026/11/27 23:05 UTC まで)。\r\n" +
				"\r\n" +
				"心当たりがない場合は、何もする必要はありません。\r\n",
		},
		{
			"英語", domain.DisplayLanguageEnglish, "Confirm your sign-up",
			"We received your sign-up request.\r\n" +
				"\r\n" +
				"Open the following link to continue signing up.\r\n" +
				link + "\r\n" +
				"\r\n" +
				"This link is valid for 24 hours from your request (until Nov 27, 2026, 11:05 PM UTC).\r\n" +
				"\r\n" +
				"If you did not make this request, you do not need to do anything.\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := requireMailpit(t)
			to := uniqueContact(t)

			if err := mustSender(t, m.smtpAddr).SendSignupNotice(context.Background(), to, tt.language, credential, expiresAt); err != nil {
				t.Fatal(err)
			}

			mail := m.one(t, to)
			if mail.Subject != tt.subject {
				t.Fatalf("件名が違う: %q", mail.Subject)
			}
			if mail.Text != tt.body {
				t.Fatalf("本文が違う:\n got %q\nwant %q", mail.Text, tt.body)
			}
			requireContactOnlyInTo(t, mail, to)
			requireSingleLanguage(t, mail, tt.language)
		})
	}

	// 2つの言語の案内は、段落の数と、アドレスの行が、同じである。
	if ja, en := strings.Split(tests[0].body, "\r\n"), strings.Split(tests[1].body, "\r\n"); len(ja) != len(en) || ja[3] != en[3] {
		t.Fatal("2つの言語の案内の、行の並びが違う")
	}
}

// SC-26: 再設定の案内と、変更の案内が、渡された言語の件名と本文で、1通届く。内容は、続けるためのアドレス
// (印と資格)、有効期限、心当たりがない場合のことである。どちらの言語の案内も、同じ段落の並びであり、宛先のほかに、
// 連絡先を含まない。
func TestSendSecretResetAndContactChangeNotices(t *testing.T) {
	const credential = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"
	expiresAt := time.Date(2026, 11, 28, 8, 5, 0, 0, time.FixedZone("JST", 9*3600))
	reset := func(s *Sender, ctx context.Context, to domain.Contact, l domain.DisplayLanguage) error {
		return s.SendSecretResetNotice(ctx, to, l, credential, expiresAt)
	}
	change := func(s *Sender, ctx context.Context, to domain.Contact, l domain.DisplayLanguage) error {
		return s.SendContactChangeNotice(ctx, to, l, credential, expiresAt)
	}
	resetLink := "http://localhost:5173/#secret-reset=" + credential
	changeLink := "http://localhost:5173/#contact-change=" + credential
	tests := []struct {
		name     string
		send     func(*Sender, context.Context, domain.Contact, domain.DisplayLanguage) error
		language domain.DisplayLanguage
		subject  string
		body     string
	}{
		{
			"再設定、日本語", reset, domain.DisplayLanguageJapanese, "秘密(パスワード)の再設定",
			"秘密(パスワード)の再設定の申し込みを受け付けました。\r\n\r\n" +
				"次のアドレスを開いて、新しい秘密を決めてください。\r\n" + resetLink + "\r\n\r\n" +
				"このアドレスは、申し込みから1時間、有効です(2026/11/27 23:05 UTC まで)。\r\n\r\n" +
				"心当たりがない場合は、何もする必要はありません。秘密は、変わりません。\r\n",
		},
		{
			"再設定、英語", reset, domain.DisplayLanguageEnglish, "Reset your password",
			"We received a request to reset your password.\r\n\r\n" +
				"Open the following link to choose a new password.\r\n" + resetLink + "\r\n\r\n" +
				"This link is valid for 1 hour from the request (until Nov 27, 2026, 11:05 PM UTC).\r\n\r\n" +
				"If you did not make this request, you do not need to do anything. Your password will not change.\r\n",
		},
		{
			"変更、日本語", change, domain.DisplayLanguageJapanese, "連絡先(メールアドレス)の変更の確認",
			"アカウントの連絡先を、この連絡先に変更する申し込みを受け付けました。\r\n\r\n" +
				"次のアドレスを開いて、変更を完了してください(ログインが必要です)。\r\n" + changeLink + "\r\n\r\n" +
				"このアドレスは、申し込みから24時間、有効です(2026/11/27 23:05 UTC まで)。\r\n\r\n" +
				"心当たりがない場合は、何もする必要はありません。\r\n",
		},
		{
			"変更、英語", change, domain.DisplayLanguageEnglish, "Confirm your new email address",
			"We received a request to change an account's email address to this one.\r\n\r\n" +
				"Open the following link to complete the change (you need to be logged in).\r\n" + changeLink + "\r\n\r\n" +
				"This link is valid for 24 hours from the request (until Nov 27, 2026, 11:05 PM UTC).\r\n\r\n" +
				"If you did not make this request, you do not need to do anything.\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := requireMailpit(t)
			to := uniqueContact(t)

			if err := tt.send(mustSender(t, m.smtpAddr), context.Background(), to, tt.language); err != nil {
				t.Fatal(err)
			}

			mail := m.one(t, to)
			if mail.Subject != tt.subject {
				t.Fatalf("件名が違う: %q", mail.Subject)
			}
			if mail.Text != tt.body {
				t.Fatalf("本文が違う:\n got %q\nwant %q", mail.Text, tt.body)
			}
			requireContactOnlyInTo(t, mail, to)
			requireSingleLanguage(t, mail, tt.language)
		})
	}
	for i := 0; i < len(tests); i += 2 {
		if ja, en := strings.Split(tests[i].body, "\r\n"), strings.Split(tests[i+1].body, "\r\n"); len(ja) != len(en) || ja[3] != en[3] {
			t.Fatalf("%s: 2つの言語の案内の、行の並びが違う", tests[i].name)
		}
	}
}

// RL-03、RL-11、ML-15: 登録済みであることを伝える案内も、渡された言語で届く。
// どちらの言語でも、資格と、登録を続けるためのアドレスを含まない。
func TestSendAlreadyRegisteredNotice(t *testing.T) {
	tests := []struct {
		name     string
		language domain.DisplayLanguage
		subject  string
		body     string
	}{
		{
			"日本語", domain.DisplayLanguageJapanese, "登録の申し込みについて",
			"この連絡先で、登録の申し込みがありました。\r\n" +
				"\r\n" +
				"この連絡先は、既に登録されています。\r\n" +
				"\r\n" +
				"心当たりがない場合は、何もする必要はありません。\r\n",
		},
		{
			"英語", domain.DisplayLanguageEnglish, "About your sign-up request",
			"A sign-up request was made with this email address.\r\n" +
				"\r\n" +
				"This email address is already registered.\r\n" +
				"\r\n" +
				"If you did not make this request, you do not need to do anything.\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := requireMailpit(t)
			to := uniqueContact(t)

			if err := mustSender(t, m.smtpAddr).SendAlreadyRegisteredNotice(context.Background(), to, tt.language); err != nil {
				t.Fatal(err)
			}

			mail := m.one(t, to)
			if mail.Subject != tt.subject {
				t.Fatalf("件名が違う: %q", mail.Subject)
			}
			if mail.Text != tt.body {
				t.Fatalf("本文が違う:\n got %q\nwant %q", mail.Text, tt.body)
			}
			if strings.Contains(mail.raw, "signup=") || strings.Contains(mail.raw, testOrigin) {
				t.Fatal("登録済みであることを伝える案内が、登録を続けるためのアドレスを含む")
			}
			requireContactOnlyInTo(t, mail, to)
			requireSingleLanguage(t, mail, tt.language)
		})
	}
}

// requireSingleLanguage は、案内の件名と本文に、別の言語の文言が、混ざっていないことを確かめる(ML-09 と同じ考え方)。
// 英語の案内は、日本語の文字を含まない。日本語の案内は、アドレス、日時に添える UTC のほかに、英字の語を含まない。
func requireSingleLanguage(t *testing.T, mail receivedMail, language domain.DisplayLanguage) {
	t.Helper()
	text := mail.Subject + "\n" + mail.Text
	switch language {
	case domain.DisplayLanguageEnglish:
		for _, r := range text {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) {
				t.Fatalf("英語の案内が、日本語の文字を含む: %q", text)
			}
		}
	case domain.DisplayLanguageJapanese:
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, testOrigin) {
				continue
			}
			line = strings.ReplaceAll(line, " UTC ", " ")
			for _, r := range line {
				if unicode.IsLetter(r) && r < unicode.MaxASCII {
					t.Fatalf("日本語の案内が、英字を含む: %q", line)
				}
			}
		}
	}
}

// ADR-024: 文言の一式を持たない言語(型のゼロ値など)を受けた場合は、送らずに、エラーを返す。
// 既定の言語としては、扱わない。
func TestSend_UnknownLanguageIsNotSent(t *testing.T) {
	m := requireMailpit(t)
	to := uniqueContact(t)
	sender := mustSender(t, m.smtpAddr)
	var zero domain.DisplayLanguage

	for _, language := range []domain.DisplayLanguage{zero, domain.DisplayLanguage(99)} {
		for _, err := range []error{
			sender.SendSignupNotice(context.Background(), to, language, "marker-credential", time.Now()),
			sender.SendAlreadyRegisteredNotice(context.Background(), to, language),
			sender.SendSecretResetNotice(context.Background(), to, language, "marker-credential", time.Now()),
			sender.SendContactChangeNotice(context.Background(), to, language, "marker-credential", time.Now()),
		} {
			var sendErr *SendError
			if !errors.As(err, &sendErr) || sendErr.Op != "compose" || sendErr.Code != 0 || strings.Contains(err.Error(), "marker") {
				t.Fatalf("エラーが違う: %#v", err)
			}
		}
	}
	if mails := m.received(t, to); len(mails) != 0 {
		t.Fatalf("案内を、送った: %d 通", len(mails))
	}
}

// requireContactOnlyInTo は、連絡先が、宛先のヘッダーのほかに、現れないことを確かめる。
func requireContactOnlyInTo(t *testing.T, mail receivedMail, to domain.Contact) {
	t.Helper()
	local, _, _ := strings.Cut(to.String(), "@")
	if strings.Contains(mail.Text, local) || strings.Contains(mail.Subject, local) {
		t.Fatal("連絡先が、本文か、件名に現れる")
	}
	headers, _, _ := strings.Cut(mail.raw, "\r\n\r\n")
	for _, line := range strings.Split(headers, "\r\n") {
		name, _, _ := strings.Cut(line, ":")
		// Received と Return-Path などは、Mailpit が付ける。サーバーが付けるヘッダーだけを確かめる。
		switch strings.ToLower(name) {
		case "from", "subject", "date", "mime-version", "content-type", "content-transfer-encoding":
			if strings.Contains(line, local) {
				t.Fatalf("連絡先が、宛先のほかのヘッダーに現れる: %s", name)
			}
		}
	}
}

// fakeSMTP は、定めた応答を返す、SMTP のサーバーである。相手が拒否する場合を作る。
// rejectAt に当たる命令に、拒否の応答を返す。
func fakeSMTP(t *testing.T, rejectAt, rejection string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				if rejectAt == "silent" {
					// 挨拶を返さない。時間の上限を、確かめる。
					_, _ = bufio.NewReader(conn).ReadString('\n')
					return
				}
				reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
				reply("220 fake ESMTP")
				reader := bufio.NewReader(conn)
				inData := false
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					command := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case inData:
						if command == "." {
							inData = false
							if rejectAt == "END" {
								reply(rejection)
							} else {
								reply("250 OK")
							}
						}
					case strings.HasPrefix(command, rejectAt):
						reply(rejection)
					case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
						reply("250 fake")
					case strings.HasPrefix(command, "DATA"):
						inData = true
						reply("354 go ahead")
					case strings.HasPrefix(command, "QUIT"):
						reply("221 bye")
						return
					default:
						reply("250 OK")
					}
				}
			}()
		}
	}()
	return listener.Addr().String()
}

// RL-10、RL-33: 引き渡せなかった場合は、エラーを返す。エラーは、操作の名前と、応答の番号だけを持ち、
// 相手が返した文言と、宛先を、含まない。
func TestSend_RejectedBySMTPServer(t *testing.T) {
	to := domain.RestoreContact("marker-recipient@example.com")
	tests := []struct {
		name      string
		rejectAt  string
		rejection string
		wantOp    string
		wantCode  int
	}{
		{"送信元を拒否", "MAIL", "550 sender no-reply@chat.example rejected", "mail from", 550},
		{"宛先を拒否", "RCPT", "550 5.1.1 <marker-recipient@example.com>: Recipient address rejected", "rcpt to", 550},
		{"本文の受け付けを拒否", "DATA", "451 try again later, marker-recipient@example.com", "data", 451},
		{"引き渡しの完了を拒否", "END", "552 message for marker-recipient@example.com too large", "data", 552},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender := mustSender(t, fakeSMTP(t, tt.rejectAt, tt.rejection))

			for _, err := range []error{
				sender.SendSignupNotice(context.Background(), to, domain.DisplayLanguageJapanese, "marker-credential", time.Now()),
				sender.SendAlreadyRegisteredNotice(context.Background(), to, domain.DisplayLanguageEnglish),
			} {
				var sendErr *SendError
				if !errors.As(err, &sendErr) || sendErr.Op != tt.wantOp || sendErr.Code != tt.wantCode {
					t.Fatalf("エラーが違う: %#v", err)
				}
				if strings.Contains(err.Error(), "marker") || strings.Contains(err.Error(), "rejected") {
					t.Fatalf("エラーが、宛先か、相手の文言を含む: %v", err)
				}
			}
		})
	}
}

// 引き渡しが完了した後の、終わりの挨拶の失敗は、送れなかったこととしない。
func TestSend_QuitFailureIsNotFailure(t *testing.T) {
	sender := mustSender(t, fakeSMTP(t, "QUIT", "421 closing"))

	if err := sender.SendAlreadyRegisteredNotice(context.Background(), domain.RestoreContact("a@example.com"), domain.DisplayLanguageEnglish); err != nil {
		t.Fatal(err)
	}
}

// RL-10: 接続できない場合と、相手が応答しない場合も、エラーを返す。待つ時間には、上限がある。
func TestSend_ConnectionFailureAndTimeout(t *testing.T) {
	to := domain.RestoreContact("marker-recipient@example.com")

	t.Run("接続できない", func(t *testing.T) {
		// 待ち受けていないポートを得る。
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := listener.Addr().String()
		_ = listener.Close()

		err = mustSender(t, addr).SendAlreadyRegisteredNotice(context.Background(), to, domain.DisplayLanguageEnglish)

		var sendErr *SendError
		if !errors.As(err, &sendErr) || sendErr.Op != "connect" || strings.Contains(err.Error(), "marker") || strings.Contains(err.Error(), addr) {
			t.Fatalf("エラーが違う: %#v (%v)", err, err)
		}
	})

	t.Run("相手が応答しない", func(t *testing.T) {
		sender := mustSender(t, fakeSMTP(t, "silent", ""))
		sender.timeout = 200 * time.Millisecond

		start := time.Now()
		err := sender.SendAlreadyRegisteredNotice(context.Background(), to, domain.DisplayLanguageEnglish)

		var sendErr *SendError
		if !errors.As(err, &sendErr) || sendErr.Op != "greet" {
			t.Fatalf("エラーが違う: %#v", err)
		}
		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Fatalf("時間の上限が、働いていない: %v", elapsed)
		}
	})

	t.Run("要求が取り消された", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := mustSender(t, fakeSMTP(t, "silent", "")).SendAlreadyRegisteredNotice(ctx, to, domain.DisplayLanguageEnglish)

		var sendErr *SendError
		if !errors.As(err, &sendErr) {
			t.Fatalf("エラーが違う: %#v", err)
		}
	})
}

func TestDefaultTimeout(t *testing.T) {
	if got := mustSender(t, "127.0.0.1:1025").timeout; got != 10*time.Second {
		t.Fatalf("待つ時間の上限が違う: %v", got)
	}
}
