package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// sessionProfile は、b のログイン状態を確かめる操作が運ぶ、本人のプロフィールを返す。
func (s *testServer) sessionProfile(b *browser) openapi.Profile {
	s.t.Helper()
	resp := s.getSession(b.Cookie)
	var status openapi.SessionStatus
	decodeStrict(s.t, resp.Body, &status)
	if resp.Status != http.StatusOK || !status.Authenticated || status.Session == nil {
		s.t.Fatalf("ログインしていない: %d %s", resp.Status, resp.Body)
	}
	return status.Session.User
}

// mustFind は、b として、相手の特定が完了することを確かめ、応答を、定めた項目だけを許して読む。
func (s *testServer) mustFind(b *browser, handle string) openapi.FoundUser {
	s.t.Helper()
	resp := s.findUser(b, handle)
	if resp.Status != http.StatusOK {
		s.t.Fatalf("%q を特定できなかった: %d %s", handle, resp.Status, resp.Body)
	}
	var out openapi.FoundUser
	decodeStrict(s.t, resp.Body, &out)
	return out
}

// requireProfile は、端末が次に受け取るイベント(定期の知らせを除く)が、want のプロフィールの配信であることを
// 確かめる。conversation が空であれば、本人に届けるもの(会話の識別子を持たない)とする(ADR-049)。
func (c *wsClient) requireProfile(want openapi.Profile, conversation string) {
	c.t.Helper()
	ev := c.nextIncludingPresence()
	if ev.Type != "profile" || ev.Profile.Profile != want {
		c.t.Fatalf("プロフィールの配信が違う: %s, want %+v", ev.Raw, want)
	}
	got := ""
	if ev.Profile.ConversationId != nil {
		got = *ev.Profile.ConversationId
		if got == "" {
			c.t.Fatalf("会話の識別子が、空の文字列である: %s", ev.Raw)
		}
	}
	if got != conversation {
		c.t.Fatalf("プロフィールの配信の、会話の識別子が違う: %s, want %q", ev.Raw, conversation)
	}
}

// profileOf は、識別名と表示名と番号から、プロフィールを作る。
func profileOf(handle, displayName string, revision int64) openapi.Profile {
	return openapi.Profile{Handle: handle, DisplayName: displayName, Revision: revision}
}

// PF-01、PF-09、PF-10、PF-12、PF-17: 保存は、完了を示し、本人の、すべての端末(会話の識別子なし)と、会話を共有する
// 相手の端末(会話の識別子あり)に、操作なしに届く。会話を共有しない carol の端末と、プレゼンスには、何も届かない。
// 以後の取得と、知らせは、変更後のプロフィールを運ぶ。ログイン状態は、どのブラウザでも、有効なままである。
func TestProfileSave_CompletesAndDelivers(t *testing.T) {
	s := presenceServer(t)
	a := presetAccounts["alice"]
	alice := s.as("alice")
	other := s.newBrowser("alice")
	aliceTab := s.connectAs(alice)
	otherTab := s.connectAs(other)
	bobTab := s.connect("bob")
	carolTab := s.connect("carol")
	aliceTab.requirePresence("bob", true)
	otherTab.requirePresence("bob", true)
	ab := s.conversationID("alice", "bob")
	if aliceTab.self != aliceProfile {
		t.Fatalf("知らせの、本人のプロフィールが違う: %+v", aliceTab.self)
	}

	steps := []struct {
		name   string
		fields map[string]string
		want   openapi.Profile
	}{
		{"表示名だけ", map[string]string{"displayName": "Alice New"}, profileOf("alice", "Alice New", 2)},
		{"識別名だけ", map[string]string{"handle": "alice_2"}, profileOf("alice_2", "Alice New", 3)},
		{"両方", map[string]string{"handle": "alice_3", "displayName": "Alice Third"}, profileOf("alice_3", "Alice Third", 4)},
	}
	for _, step := range steps {
		if got := s.mustSaveProfile(alice, step.fields); got != step.want {
			t.Fatalf("%s: 保存の応答が違う: %+v", step.name, got)
		}
		aliceTab.requireProfile(step.want, "")
		otherTab.requireProfile(step.want, "")
		bobTab.requireProfile(step.want, ab)
	}
	// carol には、変更も、変更があったことも届かない(番兵)。bob と alice には、プレゼンスの変化が届かない。
	toCarol := s.mustSend("bob", "carol", "sentinel")
	carolTab.requireNextIncludingPresence(toCarol)
	bobTab.requireNextIncludingPresence(toCarol)
	bobTab.requirePresence("carol", true) // bob と carol の会話の成立
	toBob := s.mustSend("alice", "bob", "after")
	bobTab.requireNextIncludingPresence(toBob)
	aliceTab.requireNextIncludingPresence(toBob)

	final := steps[len(steps)-1].want
	// PF-10: 以後の取得は、変更後のプロフィールを運ぶ。
	bob := s.as("bob")
	list := s.mustListFrom(bob, "")
	if len(list.Conversations) != 2 || list.Conversations[0].Peer != final || list.Conversations[0].ConversationId != ab {
		t.Fatalf("一覧が違う: %+v", list)
	}
	history := s.historyPageFrom(bob, "alice_3", "")
	if history.Peer == nil || *history.Peer != final || history.ConversationId == nil || *history.ConversationId != ab {
		t.Fatalf("履歴が違う: %+v", history)
	}
	older := s.historyPageFrom(bob, "ALICE_3", "?before=2")
	if older.Peer == nil || *older.Peer != final || len(older.Messages) != 1 {
		t.Fatalf("遡る取得が違う: %+v", older)
	}
	found := s.mustFind(bob, "Alice_3")
	if found.Handle != final.Handle || found.DisplayName != final.DisplayName || found.Revision == nil || *found.Revision != final.Revision ||
		found.ConversationId == nil || *found.ConversationId != ab {
		t.Fatalf("相手の特定の応答が違う: %+v", found)
	}
	for _, b := range []*browser{alice, other} {
		if got := s.sessionProfile(b); got != final {
			t.Fatalf("ログイン状態を確かめる操作の応答が違う: %+v", got)
		}
	}
	// PF-17: 接続の知らせは、変更後の、本人のプロフィールを運ぶ。
	if got := s.connectAs(alice).self; got != final {
		t.Fatalf("知らせの、本人のプロフィールが違う: %+v", got)
	}
	// PF-01: 同じ連絡先と秘密で、ログインできる。
	if got := s.sessionProfile(s.mustLogin(a.Contact, a.Secret)); got != final {
		t.Fatalf("ログインし直した後のプロフィールが違う: %+v", got)
	}
}

// PF-01: alice の2つの端末の、一方が表示名を、他方が識別名を、保存すると(後の端末は、先の変更を受け取っていない)、
// 両方が保存され、後の保存は、先の変更を、以前の値に戻さない。
func TestProfileSave_TwoDevicesDifferentFields(t *testing.T) {
	s := startServer(t)
	first := s.as("alice")
	second := s.newBrowser("alice")

	s.mustSaveProfile(first, map[string]string{"displayName": "From First"})
	got := s.mustSaveProfile(second, map[string]string{"handle": "from_second"})

	if want := profileOf("from_second", "From First", 3); got != want || s.sessionProfile(first) != want {
		t.Fatalf("両方が保存されていない: %+v", got)
	}
}

// PF-02、PF-06: 規則を満たさない項目は、すべて示して拒否され、どちらも置き換わらない。表示名の、前後の空白文字は、
// 除かれる。対象は、ログイン状態が示す利用者だけであり、要求に他の利用者を示す値を添えても、変わらない。
func TestProfileSave_RulesAndTarget(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	bob := s.as("bob")

	requireInvalidFields(t, s.saveProfile(alice, map[string]string{"handle": "a b", "displayName": "Valid"}), "handle")
	requireInvalidFields(t, s.saveProfile(alice, map[string]string{"handle": "valid_handle", "displayName": " "}), "displayName")
	requireInvalidFields(t, s.saveProfile(alice, map[string]string{"handle": "ab", "displayName": strings.Repeat("a", 51)}), "handle", "displayName")
	requireInvalidFields(t, s.saveProfile(alice, map[string]string{"handle": strings.Repeat("a", 21)}), "handle")
	if got := s.sessionProfile(alice); got != aliceProfile {
		t.Fatalf("拒否された保存で、プロフィールが変わった: %+v", got)
	}

	// 境界の内側(識別名は3〜20文字、表示名は1〜50文字)。前後の空白文字は、除かれる。
	if got := s.mustSaveProfile(alice, map[string]string{"handle": "abc", "displayName": "  " + strings.Repeat("あ", 50) + "\t"}); got != profileOf("abc", strings.Repeat("あ", 50), 2) {
		t.Fatalf("境界の内側の保存の応答が違う: %+v", got)
	}
	if got := s.mustSaveProfile(alice, map[string]string{"handle": strings.Repeat("a", 20), "displayName": "A"}); got != profileOf(strings.Repeat("a", 20), "A", 3) {
		t.Fatalf("境界の内側の保存の応答が違う: %+v", got)
	}

	// 他の利用者を示す値を、クエリと本文に添えても、対象は、ログイン状態が示す利用者である。
	body := `{"displayName":"Target","userId":"` + presetAccounts["bob"].ID + `","user":"bob","handleOf":"bob"}`
	resp := s.do(http.MethodPatch, profilePath+"?user=bob&handle=bob", alice.header(), []byte(body))
	if resp.Status != http.StatusOK {
		t.Fatalf("保存が完了しなかった: %d %s", resp.Status, resp.Body)
	}
	if got := s.sessionProfile(alice); got.DisplayName != "Target" {
		t.Fatalf("alice のプロフィールが、変わっていない: %+v", got)
	}
	if got := s.sessionProfile(bob); got != bobProfile {
		t.Fatalf("bob のプロフィールが変わった: %+v", got)
	}
}

// PF-03: 他の利用者の識別名(大文字と小文字だけが異なるものを含む)への保存は、拒否され、同時に書き換えた表示名も、
// 置き換わらない。自分の識別名の、大文字と小文字だけの変更は、受け付けられる。登録を完了していない人の申し込みは、
// 識別名を妨げない。同じ識別名への、同時の保存は、1つだけが完了する。
func TestProfileSave_HandleTaken(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	s.as("bob")

	for _, handle := range []string{"bob", "BOB", "Bob"} {
		requireError(t, s.saveProfile(alice, map[string]string{"handle": handle, "displayName": "Changed"}), http.StatusConflict, "handle_taken")
	}
	if got := s.sessionProfile(alice); got != aliceProfile {
		t.Fatalf("拒否された保存で、プロフィールが変わった: %+v", got)
	}

	if got := s.mustSaveProfile(alice, map[string]string{"handle": "ALICE"}); got != profileOf("ALICE", "Alice", 2) {
		t.Fatalf("大文字と小文字だけの変更の応答が違う: %+v", got)
	}
	if got := s.mustFind(s.as("bob"), "alice"); got.Handle != "ALICE" {
		t.Fatalf("以前の綴りで、特定できない: %+v", got)
	}

	// 登録を完了していない人が、申し込んだだけでは、識別名は使われていない。
	credential := s.mustRequestSignup(dave.Contact, dave.Contact)
	s.mustSaveProfile(alice, map[string]string{"handle": dave.Handle})
	requireError(t, s.completeSignup(credential, dave.Handle, dave.DisplayName, dave.Secret), http.StatusConflict, "handle_taken")

	// 同時の保存(alice と carol が、同じ識別名へ)は、1つだけが完了する。
	carol := s.as("carol")
	var wg sync.WaitGroup
	results := make([]response, 2)
	for i, b := range []*browser{alice, carol} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = s.saveProfile(b, map[string]string{"handle": "same_new"})
		}()
	}
	wg.Wait()
	completed := 0
	for _, resp := range results {
		switch resp.Status {
		case http.StatusOK:
			completed++
		case http.StatusConflict:
			requireError(t, resp, http.StatusConflict, "handle_taken")
		default:
			t.Fatalf("応答が違う: %d %s", resp.Status, resp.Body)
		}
	}
	if completed != 1 {
		t.Fatalf("完了した保存の数が違う: %d", completed)
	}
}

// PF-04、PF-18: 現在と同じ内容の保存(表示名の前後の空白文字だけが異なる場合を含む)は、完了を示し、番号を増やさず、
// 届かず、上限に数えられない。上限に達している間も、完了を示す。
func TestProfileSave_UnchangedContent(t *testing.T) {
	s := presenceServer(t, withLimits(func(r *domain.LimitRules) {
		r.ProfileSavePerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	alice := s.as("alice")
	aliceTab := s.connectAs(alice)
	bobTab := s.connect("bob")
	aliceTab.requirePresence("bob", true)

	for _, fields := range []map[string]string{
		{"displayName": "Alice"},
		{"displayName": "  Alice \n"},
		{"handle": "alice"},
		{"handle": "alice", "displayName": "Alice"},
	} {
		if got := s.mustSaveProfile(alice, fields); got != aliceProfile {
			t.Fatalf("同じ内容の保存の応答が違う: %+v", got)
		}
	}
	// 届いていない(番兵)。
	sentinel := s.mustSend("bob", "alice", "sentinel")
	aliceTab.requireNextIncludingPresence(sentinel)
	bobTab.requireNextIncludingPresence(sentinel)

	// 数えられていないため、変更の保存は、1回、受け付けられる。
	changed := s.mustSaveProfile(alice, map[string]string{"displayName": "Changed"})
	requireRateLimited(t, s.saveProfile(alice, map[string]string{"displayName": "Again"}))
	// 上限に達している間も、同じ内容の保存は、完了を示す。
	if got := s.mustSaveProfile(alice, map[string]string{"displayName": " Changed "}); got != changed {
		t.Fatalf("上限に達している間の、同じ内容の保存の応答が違う: %+v", got)
	}
}

// failingProfiles は、ReplaceProfile を、失敗させられる、利用者を調べるポートである(PF-05)。
type failingProfiles struct {
	port.UserDirectory
	fail *atomic.Bool
}

var errProfileUnavailable = errors.New("profile store unavailable")

func (u failingProfiles) ReplaceProfile(ctx context.Context, id domain.UserID, edit domain.ProfileEdit) (domain.User, bool, bool, error) {
	if u.fail.Load() {
		return domain.User{}, false, false, errProfileUnavailable
	}
	return u.UserDirectory.ReplaceProfile(ctx, id, edit)
}

// PF-05、PF-21: 保管に失敗した保存は、完了を示さず、プロフィールを変えず、どの端末にも届かない。エラーとして記録される。
func TestProfileSave_StoreFailure(t *testing.T) {
	fail := &atomic.Bool{}
	s := presenceServer(t, withUsers(func(u port.UserDirectory) port.UserDirectory {
		return failingProfiles{UserDirectory: u, fail: fail}
	}))
	alice := s.as("alice")
	aliceTab := s.connectAs(alice)
	bobTab := s.connect("bob")
	aliceTab.requirePresence("bob", true)

	fail.Store(true)
	resp := s.saveProfile(alice, map[string]string{"displayName": "Will Fail"})
	requireError(t, resp, http.StatusInternalServerError, "internal")
	requireNoInternals(t, resp)
	fail.Store(false)

	if got := s.sessionProfile(alice); got != aliceProfile {
		t.Fatalf("保管に失敗した保存で、プロフィールが変わった: %+v", got)
	}
	sentinel := s.mustSend("bob", "alice", "sentinel")
	aliceTab.requireNextIncludingPresence(sentinel)
	bobTab.requireNextIncludingPresence(sentinel)
	failed := s.eventsOf("operation_failed")
	if len(failed) != 1 || failed[0]["operation"] != "save profile" || failed[0]["user_id"] != presetAccounts["alice"].ID {
		t.Fatalf("完了できなかった保存の記録が違う: %v", failed)
	}
	if strings.Contains(s.logs.String(), "Will Fail") {
		t.Fatal("ログに、表示名が含まれる")
	}
}

// PF-11: 宛先を読めずに、変更を届けられなかった場合も、保存は完了する。届ける手順の名前で記録される。
// bob の端末の表示は、次の取得で、その時点のプロフィールに合う。
func TestProfileSave_UndeliveredStillCompletes(t *testing.T) {
	fail := &atomic.Bool{}
	s := presenceServer(t, withReader(func(r port.ConversationReader) port.ConversationReader {
		return failingPeers{ConversationReader: r, fail: fail}
	}))
	alice := s.as("alice")
	bobTab := s.connect("bob")

	fail.Store(true)
	saved := s.mustSaveProfile(alice, map[string]string{"displayName": "Undelivered"})
	fail.Store(false)

	bobTab.requireNextIncludingPresence(s.mustSend("alice", "bob", "sentinel"))
	failed := s.eventsOf("operation_failed")
	if len(failed) != 1 || failed[0]["operation"] != "deliver profile" {
		t.Fatalf("届ける手順の失敗の記録が違う: %v", failed)
	}
	if got := s.mustListFrom(s.as("bob"), "").Conversations[0].Peer; got != saved {
		t.Fatalf("次の取得が、その時点のプロフィールを運ばない: %+v", got)
	}
}

// PF-07、PF-08: 識別名を変えると、以前の識別名では、どの利用者も、alice を特定できない(bob を含む)。新しい識別名で
// (大文字と小文字を違えても)、できる。会話を開いただけの carol の端末には、何も届かず、以前の識別名を指定する操作は、
// 存在しない利用者と同じ応答で拒否され、alice には何も届かない。以前の識別名は、直後から、他の人が、変更と登録に使え、
// その後は、その人を指す。
func TestProfileSave_PreviousHandle(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	bob := s.as("bob")
	carol := s.as("carol")
	s.mustSend("alice", "bob", "hello")
	s.mustFind(carol, "alice")
	if page := s.historyPageFrom(carol, "alice", ""); len(page.Messages) != 0 || page.ConversationId != nil || page.Peer != nil {
		t.Fatalf("成立していない会話の履歴が違う: %+v", page)
	}
	aliceTab := s.connectAs(alice)
	carolTab := s.connectAs(carol)

	saved := s.mustSaveProfile(alice, map[string]string{"handle": "alice_new"})

	notFound := s.findUser(carol, "nobody")
	for _, b := range []*browser{bob, carol} {
		for _, resp := range []response{s.findUser(b, "alice"), s.findUser(b, "ALICE")} {
			if resp.Status != notFound.Status || string(resp.Body) != string(notFound.Body) {
				t.Fatalf("以前の識別名の特定の応答が、存在しない利用者と違う: %d %s", resp.Status, resp.Body)
			}
		}
	}
	requireError(t, s.historyFrom(carol, "alice"), http.StatusNotFound, "not_found")
	requireError(t, s.sendFrom(carol, "alice", "to old handle"), http.StatusNotFound, "not_found")
	if got := s.mustFind(bob, "ALICE_NEW"); got.Handle != saved.Handle || got.DisplayName != saved.DisplayName {
		t.Fatalf("新しい識別名で、特定できない: %+v", got)
	}
	// carol の端末には、変更も、変更があったことも届かない。alice には、carol の操作が届かない(番兵)。
	carolTab.requireNextIncludingPresence(s.mustSend("bob", "carol", "sentinel"))
	aliceTab.requireProfile(saved, "")
	aliceTab.requireNextIncludingPresence(s.mustSend("bob", "alice_new", "sentinel"))
	s.requireStored(2, 3)

	// 以前の識別名は、dave が、変更に使え、その後は、dave を指す。dave が離した後は、訪問者が、登録に使える。
	s.mustRegister(dave)
	daveBrowser := s.mustLogin(dave.Contact, dave.Secret)
	s.mustSaveProfile(daveBrowser, map[string]string{"handle": "alice"})
	if got := s.mustFind(carol, "alice"); got.DisplayName != dave.DisplayName {
		t.Fatalf("以前の識別名が、dave を指さない: %+v", got)
	}
	s.mustSaveProfile(daveBrowser, map[string]string{"handle": dave.Handle})
	erin := account{Contact: "erin@example.com", Handle: "alice", DisplayName: "Erin", Secret: "erin passphrase for tests"}
	s.mustRegister(erin)
	// 他の人が使っていれば、alice は、戻せない。
	requireError(t, s.saveProfile(alice, map[string]string{"handle": "alice"}), http.StatusConflict, "handle_taken")
}

// PF-07: 他の人が使っていなければ、alice は、以前の識別名に戻せる。
func TestProfileSave_RevertHandle(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")

	s.mustSaveProfile(alice, map[string]string{"handle": "alice_new"})
	if got := s.mustSaveProfile(alice, map[string]string{"handle": "alice"}); got != profileOf("alice", "Alice", 3) {
		t.Fatalf("戻した保存の応答が違う: %+v", got)
	}
}

// PF-18、PF-21: 保存の上限(利用者ごと)。使われている識別名への保存は数えられ、規則を満たさない保存は数えられない。
// 上限に達している間、使われている識別名と、使われていない識別名への保存は、同じ応答で拒否される。すべての端末を通して
// 数え、bob の保存を妨げない。定めた時間が過ぎると、再び受け付けられる。
func TestLimit_ProfileSavePerUser(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.ProfileSavePerUser = domain.LimitRule{Count: 3, Window: time.Hour}
	}))
	alice := s.as("alice")
	other := s.newBrowser("alice")
	s.as("bob")

	requireInvalidFields(t, s.saveProfile(alice, map[string]string{"handle": "!"}), "handle")
	s.mustSaveProfile(alice, map[string]string{"displayName": "One"})
	requireError(t, s.saveProfile(other, map[string]string{"handle": "bob"}), http.StatusConflict, "handle_taken")
	s.mustSaveProfile(other, map[string]string{"displayName": "Three"})

	taken := s.saveProfile(alice, map[string]string{"handle": "bob"})
	free := s.saveProfile(alice, map[string]string{"handle": "free_handle"})
	requireRateLimited(t, taken)
	requireRateLimited(t, free)
	if string(taken.Body) != string(free.Body) {
		t.Fatalf("上限に達している間の応答が、識別名によって違う: %s, %s", taken.Body, free.Body)
	}
	requireInvalidFields(t, s.saveProfile(other, map[string]string{"displayName": ""}), "displayName")
	if got := s.sessionProfile(alice); got != profileOf("alice", "Three", 3) {
		t.Fatalf("拒否された保存で、プロフィールが変わった: %+v", got)
	}
	s.mustSaveProfile(s.as("bob"), map[string]string{"displayName": "Bob Changed"})

	events := s.eventsOf("limit_exceeded")
	if len(events) != 2 || events[0]["limit"] != "profile_save_per_user" || events[0]["user_id"] != presetAccounts["alice"].ID {
		t.Fatalf("上限の超過の記録が違う: %v", events)
	}

	s.clock.advance(time.Hour)
	s.mustSaveProfile(alice, map[string]string{"handle": "free_handle"})
}

// PF-20: 画面の構造と、保管先の問い合わせの中で意味を持つ文字を含む表示名は、そのまま保管され、取得と配信で、
// 入力された通りに返る。
func TestProfileSave_SpecialCharacters(t *testing.T) {
	s := presenceServer(t)
	bobTab := s.connect("bob")
	name := `<b>"A'</b>; DROP TABLE users; --\&`

	saved := s.mustSaveProfile(s.as("alice"), map[string]string{"displayName": name})

	if saved.DisplayName != name {
		t.Fatalf("保存の応答が、入力された通りでない: %q", saved.DisplayName)
	}
	bobTab.requireProfile(saved, s.conversationID("alice", "bob"))
	if got := s.mustListFrom(s.as("bob"), "").Conversations[0].Peer.DisplayName; got != name {
		t.Fatalf("一覧の表示名が、入力された通りでない: %q", got)
	}
	var stored string
	if err := s.pool.QueryRow(context.Background(), "SELECT display_name FROM users WHERE handle = 'alice'").Scan(&stored); err != nil || stored != name {
		t.Fatalf("保管された表示名が、入力された通りでない: %q, %v", stored, err)
	}
}

// PF-21、PF-22: プロフィールの変更は、出来事として記録されない。ログに、以前の、と、新しい、識別名と表示名が
// 現れない。置き換えの後、以前の識別名と表示名は、保管データに残らない。
func TestProfileSave_NotRecordedAndNotRetained(t *testing.T) {
	s := startServer(t)
	alice := s.as("alice")
	before := len(s.logLines())

	s.mustSaveProfile(alice, map[string]string{"handle": "marker_handle", "displayName": "Marker Display"})
	requireError(t, s.saveProfile(alice, map[string]string{"handle": "bob", "displayName": "Marker Rejected"}), http.StatusConflict, "handle_taken")

	for _, line := range s.logLines()[before:] {
		if line["msg"] == "event" {
			t.Fatalf("プロフィールの保存が、出来事として記録された: %v", line)
		}
	}
	logs := s.logs.String()
	for _, value := range []string{"marker_handle", "Marker Display", "Marker Rejected", `"Alice"`} {
		if strings.Contains(logs, value) {
			t.Fatalf("ログに、識別名か表示名(%q)が含まれる", value)
		}
	}
	var rows int
	if err := s.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM users WHERE handle = 'alice' OR display_name = 'Alice'").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("以前の識別名か表示名が、保管データに残る: %d, %v", rows, err)
	}
}

// failingUserReads は、FindByID を、失敗させられる、利用者を調べるポートである(PF-11)。
type failingUserReads struct {
	port.UserDirectory
	fail *atomic.Bool
}

func (u failingUserReads) FindByID(ctx context.Context, id domain.UserID) (domain.User, bool, error) {
	if u.fail.Load() {
		return domain.User{}, false, errProfileUnavailable
	}
	return u.UserDirectory.FindByID(ctx, id)
}

// PF-11、ADR-049: carol が alice を特定した後に、alice が表示名を変え、carol が最初のメッセージを送信すると、
// carol の端末への配信は、alice の、その時点のプロフィールを運ぶ。以後の変更も、carol の端末に届く。
// 成立のときの読み直しに失敗した場合も、送信は完了し、読み直しの手順の名前で記録される。
func TestEstablishment_CarriesCurrentProfiles(t *testing.T) {
	fail := &atomic.Bool{}
	s := startServer(t, withUsers(func(u port.UserDirectory) port.UserDirectory {
		return failingUserReads{UserDirectory: u, fail: fail}
	}))
	alice := s.as("alice")
	carol := s.as("carol")
	carolTab := s.connectAs(carol)
	if found := s.mustFind(carol, "alice"); found.Revision != nil || found.ConversationId != nil {
		t.Fatalf("成立していない会話の相手の特定が、番号か、会話の識別子を運ぶ: %+v", found)
	}
	changed := s.mustSaveProfile(alice, map[string]string{"displayName": "Alice Before"})

	sent := s.mustSend("carol", "alice", "first")
	ev := carolTab.requireNext(sent)
	if ev.Peer != changed || !ev.Message.Own {
		t.Fatalf("成立のときの配信が、その時点のプロフィールを運ばない: %s", ev.Raw)
	}
	carolTab.requirePresence("alice", false)
	later := s.mustSaveProfile(alice, map[string]string{"displayName": "Alice After"})
	carolTab.requireProfile(later, sent.ConversationId)

	// 読み直しに失敗した場合も、送信は、完了する。
	fail.Store(true)
	s.mustSend("bob", "alice", "first from bob")
	fail.Store(false)
	failed := s.eventsOf("operation_failed")
	// 参加者ごとに、記録される。
	if len(failed) != 2 || failed[0]["operation"] != "reload participants" || failed[1]["operation"] != "reload participants" {
		t.Fatalf("読み直しの失敗の記録が違う: %v", failed)
	}
	if got := s.mustHistory("alice", "bob"); len(got) != 1 {
		t.Fatalf("送信が保管されていない: %+v", got)
	}
}
