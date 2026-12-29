package smtpnotice

import (
	"fmt"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 案内の文面と、日時の表記(LNG-05〜07、ADR-0013)。

// localized は、2つの言語の文の組。値は、項目の名前を付けずに、日本語、英語の順に、位置で与える。
// 一方を欠くと、コンパイルが失敗する。名前を付けて与えると、欠けても、コンパイルが通る。
type localized struct{ ja, en string }

// in は、lang の文を返す。言語から、文を選ぶ記述は、ここだけに置く。
func (l localized) in(lang domain.Language) string {
	if lang == domain.Japanese() {
		return l.ja
	}
	return l.en
}

var (
	confirmationSubject = localized{"登録の手続きのご案内", "Continue your sign-up"}

	// 値は、行き先と、有効期限の日時である。
	confirmationBody = localized{`チャットへの、登録の申し込みがありました。

次の行き先を開いて、登録を続けてください。
%s

有効期限: %s(協定世界時)
この案内に、心当たりがない場合は、何もしなくて構いません。
`, `We received a request to sign up for Chat.

Open the link below to continue signing up.
%s

This link expires at: %s (UTC)
If you did not make this request, you can ignore this email.
`}

	alreadyRegisteredSubject = localized{"登録の申し込みについて", "About your sign-up request"}

	alreadyRegisteredBody = localized{`チャットへの、登録の申し込みがありました。

このメールアドレスは、既に登録されています。登録したときのパスワードで、ログインできます。

この案内に、心当たりがない場合は、何もしなくて構いません。
`, `We received a request to sign up for Chat.

This email address is already registered. You can log in with the password you set when you signed up.

If you did not make this request, you can ignore this email.
`}

	// minuteLayout は、分までの日時の書式(LNG-06)。
	minuteLayout = localized{"2006/01/02 15:04", "Jan 2, 2006, 15:04"}
)

// confirmationText は、確認の案内の本文を作る。
func confirmationText(lang domain.Language, link string, expiresAt time.Time) string {
	return fmt.Sprintf(confirmationBody.in(lang), link, formatMinute(lang, expiresAt))
}

// formatMinute は、日時を、協定世界時の、分までの形(LNG-06)で示す。分に満たない部分は、切り捨てる(AUTH-09)。
func formatMinute(lang domain.Language, t time.Time) string {
	return t.UTC().Format(minuteLayout.in(lang))
}
