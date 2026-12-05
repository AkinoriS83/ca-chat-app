package smtpmail

import (
	_ "embed" // 文言の一式を、実行ファイルに埋め込む。
	"encoding/json"
	"errors"
	"regexp"
)

// 案内の文言の一式(ADR-023)。キーから文への、1段の対応を書いた、JSON のファイルである。
// 実行ファイルに埋め込む。実行時に、外部からも、設置先のファイルからも、読み込まない(ML-23)。
//
// 2つのファイルの、キーと、差し込みの印の一致は、make check-catalogs が確かめる(ADR-028)。
// 文言が示す値(有効期限)は、数字で、直接書いてある。domain の値との一致は、テストが確かめる。
var (
	//go:embed catalog/ja.json
	japaneseCatalog []byte
	//go:embed catalog/en.json
	englishCatalog []byte
)

// 案内に要るキー。NewSender が、2つの文言の一式に、すべてあることを確かめる。
const (
	keySignupSubject       = "signupNotice.subject"
	keySignupAccepted      = "signupNotice.accepted"
	keySignupOpen          = "signupNotice.open"
	keySignupExpiry        = "signupNotice.expiry"
	keyRegisteredSubject   = "registeredNotice.subject"
	keyRegisteredRequested = "registeredNotice.requested"
	keyRegisteredDone      = "registeredNotice.registered"
	keyNoAction            = "notice.noAction"

	keySecretResetSubject    = "secretResetNotice.subject"
	keySecretResetAccepted   = "secretResetNotice.accepted"
	keySecretResetOpen       = "secretResetNotice.open"
	keySecretResetExpiry     = "secretResetNotice.expiry"
	keySecretResetNoAction   = "secretResetNotice.noAction"
	keyContactChangeSubject  = "contactChangeNotice.subject"
	keyContactChangeAccepted = "contactChangeNotice.accepted"
	keyContactChangeOpen     = "contactChangeNotice.open"
	keyContactChangeExpiry   = "contactChangeNotice.expiry"
)

var requiredKeys = []string{
	keySignupSubject,
	keySignupAccepted,
	keySignupOpen,
	keySignupExpiry,
	keyRegisteredSubject,
	keyRegisteredRequested,
	keyRegisteredDone,
	keyNoAction,
	keySecretResetSubject,
	keySecretResetAccepted,
	keySecretResetOpen,
	keySecretResetExpiry,
	keySecretResetNoAction,
	keyContactChangeSubject,
	keyContactChangeAccepted,
	keyContactChangeOpen,
	keyContactChangeExpiry,
}

// catalog は、1つの言語の、文言の一式である。作った後は、変えない。
type catalog map[string]string

// parseCatalog は、文言の一式を読み、案内に要るキーが、すべてあることを確かめる。
// 読めない場合と、欠けている場合は、エラーを返す。name は、エラーに示す、文言の一式の名前である。
// エラーは、開発者に向けたものであり、文言の内容を含めない。
func parseCatalog(name string, data []byte) (catalog, error) {
	var texts catalog
	if err := json.Unmarshal(data, &texts); err != nil || texts == nil {
		return nil, errors.New("smtpmail: catalog " + name + " is not readable")
	}
	for _, key := range requiredKeys {
		if _, ok := texts[key]; !ok {
			return nil, errors.New("smtpmail: catalog " + name + " lacks key " + key)
		}
	}
	return texts, nil
}

// placeholder は、差し込みの印の形である。{ と } の間に、英字で始まる英数字の名前を置く。
// クライアントの関数(ui/catalog.ts)と、文言の一式の検査(scripts/check-catalogs.go)が、同じ形を持つ。
// 3箇所は、同じ見本(testdata/format-samples.json)で確かめる。
var placeholder = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// fill は、文言の中の、差し込みの印を、値に置き換える。置き換えは、文言に対して、1回だけ行う。
//
// 値の中の、印と同じ形の記述と、$1 などの記述は、解釈しない(ML-10)。置き換える文字列を渡す形
// (ReplaceAllString)は、$ を解釈するため、使わない。values に、名前がない印は、そのまま残す。
func fill(template string, values map[string]string) string {
	return placeholder.ReplaceAllStringFunc(template, func(mark string) string {
		value, ok := values[mark[1:len(mark)-1]]
		if !ok {
			return mark
		}
		return value
	})
}
