package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 端末の表示言語の指定(要求の本文の displayLanguage)に関する、サーバーの振る舞いのテスト。
// 案内の文面は、smtpmail のテストが確かめる。ここでは、案内を送るポートに渡った言語を確かめる。

// ML-15: 指定を添えた申し込みでは、案内を送るポートに、その言語が渡る。
// 連絡先が登録されていない場合も、登録済みである場合も、同じである。
func TestSignupLanguage_NoticeIsSentInDesignatedLanguage(t *testing.T) {
	tests := []struct {
		designation string
		want        domain.DisplayLanguage
	}{
		{`"ja"`, domain.DisplayLanguageJapanese},
		{`"en"`, domain.DisplayLanguageEnglish},
	}
	for _, tt := range tests {
		t.Run(tt.designation, func(t *testing.T) {
			s := startServer(t)
			registered := presetAccounts["alice"].Contact

			requireNoContent(t, s.requestSignupIn(dave.Contact, tt.designation))
			requireNoContent(t, s.requestSignupIn(registered, tt.designation))

			toDave, toAlice := s.notices.to(dave.Contact), s.notices.to(registered)
			if len(toDave) != 1 || toDave[0].Registered || toDave[0].Credential == "" || toDave[0].Language != tt.want {
				t.Fatalf("登録を続けるための案内が違う: %+v", toDave)
			}
			if len(toAlice) != 1 || !toAlice[0].Registered || toAlice[0].Credential != "" || toAlice[0].Language != tt.want {
				t.Fatalf("登録済みであることを伝える案内が違う: %+v", toAlice)
			}

			// ML-19: 案内の言語に依らず、その案内の資格で、登録を完了できる。完了の要求は、指定を持たない。
			requireNoContent(t, s.completeSignup(toDave[0].Credential, dave.Handle, dave.DisplayName, dave.Secret))
		})
	}
}

// ML-17: 申し込みの応答は、どちらの言語を添えた場合も、連絡先が登録済みかどうかによって、変わらない。
// 指定を添えない場合の応答とも、同じである。
func TestSignupLanguage_ResponseDoesNotDependOnLanguageOrRegistration(t *testing.T) {
	s := startServer(t)
	registered := presetAccounts["alice"].Contact

	base := s.requestSignup("nobody@example.com")
	requireNoContent(t, base)
	for _, designation := range []string{`"ja"`, `"en"`} {
		unregistered := s.requestSignupIn("nobody-"+strings.Trim(designation, `"`)+"@example.com", designation)
		toRegistered := s.requestSignupIn(registered, designation)

		requireNoContent(t, unregistered)
		requireSameResponse(t, unregistered, toRegistered)
		requireSameResponse(t, base, unregistered)
	}
}

// ML-17: 異なる言語を添えた申し込みは、同じ上限に数えられる(宛先の連絡先ごと、送信元ごと)。
func TestSignupLanguage_DifferentLanguagesCountTowardSameLimit(t *testing.T) {
	t.Run("宛先の連絡先ごと", func(t *testing.T) {
		s := startServer(t, withLimits(func(r *domain.LimitRules) {
			r.SignupRequestPerContact = domain.LimitRule{Count: 2, Window: time.Hour}
		}))
		for _, contact := range []string{dave.Contact, presetAccounts["alice"].Contact} {
			requireNoContent(t, s.requestSignupIn(contact, `"ja"`))
			requireNoContent(t, s.requestSignupIn(contact, `"en"`))
			limitedJa := s.requestSignupIn(contact, `"ja"`)
			limitedEn := s.requestSignupIn(contact, `"en"`)
			requireRateLimited(t, limitedJa)
			requireSameResponse(t, limitedJa, limitedEn)
			requireSameResponse(t, limitedJa, s.requestSignup(contact))
		}
		if got := len(s.notices.all()); got != 4 {
			t.Fatalf("送った案内の数が違う: %d", got)
		}
	})

	t.Run("送信元ごと", func(t *testing.T) {
		s := startServer(t, withLimits(func(r *domain.LimitRules) {
			r.SignupRequestPerSource = domain.LimitRule{Count: 3, Window: time.Hour}
		}))
		requireNoContent(t, s.requestSignupIn("a@example.com", `"ja"`))
		requireNoContent(t, s.requestSignupIn("b@example.com", `"en"`))
		requireNoContent(t, s.requestSignupIn("c@example.com", `"fr"`))
		requireRateLimited(t, s.requestSignupIn("d@example.com", `"ja"`))
		requireRateLimited(t, s.requestSignupIn("e@example.com", `"en"`))

		events := s.eventsOf("limit_exceeded")
		if len(events) != 2 || events[0]["limit"] != "signup_request_per_source" || canonicalJSON(withoutTime(events[0])) != canonicalJSON(withoutTime(events[1])) {
			t.Fatalf("上限の超過の記録が違う: %v", events)
		}
	})
}

// ML-18: サーバーへ直接送った、対応する言語でない指定を添えた申し込みと、指定のない申し込みは、
// 拒否されず、案内を送るポートに、既定の言語(英語)が渡る。指定した値は、応答、ログの出力、
// ポートに渡った値に、現れない。
func TestSignupLanguage_UnsupportedDesignationFallsBackToDefault(t *testing.T) {
	const marker = "marker-designation"
	long := `"` + marker + strings.Repeat("x", 4000) + `"`
	tests := []struct {
		name string
		body string // contact の後ろに置く、要求の本文の続き
	}{
		{"指定がない", ``},
		{"空の文字列", `,"displayLanguage":""`},
		{"対応する言語でない", `,"displayLanguage":"fr"`},
		{"地域を伴う", `,"displayLanguage":"ja-JP"`},
		{"大文字", `,"displayLanguage":"JA"`},
		{"前後に空白がある", `,"displayLanguage":" ja "`},
		{"数値", `,"displayLanguage":1`},
		{"null", `,"displayLanguage":null`},
		{"配列", `,"displayLanguage":["ja"]`},
		{"オブジェクト", `,"displayLanguage":{"language":"ja","` + marker + `":"` + marker + `"}`},
		{"真偽値", `,"displayLanguage":true`},
		{"目印を含む文字列", `,"displayLanguage":"` + marker + `"`},
		{"目印を含む長い文字列", `,"displayLanguage":` + long},
		{"文字列として正しくない並び", ",\"displayLanguage\":\"ja\xff\""},
		{"項目の名前の、大文字と小文字が異なる", `,"DisplayLanguage":"ja","displaylanguage":"ja"`},
	}
	s := startServer(t)
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			contact := "visitor" + string(rune('a'+i)) + "@example.com"

			resp := s.requestSignupRaw([]byte(`{"contact":"` + contact + `"` + tt.body + `}`))

			requireNoContent(t, resp)
			notices := s.notices.to(contact)
			if len(notices) != 1 || notices[0].Language != domain.DisplayLanguageEnglish {
				t.Fatalf("既定の言語の案内が、送られていない: %+v", notices)
			}
			if strings.Contains(notices[0].Credential, marker) || strings.Contains(notices[0].To, marker) {
				t.Fatalf("指定した値が、ポートに渡った値に現れる: %+v", notices[0])
			}
			requireNoInternals(t, resp)
		})
	}

	// 登録済みの連絡先でも、同じである。
	registered := presetAccounts["alice"].Contact
	requireNoContent(t, s.requestSignupIn(registered, `"`+marker+`"`))
	if notices := s.notices.to(registered); len(notices) != 1 || !notices[0].Registered || notices[0].Language != domain.DisplayLanguageEnglish {
		t.Fatalf("既定の言語の案内が、送られていない: %+v", notices)
	}

	// 案内を送れなかった場合のエラーの記録にも、指定した値は、現れない。
	s.notices.setFailure(&noticeFailure{})
	requireError(t, s.requestSignupIn("failing@example.com", `"`+marker+`"`), http.StatusInternalServerError, "internal")

	if logs := s.logs.String(); strings.Contains(logs, marker) {
		t.Fatal("指定した値が、ログの出力に現れる")
	}
	if got := s.eventsOf("signup_requested"); len(got) != len(tests)+2 {
		t.Fatalf("受け付けた申し込みの記録の数が違う: %d", len(got))
	}
}

// noticeFailure は、案内を送れなかったことを表す、テスト用のエラーである。
type noticeFailure struct{}

func (*noticeFailure) Error() string { return "notice could not be sent" }

// ML-18: 指定は、形式の誤りを生じない。ほかの形式の誤り(連絡先がない、本文の大きさの上限)と、
// 連絡先の規則による拒否は、指定に依らず、これまで通りである。
func TestSignupLanguage_DesignationDoesNotChangeRejections(t *testing.T) {
	s := startServer(t)

	for _, body := range []string{
		`{"displayLanguage":"ja"}`,
		`{"contact":1,"displayLanguage":"ja"}`,
		`{"contact":"dave@example.com","displayLanguage":"ja"`,
		`{"contact":"dave@example.com","displayLanguage":"` + strings.Repeat("x", 17<<10) + `"}`,
	} {
		requireError(t, s.requestSignupRaw([]byte(body)), http.StatusBadRequest, "invalid_input")
	}
	for _, designation := range []string{`"ja"`, `"en"`, `"fr"`, `1`} {
		requireInvalidFields(t, s.requestSignupIn("not-a-contact", designation), "contact")
	}
	if len(s.notices.all()) != 0 || s.count("signups") != 0 {
		t.Fatal("拒否した申し込みで、案内を送ったか、申し込みを置いた")
	}
}

// ML-21: 記録される出来事の種類と項目は、指定によって変わらない。表示言語は、記録に含まれない。
func TestSignupLanguage_EventsDoNotDependOnLanguage(t *testing.T) {
	record := func(body string) []string {
		s := startServer(t)
		registered := presetAccounts["alice"].Contact
		requireNoContent(t, s.requestSignupRaw([]byte(`{"contact":"`+dave.Contact+`"`+body+`}`)))
		requireNoContent(t, s.requestSignupRaw([]byte(`{"contact":"`+registered+`"`+body+`}`)))
		s.notices.setFailure(&noticeFailure{})
		requireError(t, s.requestSignupRaw([]byte(`{"contact":"erin@example.com"`+body+`}`)), http.StatusInternalServerError, "internal")

		var lines []string
		for _, line := range s.logLines() {
			lines = append(lines, canonicalJSON(withoutTime(line)))
		}
		return lines
	}

	want := record(``)
	if len(want) != 5 {
		// 受け付けた申し込みが3件、案内を送れなかったことと、完了できなかったことが、1件ずつ。
		t.Fatalf("記録の数が違う: %v", want)
	}
	for _, body := range []string{`,"displayLanguage":"ja"`, `,"displayLanguage":"en"`, `,"displayLanguage":"fr"`, `,"displayLanguage":7`} {
		got := record(body)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("指定 %s で、記録が変わった:\n got %v\nwant %v", body, got, want)
		}
	}
	for _, line := range want {
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		for name := range fields {
			if strings.Contains(strings.ToLower(name), "language") || strings.Contains(strings.ToLower(name), "locale") {
				t.Fatalf("記録に、表示言語の項目がある: %s", line)
			}
		}
	}
}

// withoutTime は、記録の行から、発生時刻を除く。
func withoutTime(line map[string]any) map[string]any {
	out := map[string]any{}
	for name, value := range line {
		if name != "time" {
			out[name] = value
		}
	}
	return out
}

// SC-26: 再設定と、連絡先の変更の申し込みでも、案内を送るポートに、添えた言語が渡る。対応する言語でない指定、
// 文字列でない指定、省略は、既定の言語(英語)になり、拒否されない(ML-16〜ML-18)。どちらの言語の案内の資格でも、
// 完了できる(ML-19)。
func TestSecretAndContactLanguage(t *testing.T) {
	tests := []struct {
		body string // contact の後ろに置く、要求の本文の続き
		want domain.DisplayLanguage
	}{
		{`,"displayLanguage":"ja"`, domain.DisplayLanguageJapanese},
		{`,"displayLanguage":"en"`, domain.DisplayLanguageEnglish},
		{``, domain.DisplayLanguageEnglish},
		{`,"displayLanguage":"fr"`, domain.DisplayLanguageEnglish},
		{`,"displayLanguage":1`, domain.DisplayLanguageEnglish},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			s := startServer(t)
			a := s.ensurePreset("alice")
			alice := s.as("alice")
			header := map[string]string{"Content-Type": "application/json"}

			requireNoContent(t, s.do(http.MethodPost, "/api/secret-resets", header, []byte(`{"contact":"`+a.Contact+`"`+tt.body+`}`)))
			requireNoContent(t, s.do(http.MethodPost, "/api/contact-changes", alice.header(), []byte(`{"currentSecret":"`+a.Secret+`","contact":"`+aliceNewContact+`"`+tt.body+`}`)))
			s.dispatch()

			reset := s.latestNotice(secretResetNotice, a.Contact)
			change := s.latestNotice(contactChangeNotice, aliceNewContact)
			if reset.Language != tt.want || change.Language != tt.want {
				t.Fatalf("案内の言語が違う: %v, %v", reset.Language, change.Language)
			}
			requireNoContent(t, s.completeContactChange(alice, change.Credential))
			requireNoContent(t, s.completeReset(s.mustResetCredential(aliceNewContact), newAliceSecret))
			_ = reset
		})
	}
}

// SC-26、ML-21: 出来事の記録は、表示言語の指定に依らない。
func TestSecretAndContactLanguage_EventsDoNotDependOnLanguage(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	requireNoContent(t, s.requestReset(a.Contact, "ja"))
	requireNoContent(t, s.requestReset(a.Contact, "en"))
	s.dispatch()
	if strings.Contains(s.logs.String(), `"ja"`) || strings.Contains(s.logs.String(), "display") {
		t.Fatal("記録に、表示言語が現れる")
	}
	if n := len(s.eventsOf("secret_reset_requested")); n != 2 {
		t.Fatalf("記録の数が違う: %d", n)
	}
}
