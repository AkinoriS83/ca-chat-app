package smtpmail

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// readSamples は、見本のファイルを読む。見本は、クライアント(client/src/ui/testdata/)と、同じ内容である。
// 一致は、make check-catalogs-selftest が確かめる。
func readSamples(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// ML-10: 差し込みは、文言に対して、1回だけ行う。値の中の、印と同じ形の記述、$1 などの記述、
// 逆斜線、要素の形の記述は、入力された通りに現れる。印の形でない記述と、値にない名前は、そのまま残る。
func TestFill_Samples(t *testing.T) {
	var samples []struct {
		Template string            `json:"template"`
		Values   map[string]string `json:"values"`
		Expected string            `json:"expected"`
	}
	readSamples(t, "format-samples.json", &samples)
	if len(samples) == 0 {
		t.Fatal("見本が、ない")
	}
	for _, sample := range samples {
		if got := fill(sample.Template, sample.Values); got != sample.Expected {
			t.Errorf("差し込みの結果が違う: template %q\n got %q\nwant %q", sample.Template, got, sample.Expected)
		}
	}
}

// 値を渡さない場合も、印は、そのまま残る。
func TestFill_NilValues(t *testing.T) {
	if got := fill("until {expiresAt}", nil); got != "until {expiresAt}" {
		t.Fatalf("差し込みの結果が違う: %q", got)
	}
}

// ML-14、ML-16: 日時の表記は、仕様「日時の表記」の表の形であり、協定世界時で、UTC と添える。
// 見本の年、月、日、時、分を、協定世界時の時刻として与える。
func TestFormatDateTime_Samples(t *testing.T) {
	var samples []struct {
		Local struct {
			Year, Month, Day, Hour, Minute int
		} `json:"local"`
		Japanese string `json:"ja"`
		English  string `json:"en"`
	}
	readSamples(t, "date-time-samples.json", &samples)
	if len(samples) == 0 {
		t.Fatal("見本が、ない")
	}
	for _, sample := range samples {
		l := sample.Local
		at := time.Date(l.Year, time.Month(l.Month), l.Day, l.Hour, l.Minute, 0, 0, time.UTC)
		if got, want := formatDateTime(japaneseDateTimeLayout, at), sample.Japanese+" UTC"; got != want {
			t.Errorf("日本語の表記が違う: got %q, want %q", got, want)
		}
		if got, want := formatDateTime(englishDateTimeLayout, at), sample.English+" UTC"; got != want {
			t.Errorf("英語の表記が違う: got %q, want %q", got, want)
		}
	}
}

// ML-16: 時刻は、渡された時刻の基準に依らず、協定世界時で示す。秒は、示さない。
// 協定世界時での日付が、渡した時刻の基準での日付と異なる時刻で、確かめる。
func TestFormatDateTime_ConvertsToUTC(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	at := time.Date(2026, 1, 5, 8, 5, 59, 999, jst) // 協定世界時では、前の日の 23:05 である。

	if got := formatDateTime(japaneseDateTimeLayout, at); got != "2026/01/04 23:05 UTC" {
		t.Errorf("日本語の表記が違う: %q", got)
	}
	if got := formatDateTime(englishDateTimeLayout, at); got != "Jan 4, 2026, 11:05 PM UTC" {
		t.Errorf("英語の表記が違う: %q", got)
	}
}

// 埋め込んだ文言の一式は、2つの言語とも、案内に要るキーを、すべて持つ。
func TestEmbeddedCatalogs_HaveRequiredKeys(t *testing.T) {
	for name, data := range map[string][]byte{"ja": japaneseCatalog, "en": englishCatalog} {
		texts, err := parseCatalog(name, data)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range requiredKeys {
			if texts[key] == "" {
				t.Errorf("%s の文言が、空である: %s", name, key)
			}
		}
	}
}

// ADR-023: 文言の一式を読めない場合と、案内に要るキーが欠けている場合は、Sender を作れない。
// エラーは、文言の内容を含まない。
func TestNewSender_RejectsBrokenCatalogs(t *testing.T) {
	without := func(data []byte, key string) []byte {
		var texts map[string]string
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatal(err)
		}
		delete(texts, key)
		out, err := json.Marshal(texts)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	tests := []struct {
		name              string
		japanese, english []byte
		wantInError       string
	}{
		{"日本語に、キーが欠けている", without(japaneseCatalog, keySignupExpiry), englishCatalog, "catalog ja lacks key " + keySignupExpiry},
		{"英語に、キーが欠けている", japaneseCatalog, without(englishCatalog, keyNoAction), "catalog en lacks key " + keyNoAction},
		{"JSON として壊れている", []byte(`{"signupNotice.subject": "marker-text"`), englishCatalog, "catalog ja is not readable"},
		{"空である", japaneseCatalog, nil, "catalog en is not readable"},
		{"null である", []byte("null"), englishCatalog, "catalog ja is not readable"},
		{"1段の対応でない", japaneseCatalog, []byte(`{"signupNotice": {"subject": "marker-text"}}`), "catalog en is not readable"},
		{"文が、文字列でない", []byte(`{"signupNotice.subject": 1}`), englishCatalog, "catalog ja is not readable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender, err := newSender("127.0.0.1:1025", testFrom, testOrigin, tt.japanese, tt.english)
			if err == nil || sender != nil {
				t.Fatal("Sender を、作れた")
			}
			if !strings.Contains(err.Error(), tt.wantInError) || strings.Contains(err.Error(), "marker-text") {
				t.Fatalf("エラーが違う: %v", err)
			}
		})
	}

	// 欠けていなければ、作れる。使わないキーは、あってもよい。
	if _, err := newSender("127.0.0.1:1025", testFrom, testOrigin, japaneseCatalog, englishCatalog); err != nil {
		t.Fatal(err)
	}
}

// ML-11: 文言が示す、案内の有効期限は、2つの言語とも、domain の値を、数字として含む。
// 文言は、値を、数字で直接書いている。有効期限を変えるときは、2つの文言を、併せて直す。
func TestCatalogs_ShowSignupLifetime(t *testing.T) {
	hours := domain.SignupLifetime / time.Hour
	if domain.SignupLifetime != hours*time.Hour {
		t.Fatalf("有効期限が、時間の単位でない: %v", domain.SignupLifetime)
	}
	number := regexp.MustCompile(`(^|[^0-9])` + strconv.Itoa(int(hours)) + `([^0-9]|$)`)
	for name, data := range map[string][]byte{"ja": japaneseCatalog, "en": englishCatalog} {
		texts, err := parseCatalog(name, data)
		if err != nil {
			t.Fatal(err)
		}
		if !number.MatchString(texts[keySignupExpiry]) {
			t.Errorf("%s の文言が、有効期限(%d 時間)を示していない: %q", name, hours, texts[keySignupExpiry])
		}
	}
}

// SC-26: 再設定の案内と、変更の案内の文言が示す有効期限は、2つの言語とも、domain の値を、数字として含む。
func TestCatalogs_ShowSecretResetAndContactChangeLifetimes(t *testing.T) {
	for key, lifetime := range map[string]time.Duration{keySecretResetExpiry: domain.SecretResetLifetime, keyContactChangeExpiry: domain.ContactChangeLifetime} {
		hours := lifetime / time.Hour
		if lifetime != hours*time.Hour {
			t.Fatalf("有効期限が、時間の単位でない: %v", lifetime)
		}
		number := regexp.MustCompile(`(^|[^0-9])` + strconv.Itoa(int(hours)) + `([^0-9]|$)`)
		for name, data := range map[string][]byte{"ja": japaneseCatalog, "en": englishCatalog} {
			texts, err := parseCatalog(name, data)
			if err != nil {
				t.Fatal(err)
			}
			if !number.MatchString(texts[key]) {
				t.Errorf("%s の %s が、有効期限(%d 時間)を示していない: %q", name, key, hours, texts[key])
			}
		}
	}
}
