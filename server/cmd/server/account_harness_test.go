package main

import (
	"encoding/json"
	"net/http"
)

// 秘密と連絡先の操作を送る、テストの補助である。

func (s *testServer) postJSON(path string, header map[string]string, fields map[string]string) response {
	s.t.Helper()
	body, err := json.Marshal(fields)
	if err != nil {
		s.t.Fatal(err)
	}
	if header == nil {
		header = map[string]string{"Content-Type": "application/json"}
	}
	return s.do(http.MethodPost, path, header, body)
}

// requestReset は、再設定の申し込みを送る。language が空であれば、表示言語の指定を添えない。
func (s *testServer) requestReset(contact, language string) response {
	s.t.Helper()
	fields := map[string]string{"contact": contact}
	if language != "" {
		fields["displayLanguage"] = language
	}
	return s.postJSON("/api/secret-resets", nil, fields)
}

// dispatch は、案内を送る手順を、直接に1回行う(ADR-043)。
func (s *testServer) dispatch() {
	s.dispatcher.Dispatch(s.t.Context())
}

// latestNotice は、宛先に送った、種類の、最も新しい案内を返す。なければ、テストを失敗させる。
func (s *testServer) latestNotice(kind noticeKind, contact string) sentNotice {
	s.t.Helper()
	var found []sentNotice
	for _, n := range s.notices.to(contact) {
		if n.Kind == kind {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		s.t.Fatalf("案内が届いていない: %v %s", kind, contact)
	}
	return found[len(found)-1]
}

// noticesOf は、宛先に送った、種類の案内の数を返す。
func (s *testServer) noticesOf(kind noticeKind, contact string) int {
	n := 0
	for _, notice := range s.notices.to(contact) {
		if notice.Kind == kind {
			n++
		}
	}
	return n
}

// mustResetCredential は、再設定を申し込み、案内を送る手順を行って、届いた案内の資格を返す。
func (s *testServer) mustResetCredential(contact string) string {
	s.t.Helper()
	requireNoContent(s.t, s.requestReset(contact, ""))
	s.dispatch()
	return s.latestNotice(secretResetNotice, contact).Credential
}

func (s *testServer) completeReset(credential, secret string) response {
	s.t.Helper()
	return s.postJSON("/api/secret-resets/completion", nil, map[string]string{"secretResetCredential": credential, "secret": secret})
}

func (s *testServer) changeSecret(b *browser, current, secret string) response {
	s.t.Helper()
	body, err := json.Marshal(map[string]string{"currentSecret": current, "secret": secret})
	if err != nil {
		s.t.Fatal(err)
	}
	return s.do(http.MethodPut, "/api/account/secret", b.header(), body)
}

func (s *testServer) ownContact(b *browser) response {
	s.t.Helper()
	return s.do(http.MethodGet, "/api/account/contact", b.header(), nil)
}

// requireOwnContact は、本人の連絡先の応答が、contact だけを持つことを確かめる。
func (s *testServer) requireOwnContact(b *browser, contact string) {
	s.t.Helper()
	resp := s.ownContact(b)
	if resp.Status != http.StatusOK || string(resp.Body) != `{"contact":"`+contact+`"}` {
		s.t.Fatalf("本人の連絡先が違う: %d %s", resp.Status, resp.Body)
	}
}

func (s *testServer) requestContactChange(b *browser, current, contact, language string) response {
	s.t.Helper()
	fields := map[string]string{"currentSecret": current, "contact": contact}
	if language != "" {
		fields["displayLanguage"] = language
	}
	return s.postJSON("/api/contact-changes", b.header(), fields)
}

// mustChangeCredential は、連絡先の変更を申し込み、案内を送る手順を行って、新しい連絡先に届いた案内の資格を返す。
func (s *testServer) mustChangeCredential(b *browser, current, contact string) string {
	s.t.Helper()
	requireNoContent(s.t, s.requestContactChange(b, current, contact, ""))
	s.dispatch()
	return s.latestNotice(contactChangeNotice, contact).Credential
}

func (s *testServer) completeContactChange(b *browser, credential string) response {
	s.t.Helper()
	return s.postJSON("/api/contact-changes/completion", b.header(), map[string]string{"contactChangeCredential": credential})
}

// storedSecret は、利用者の、保管した秘密を、保管先から、直接に読む。
func (s *testServer) storedSecret(contact string) string {
	s.t.Helper()
	var hash string
	if err := s.pool.QueryRow(s.t.Context(), "SELECT secret_hash FROM users WHERE contact = $1", contact).Scan(&hash); err != nil {
		s.t.Fatal(err)
	}
	return hash
}
