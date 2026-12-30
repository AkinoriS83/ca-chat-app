// Package smtpnotice は、連絡先への案内を、SMTP で送る(出力側のアダプター。AUTH-09、ADR-0013)。
// import してよいのは、出力ポートと、ドメインである。net/smtp を使えるのは、このパッケージだけである。
//
// 宛先と本文を、記録に書かず、エラーの文面に含めない(CMN-04)。受け口が返した応答の文面も、宛先を含みうるため、
// エラーに含めない。エラーは、ここで定めた文面だけを持ち、元のエラーを、包まない。
//
// 認証と、暗号化は、使わない。送り先は、ローカルの開発環境の、同じ Compose の中の受け口に限る(ADR-0013)。
package smtpnotice

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// sendTimeout は、接続から、送り終えるまでの期限。端末が応答を待つ時間(CMN-08)より、短くする。
const sendTimeout = 5 * time.Second

// 送れなかった理由。
var (
	errTimeout  = errors.New("smtpnotice: 案内を、期限のうちに、送り終えられなかった")
	errConnect  = errors.New("smtpnotice: 案内の送り先に、接続できなかった")
	errGreeting = errors.New("smtpnotice: 案内の送り先が、接続を受け付けなかった")
	errSender   = errors.New("smtpnotice: 案内の送り先が、差出人を受け付けなかった")
	errRcpt     = errors.New("smtpnotice: 案内の送り先が、宛先を受け付けなかった")
	errContent  = errors.New("smtpnotice: 案内の送り先が、内容を受け付けなかった")
)

// Notifier は、outport.Notifier を実装する。
type Notifier struct {
	addr    string
	from    string
	timeout time.Duration
}

var _ outport.Notifier = (*Notifier)(nil)

// New は、addr(名前とポート)へ、from を差出人として送る Notifier を作る。
func New(addr, from string) *Notifier {
	return &Notifier{addr: addr, from: from, timeout: sendTimeout}
}

// SendConfirmation は、確認の案内を、lang の言語で送る。
func (n *Notifier) SendConfirmation(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return n.send(ctx, sentAt, to, confirmationSubject.in(lang), confirmationText(lang, link, expiresAt))
}

// SendAlreadyRegistered は、登録済みの案内を、lang の言語で送る。
func (n *Notifier) SendAlreadyRegistered(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error {
	return n.send(ctx, sentAt, to, alreadyRegisteredSubject.in(lang), alreadyRegisteredBody.in(lang))
}

// SendReset は、再設定の案内を、lang の言語で送る。
func (n *Notifier) SendReset(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return n.send(ctx, sentAt, to, resetSubject.in(lang), resetText(lang, link, expiresAt))
}

// SendResetCompleted は、再設定の完了の案内を、lang の言語で送る。
func (n *Notifier) SendResetCompleted(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error {
	return n.send(ctx, sentAt, to, resetCompletedSubject.in(lang), resetCompletedBody.in(lang))
}

// SendContactChange は、連絡先の変更の案内を、lang の言語で送る。
func (n *Notifier) SendContactChange(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return n.send(ctx, sentAt, to, contactChangeSubject.in(lang), contactChangeText(lang, link, expiresAt))
}

// send は、1通を送り、受け口が受け付けてから、戻る。
func (n *Notifier) send(ctx context.Context, sentAt time.Time, to domain.Contact, subject, body string) error {
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	if err := n.deliver(ctx, to.String(), message(n.from, to.String(), sentAt, subject, body)); err != nil {
		if ctx.Err() != nil {
			return errTimeout
		}
		return err
	}
	return nil
}

// deliver は、接続して、1通を渡す。ctx が終われば、接続の読み書きを、その時点で失敗させる。
func (n *Notifier) deliver(ctx context.Context, to string, msg []byte) error {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", n.addr)
	if err != nil {
		return errConnect
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	client, err := smtp.NewClient(conn, "")
	if err != nil {
		return errGreeting
	}
	if err := client.Hello("localhost"); err != nil {
		return errGreeting
	}
	if err := client.Mail(n.from); err != nil {
		return errSender
	}
	if err := client.Rcpt(to); err != nil {
		return errRcpt
	}
	w, err := client.Data()
	if err != nil {
		return errContent
	}
	if _, err := w.Write(msg); err != nil {
		return errContent
	}
	// 受け口は、内容の終わりを受けて、受け付けたかどうかを返す。
	if err := w.Close(); err != nil {
		return errContent
	}
	// 受け付けられた後である。終わりの挨拶の失敗は、送れなかったことに、ならない。
	_ = client.Quit()
	return nil
}

// message は、文字だけの本文の、メールを組み立てる。ヘッダーと、本文の表し方は、ASCII だけになる。
func message(from, to string, sentAt time.Time, subject, body string) []byte {
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", "<"+from+">")
	header("To", "<"+to+">")
	header("Subject", mime.BEncoding.Encode("utf-8", subject))
	header("Date", sentAt.UTC().Format(time.RFC1123Z))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "base64")
	b.WriteString("\r\n")

	// メールの本文の、行の終わりは、CRLF である。Base64 の1行は、76文字までとする。
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	const lineLength = 76
	for len(encoded) > lineLength {
		b.WriteString(encoded[:lineLength] + "\r\n")
		encoded = encoded[lineLength:]
	}
	b.WriteString(encoded + "\r\n")
	return b.Bytes()
}
