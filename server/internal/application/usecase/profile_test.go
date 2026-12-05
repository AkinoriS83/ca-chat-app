package usecase

import (
	"context"
	"slices"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

func (w *world) saveProfile(t *testing.T, name string, in SaveProfileInput) (SaveProfileOutput, error) {
	t.Helper()
	in.Actor, in.Source = as(name), source
	return w.profileEditor().Save(context.Background(), in)
}

func displayNameInput(name string) SaveProfileInput {
	return SaveProfileInput{DisplayName: name, HasDisplayName: true}
}

func handleInput(handle string) SaveProfileInput {
	return SaveProfileInput{Handle: handle, HasHandle: true}
}

// PF-01、PF-09、ADR-049: 保存は、書き換えた項目だけを置き換え、保存の後の、本人のプロフィールを返す。
// 置き換えの後に、宛先を読み、本人と、成立した会話の相手に届ける。プレゼンスは、届けない。
func TestSaveProfile_ReplacesAndDelivers(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.log.calls = nil

	out, err := w.saveProfile(t, "alice", displayNameInput("  Alice A  "))
	if err != nil {
		t.Fatal(err)
	}
	if out.Profile != (ProfileView{Handle: "alice", DisplayName: "Alice A", Revision: 2}) {
		t.Fatalf("出力が違う: %+v", out.Profile)
	}
	// 書き換えていない識別名は、渡さない(PF-D5)。表示名は、前後の空白を除いた値である。
	if len(w.users.replaced) != 1 || w.users.replaced[0].HasHandle || w.users.replaced[0].DisplayName.String() != "Alice A" {
		t.Fatalf("置き換えに渡した項目が違う: %+v", w.users.replaced)
	}
	if len(w.profiles.delivered) != 1 {
		t.Fatalf("届けた回数が違う: %d", len(w.profiles.delivered))
	}
	d := w.profiles.delivered[0]
	if d.subject.DisplayName.String() != "Alice A" || d.subject.ProfileRevision != 2 || !d.now.Equal(w.clock.now) {
		t.Fatalf("届けた内容が違う: %+v", d)
	}
	if !slices.Equal(w.handlesOf(t, alice.ID, d.recipients), []string{"bob"}) {
		t.Fatalf("宛先が違う: %+v", d.recipients)
	}
	if len(w.presence.announced) != 0 {
		t.Fatal("プレゼンスを届けた")
	}
	if got := w.limiter.admittedOf(domain.LimitProfileSavePerUser); len(got) != 1 || got[0].Subject != string(alice.ID) {
		t.Fatalf("数え方が違う: %+v", got)
	}
	// PF-21、PF-D8: プロフィールの変更は、出来事として記録しない。
	requireEvents(t, w.events)

	// 両方を書き換えた保存。
	out, err = w.saveProfile(t, "alice", SaveProfileInput{Handle: "alice_2", HasHandle: true, DisplayName: "Alice B", HasDisplayName: true})
	if err != nil || out.Profile != (ProfileView{Handle: "alice_2", DisplayName: "Alice B", Revision: 3}) {
		t.Fatalf("両方の保存: %+v, %v", out, err)
	}
}

// PF-02、PF-D5: 規則を満たさない項目の、すべてを挙げて拒否する。どちらも、置き換えない。数えない。
func TestSaveProfile_InvalidFields(t *testing.T) {
	w := newWorld().loginAll()

	_, err := w.saveProfile(t, "alice", SaveProfileInput{Handle: "ab", HasHandle: true, DisplayName: " ", HasDisplayName: true})
	requireInvalidFields(t, err, FieldHandle, FieldDisplayName)
	_, err = w.saveProfile(t, "alice", SaveProfileInput{Handle: "valid_handle", HasHandle: true, DisplayName: "", HasDisplayName: true})
	requireInvalidFields(t, err, FieldDisplayName)
	_, err = w.saveProfile(t, "alice", handleInput("bad handle"))
	requireInvalidFields(t, err, FieldHandle)

	if len(w.users.replaced) != 0 || len(w.limiter.admitted) != 0 || len(w.profiles.delivered) != 0 {
		t.Fatalf("置き換えたか、数えたか、届けた: %v, %v", w.users.replaced, w.limiter.admitted)
	}
}

// DD-19: 形式に合わない要求と、どちらの項目も持たない要求は、ログイン状態の確認の後に、形式の拒否とする。
func TestSaveProfile_MalformedAndEmpty(t *testing.T) {
	w := newWorld().loginAll()
	_, err := w.saveProfile(t, "alice", SaveProfileInput{Malformed: true})
	requireRejection(t, err, InvalidInput)
	_, err = w.saveProfile(t, "alice", SaveProfileInput{})
	requireRejection(t, err, InvalidInput)
	// ログイン状態が先である(RL-15)。
	_, err = w.saveProfile(t, "nobody", SaveProfileInput{Malformed: true})
	requireRejection(t, err, Unauthenticated)
	if len(w.users.replaced) != 0 {
		t.Fatal("置き換えた")
	}
}

// PF-04、DD-20: 現在のプロフィールと同じ内容の保存は、置き換えず、数えず、届けずに、完了とする。上限に達している間も、
// 完了とする。識別名の、大文字と小文字だけの違いは、変更である(PF-03)。
func TestSaveProfile_Unchanged(t *testing.T) {
	w := newWorld().loginAll()
	w.limiter.exceeded[domain.LimitProfileSavePerUser] = true

	for _, in := range []SaveProfileInput{
		displayNameInput(" Alice "),
		handleInput("alice"),
		{Handle: "alice", HasHandle: true, DisplayName: "Alice", HasDisplayName: true},
	} {
		out, err := w.saveProfile(t, "alice", in)
		if err != nil || out.Profile != (ProfileView{Handle: "alice", DisplayName: "Alice", Revision: 1}) {
			t.Fatalf("%+v: %+v, %v", in, out, err)
		}
	}
	if len(w.users.replaced) != 0 || len(w.profiles.delivered) != 0 {
		t.Fatal("置き換えたか、届けた")
	}

	// 大文字と小文字だけの違いは、変更であり、数える(上限に達していれば、拒否する)。
	_, err := w.saveProfile(t, "alice", handleInput("Alice"))
	requireRejection(t, err, RateLimited)
}

// DD-20: 比べた後に、ほかの端末が、同じ内容に変えていた場合は、数えた1回を戻し、届けずに、完了とする。
func TestSaveProfile_ChangedElsewhereToSameContent(t *testing.T) {
	w := newWorld().loginAll()
	w.users.beforeReplace = func() {
		changed := alice
		changed.DisplayName = domain.RestoreDisplayName("Alice A")
		changed.ProfileRevision = 2
		w.users.set(changed)
	}

	out, err := w.saveProfile(t, "alice", displayNameInput("Alice A"))
	if err != nil || out.Profile.Revision != 2 {
		t.Fatalf("%+v, %v", out, err)
	}
	if len(w.limiter.forgiven) != 1 || w.limiter.forgiven[0].Kind != domain.LimitProfileSavePerUser {
		t.Fatalf("数えた1回を戻していない: %+v", w.limiter.forgiven)
	}
	if len(w.profiles.delivered) != 0 {
		t.Fatal("届けた")
	}
}

// PF-03、PF-18: 使われている識別名への保存は、数えたまま、拒否する。上限に達している間は、使われているかどうかに
// 依らず、上限の拒否であり、上限の超過を記録する。規則の拒否は、上限より先である。
func TestSaveProfile_HandleTakenAndLimit(t *testing.T) {
	w := newWorld().loginAll()

	_, err := w.saveProfile(t, "alice", SaveProfileInput{Handle: "BOB", HasHandle: true, DisplayName: "New", HasDisplayName: true})
	requireRejection(t, err, HandleTaken)
	if len(w.limiter.admittedOf(domain.LimitProfileSavePerUser)) != 1 || len(w.limiter.forgiven) != 0 {
		t.Fatal("使われている識別名への保存を、数えていない")
	}
	if u, _, _ := w.users.FindByID(context.Background(), alice.ID); u.DisplayName.String() != "Alice" {
		t.Fatalf("変わった: %+v", u)
	}

	w.limiter.exceeded[domain.LimitProfileSavePerUser] = true
	_, takenErr := w.saveProfile(t, "alice", handleInput("bob"))
	_, freeErr := w.saveProfile(t, "alice", handleInput("free_one"))
	requireRejection(t, takenErr, RateLimited)
	requireRejection(t, freeErr, RateLimited)
	_, err = w.saveProfile(t, "alice", displayNameInput(""))
	requireInvalidFields(t, err, FieldDisplayName)
	requireEvents(t, w.events, domain.EventLimitExceeded, domain.EventLimitExceeded)
	if e := w.events.events[0]; e.Limit != domain.LimitProfileSavePerUser || e.UserID != alice.ID {
		t.Fatalf("記録の項目が違う: %+v", e)
	}
}

// PF-05: 保管に失敗した保存は、数えたまま、完了できなかったことを返し、届けない。
func TestSaveProfile_StoreFailure(t *testing.T) {
	w := newWorld().loginAll()
	w.users.replaceErr = errBoom

	_, err := w.saveProfile(t, "alice", displayNameInput("Alice A"))
	requireFailure(t, err)
	if len(w.profiles.delivered) != 0 || len(w.limiter.forgiven) != 0 {
		t.Fatal("届けたか、数えた1回を戻した")
	}
}

// DD-21、PF-11: 宛先を読めなかった場合も、保存は、完了とし、本人の接続にだけ届ける。手順の名前で記録する。
func TestSaveProfile_RecipientsReadFailure(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.store.peersErr = errBoom

	out, err := w.saveProfile(t, "alice", displayNameInput("Alice A"))
	if err != nil || out.Profile.DisplayName != "Alice A" {
		t.Fatalf("完了しなかった: %+v, %v", out, err)
	}
	if len(w.profiles.delivered) != 1 || len(w.profiles.delivered[0].recipients) != 0 {
		t.Fatalf("本人の接続にだけ届けていない: %+v", w.profiles.delivered)
	}
	requireEvents(t, w.events, domain.EventOperationFailed)
	if e := w.events.events[0]; e.Operation != "deliver profile" || e.UserID != alice.ID {
		t.Fatalf("記録の項目が違う: %+v", e)
	}
}

// PF-06: 対象は、ログイン状態が示す利用者である。
func TestSaveProfile_TargetsSessionUser(t *testing.T) {
	w := newWorld().loginAll()
	if _, err := w.saveProfile(t, "bob", displayNameInput("Bob B")); err != nil {
		t.Fatal(err)
	}
	if u, _, _ := w.users.FindByID(context.Background(), alice.ID); u.DisplayName.String() != "Alice" {
		t.Fatalf("alice が変わった: %+v", u)
	}
	if u, _, _ := w.users.FindByID(context.Background(), bob.ID); u.DisplayName.String() != "Bob B" {
		t.Fatalf("bob が変わらない: %+v", u)
	}
}
