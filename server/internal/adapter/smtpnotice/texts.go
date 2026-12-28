package smtpnotice

import (
	"fmt"
	"time"
)

// 案内の文面と、日時の表記(仮実装、CMN-06)。日本語だけである。多言語対応を扱うスライスで、置き換える。

const (
	confirmationSubject = "登録の手続きのご案内"

	// 値は、行き先と、有効期限の日時である。
	confirmationBody = `チャットへの、登録の申し込みがありました。

次の行き先を開いて、登録を続けてください。
%s

有効期限: %s(協定世界時)
この案内に、心当たりがない場合は、何もしなくて構いません。
`

	alreadyRegisteredSubject = "登録の申し込みについて"

	alreadyRegisteredBody = `チャットへの、登録の申し込みがありました。

このメールアドレスは、既に登録されています。登録したときのパスワードで、ログインできます。

この案内に、心当たりがない場合は、何もしなくて構いません。
`
)

// confirmationText は、確認の案内の本文を作る。
func confirmationText(link string, expiresAt time.Time) string {
	return fmt.Sprintf(confirmationBody, link, formatMinute(expiresAt))
}

// formatMinute は、日時を、協定世界時の、分までの形で示す。分に満たない部分は、切り捨てる(AUTH-09)。
func formatMinute(t time.Time) string { return t.UTC().Format("2006-01-02 15:04") }
