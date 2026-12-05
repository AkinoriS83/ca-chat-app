// Package smtpmail は、案内を、SMTP で送る adapter である。port.NoticeSender を実装する(ADR-018)。
//
// 暗号化と認証は、行わない。接続先は、設定の読み込みが、ループバックのアドレスに限る(cmd/server)。
// 案内は、書式を持たない、UTF-8 のテキストである。訪問者が入力した内容は、宛先のほかに、含めない(RL-11)。
// 件名と本文は、言語ごとの、文言の一式(catalog/)から引く。ソースコードの文字列には、書かない(ADR-023)。
// 返すエラーは、操作の名前と、SMTP の応答の番号だけを持つ形に、作り直す。相手が返した文言は、
// 宛先を含みうるためである(RL-33)。
package smtpmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"mime"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// DefaultTimeout は、接続から、引き渡しの完了までを待つ時間の上限である。
const DefaultTimeout = 10 * time.Second

// SignupFragment は、登録を続けるためのアドレスの、# より後の、資格の前に置く部分である。
// # より後は、サーバーへ送られない(RL-33)。クライアントが、同じ形で読み取る。
const SignupFragment = "#signup="

// SecretResetFragment と ContactChangeFragment は、再設定と、連絡先の変更の確認を続けるためのアドレスの、
// # より後の、資格の前に置く部分である(ADR-045)。クライアントが、同じ形で読み取り、案内の種類を見分ける。
const (
	SecretResetFragment   = "#secret-reset="
	ContactChangeFragment = "#contact-change="
)

// edition は、1つの言語の、文言の一式と、日時の書式である。
type edition struct {
	texts          catalog
	dateTimeLayout string
}

// Sender は、案内を、SMTP のサーバーに引き渡す。
type Sender struct {
	addr      string // SMTP のサーバーの接続先(ホスト:ポート)
	from      string // 送信元のアドレス
	appOrigin string // アプリのオリジン。登録を続けるためのアドレスを、組み立てる
	timeout   time.Duration
	// editions は、言語ごとの、文言の一式と、日時の書式である。作った後は、変えない。
	editions map[domain.DisplayLanguage]edition
}

// NewSender は、Sender を作る。文言の一式を読めない場合と、案内に要るキーが欠けている場合は、
// エラーを返す(ADR-023)。
func NewSender(addr, from, appOrigin string) (*Sender, error) {
	return newSender(addr, from, appOrigin, japaneseCatalog, englishCatalog)
}

// newSender は、文言の一式を、バイト列で受けて、Sender を作る。テストが、欠けた見本を渡す。
func newSender(addr, from, appOrigin string, japanese, english []byte) (*Sender, error) {
	ja, err := parseCatalog("ja", japanese)
	if err != nil {
		return nil, err
	}
	en, err := parseCatalog("en", english)
	if err != nil {
		return nil, err
	}
	return &Sender{
		addr: addr, from: from, appOrigin: appOrigin, timeout: DefaultTimeout,
		// 対応する言語は、2つを、そのまま列挙する。言語の一覧を、ファイルの有無から得る仕組みは、作らない(ADR-023)。
		editions: map[domain.DisplayLanguage]edition{
			domain.DisplayLanguageJapanese: {texts: ja, dateTimeLayout: japaneseDateTimeLayout},
			domain.DisplayLanguageEnglish:  {texts: en, dateTimeLayout: englishDateTimeLayout},
		},
	}, nil
}

var _ port.NoticeSender = (*Sender)(nil)

// SendError は、案内を、引き渡せなかったことを示す。
// 持つのは、操作の名前と、SMTP の応答の番号だけである。元のエラーは、保持しない。
type SendError struct {
	Op   string // 操作の名前
	Code int    // SMTP の応答の番号。応答によるエラーでない場合は、0
}

func (e *SendError) Error() string {
	if e.Code == 0 {
		return "smtpmail: " + e.Op + " failed"
	}
	return "smtpmail: " + e.Op + " failed (SMTP " + strconv.Itoa(e.Code) + ")"
}

func newSendError(op string, err error) error {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		return &SendError{Op: op, Code: protoErr.Code}
	}
	return &SendError{Op: op}
}

// SendSignupNotice は、登録を続けるための案内を送る。
//
// 文言の一式を持たない言語(型のゼロ値など)を受けた場合は、送らずに、エラーを返す。既定の言語としては、
// 扱わない。既定の言語は、domain の規則であり、この adapter には、置かない(ADR-024)。
func (s *Sender) SendSignupNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	e, ok := s.editions[language]
	if !ok {
		return &SendError{Op: "compose"}
	}
	// 登録を続けるためのアドレスは、文言に差し込まず、文言の次の行に置く。1行を占める値であるためである。
	body := paragraphs(
		e.texts[keySignupAccepted],
		e.texts[keySignupOpen]+"\r\n"+s.appOrigin+"/"+SignupFragment+credential,
		fill(e.texts[keySignupExpiry], map[string]string{"expiresAt": formatDateTime(e.dateTimeLayout, expiresAt)}),
		e.texts[keyNoAction],
	)
	return s.send(ctx, to, e.texts[keySignupSubject], body)
}

// SendAlreadyRegisteredNotice は、登録済みであることを伝える案内を送る。資格は、含めない(RL-03)。
func (s *Sender) SendAlreadyRegisteredNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage) error {
	e, ok := s.editions[language]
	if !ok {
		return &SendError{Op: "compose"}
	}
	body := paragraphs(
		e.texts[keyRegisteredRequested],
		e.texts[keyRegisteredDone],
		e.texts[keyNoAction],
	)
	return s.send(ctx, to, e.texts[keyRegisteredSubject], body)
}

// SendSecretResetNotice は、秘密の再設定を続けるための案内を送る。秘密、識別名、表示名、入力された内容(宛先の
// ほか)は、含めない(SC-26)。
func (s *Sender) SendSecretResetNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	e, ok := s.editions[language]
	if !ok {
		return &SendError{Op: "compose"}
	}
	body := paragraphs(
		e.texts[keySecretResetAccepted],
		e.texts[keySecretResetOpen]+"\r\n"+s.appOrigin+"/"+SecretResetFragment+credential,
		fill(e.texts[keySecretResetExpiry], map[string]string{"expiresAt": formatDateTime(e.dateTimeLayout, expiresAt)}),
		e.texts[keySecretResetNoAction],
	)
	return s.send(ctx, to, e.texts[keySecretResetSubject], body)
}

// SendContactChangeNotice は、新しい連絡先の確認を続けるための案内を送る。以前の連絡先と、利用者の情報は、
// 含めない(SC-26)。
func (s *Sender) SendContactChangeNotice(ctx context.Context, to domain.Contact, language domain.DisplayLanguage, credential string, expiresAt time.Time) error {
	e, ok := s.editions[language]
	if !ok {
		return &SendError{Op: "compose"}
	}
	body := paragraphs(
		e.texts[keyContactChangeAccepted],
		e.texts[keyContactChangeOpen]+"\r\n"+s.appOrigin+"/"+ContactChangeFragment+credential,
		fill(e.texts[keyContactChangeExpiry], map[string]string{"expiresAt": formatDateTime(e.dateTimeLayout, expiresAt)}),
		e.texts[keyNoAction],
	)
	return s.send(ctx, to, e.texts[keyContactChangeSubject], body)
}

// paragraphs は、段落を、空行でつなぎ、末尾に、改行を置いて、本文にする。
// 段落の並びと、段落の間の空行は、コードが定める。文言は、改行を含まない。
func paragraphs(texts ...string) string {
	return strings.Join(texts, "\r\n\r\n") + "\r\n"
}

// send は、1通を、SMTP のサーバーに引き渡す。接続から、引き渡しの完了までに、時間の上限を設ける。
func (s *Sender) send(ctx context.Context, to domain.Contact, subject, body string) error {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return newSendError("connect", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(deadline); err != nil {
		return newSendError("connect", err)
	}

	host, _, err := net.SplitHostPort(s.addr)
	if err != nil {
		return newSendError("connect", err)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return newSendError("greet", err)
	}
	if err := client.Mail(s.from); err != nil {
		return newSendError("mail from", err)
	}
	if err := client.Rcpt(to.String()); err != nil {
		return newSendError("rcpt to", err)
	}
	w, err := client.Data()
	if err != nil {
		return newSendError("data", err)
	}
	if _, err := w.Write(s.compose(to, subject, body)); err != nil {
		return newSendError("data", err)
	}
	// 引き渡しは、ここで完了する。
	if err := w.Close(); err != nil {
		return newSendError("data", err)
	}
	// 引き渡した後の、終わりの挨拶の失敗は、送れなかったこととしない。
	_ = client.Quit()
	return nil
}

// compose は、ヘッダーと本文を組み立てる。件名と本文は、標準ライブラリで符号化する。
// 宛先は、入力の規則を満たした連絡先であり、ヘッダーとして解釈される文字を含まない(ADR-018)。
func (s *Sender) compose(to domain.Contact, subject, body string) []byte {
	var msg bytes.Buffer
	header := func(name, value string) {
		msg.WriteString(name + ": " + value + "\r\n")
	}
	header("From", s.from)
	header("To", to.String())
	header("Subject", mime.BEncoding.Encode("UTF-8", subject))
	// Date は、メールの形式が求める、作成の日時である。期限などの判定には、使わない。
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=UTF-8")
	header("Content-Transfer-Encoding", "base64")
	msg.WriteString("\r\n")

	// Base64 の行は、76文字で折り返す。
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	for len(encoded) > 76 {
		msg.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	msg.WriteString(encoded + "\r\n")
	return msg.Bytes()
}
