package usecase

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// connect は、配信を受け始め、接続が成り立ったことを知らせる。
func (f *fixture) connect(t *testing.T, caller inport.Caller) inport.Subscription {
	t.Helper()
	_, sub, err := f.subscribe(caller, &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	sub.Established(context.Background())
	return sub
}

// otherDevice は、利用者の、別の端末のログイン状態を作り、その要求に伴うものと、識別子を返す。
func (f *fixture) otherDevice(t *testing.T, user domain.UserID) (inport.Caller, domain.SessionID) {
	t.Helper()
	token, id := newToken(t, 50), domain.RestoreSessionID("session-other")
	f.sessions.sessions[token.Hash()] = domain.Session{ID: id, User: user, ExpiresAt: f.now.Add(time.Hour)}
	return inport.Caller{Token: token.Reveal(), Source: testSource}, id
}

// wantPresences は、届けた変化が、どれも bob のものであり、宛先が、bob の相手(alice と carol)だけで、プレゼンスが、
// 順に、want であることと、順を示す値が、増えていることを確かめる。
func wantPresences(t *testing.T, f *fixture, want ...domain.Presence) {
	t.Helper()
	got := f.delivery.presences
	if len(got) != len(want) {
		t.Fatalf("届けた変化の数が違う: got %+v, want %v", got, want)
	}
	var last outport.Revision
	for i, one := range got {
		wantRecipients(t, one.to, alice, carol)
		if one.item.User != bob || one.item.Presence != want[i] {
			t.Errorf("%d 件目の変化が違う: %+v", i, one.item)
		}
		if one.item.Revision <= last {
			t.Errorf("%d 件目の、順を示す値が、増えていない: %d(前は %d)", i, one.item.Revision, last)
		}
		last = one.item.Revision
	}
}

// PRES-01、PRES-04、PRES-03: 登録しただけでは、数えない。接続が成り立つと、オンラインになり、相手に届ける。
// 2つ目の接続では、届けない。プレゼンスの変化を、記録しない。
func TestPresenceEstablished(t *testing.T) {
	f := newFixture(t)
	_, sub, err := f.subscribe(as(bob), &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	if counted, _ := f.delivery.CountOf(bob); counted != 0 {
		t.Errorf("登録しただけで、数えた: %d", counted)
	}
	wantPresences(t, f)

	f.events = nil
	sub.Established(context.Background())
	wantEvents(t, f.events, "Establish", "PartnersOf", "Directions", "Deliver")
	wantPresences(t, f, domain.Online)
	counted, revision := f.delivery.CountOf(bob)
	if counted != 1 || f.delivery.presences[0].item.Revision != revision {
		t.Errorf("数と、順を示す値が違う: %d %d", counted, revision)
	}

	f.connect(t, as(bob))
	wantPresences(t, f, domain.Online)
	wantRecorded(t, f.log)
}

// PRES-04: 会話を共有する利用者が居なければ、届けない。ブロックの向きも、引かない。
func TestPresenceWithoutPartners(t *testing.T) {
	f := newFixture(t)
	f.store.convs = nil
	f.events = nil
	f.connect(t, as(bob))
	if slices.Contains(f.events, "Deliver") || slices.Contains(f.events, "Directions") {
		t.Errorf("相手が居ないのに、向きを引いたか、届けた: %v", f.events)
	}
}

// presenceBlocks は、bob と alice の間の、ブロックの向きのそれぞれ。
func presenceBlocks() map[string][]fakeBlock {
	byBob, byAlice := fakeBlock{blocker: bob, blocked: alice}, fakeBlock{blocker: alice, blocked: bob}
	return map[string][]fakeBlock{
		"相手をブロックしている":   {byBob},
		"相手からブロックされている": {byAlice},
		"双方がブロックしている":   {byBob, byAlice},
	}
}

// PRES-04: ブロックの関係にある相手には、どちらの向きでも、届けず、ほかの相手には、届ける。関係は、届ける時点のもので決める。
func TestPresenceBlocked(t *testing.T) {
	ctx := context.Background()
	for name, blocks := range presenceBlocks() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			// 接続が成り立った時点では、ブロックの関係にない。
			sub := f.connect(t, as(bob))
			wantPresences(t, f, domain.Online)

			f.blocks.blocks = blocks
			f.now = sub.Disconnected(ctx)
			sub.Released(ctx)
			f.connect(t, as(bob))
			changed := f.delivery.presences[1:]
			if len(changed) != 2 || changed[0].item.Presence != domain.Offline || changed[1].item.Presence != domain.Online {
				t.Fatalf("届けた変化が違う: %+v", changed)
			}
			for _, one := range changed {
				wantRecipients(t, one.to, carol)
			}

			// 解除の後は、次の変化から、届ける。
			f.blocks.blocks = nil
			if err := f.logout(as(bob)); err != nil {
				t.Fatal(err)
			}
			wantRecipients(t, f.delivery.presences[3].to, alice, carol)
			wantRecorded(t, f.log)
		})
	}
}

// PRES-04: どの相手とも、ブロックの関係にあれば、届けない。
func TestPresenceAllPartnersBlocked(t *testing.T) {
	f := newFixture(t)
	f.blocks.blocks = []fakeBlock{{blocker: bob, blocked: alice}, {blocker: carol, blocked: bob}}
	f.events = nil
	f.connect(t, as(bob))
	if slices.Contains(f.events, "Deliver") {
		t.Errorf("ブロックの関係にある相手だけであるのに、届けた: %v", f.events)
	}
	wantRecorded(t, f.log)
}

// PRES-02: 切れたことを知った時点から、29秒では、数えており、30秒で、数えなくなり、相手に届ける。
func TestPresenceReleased(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	sub := f.connect(t, as(bob))
	f.now = f.now.Add(10 * time.Minute)
	disconnectedAt := f.now
	if at := sub.Disconnected(ctx); !at.Equal(disconnectedAt.Add(30 * time.Second)) {
		t.Fatalf("数えるのをやめる時点が違う: %v(切れたのは %v)", at, disconnectedAt)
	}
	for _, elapsed := range []time.Duration{0, 29 * time.Second, 30*time.Second - time.Nanosecond} {
		f.now = disconnectedAt.Add(elapsed)
		sub.Released(ctx)
		if counted, _ := f.delivery.CountOf(bob); counted != 1 {
			t.Errorf("%v の時点で、数えていない", elapsed)
		}
	}
	wantPresences(t, f, domain.Online)

	f.now = disconnectedAt.Add(30 * time.Second)
	sub.Released(ctx)
	if counted, _ := f.delivery.CountOf(bob); counted != 0 {
		t.Errorf("30秒の時点で、数えている: %d", counted)
	}
	wantPresences(t, f, domain.Online, domain.Offline)
	wantRecorded(t, f.log)
}

// PRES-02、PRES-04: 30秒が過ぎる前に、別の接続が成り立つと、オンラインのままであり、どの時点でも、届けない。
func TestPresenceReconnected(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	first := f.connect(t, as(bob))
	releaseAt := first.Disconnected(ctx)
	f.now = releaseAt.Add(-time.Second)
	second := f.connect(t, as(bob))
	f.now = releaseAt
	first.Released(ctx)
	if counted, _ := f.delivery.CountOf(bob); counted != 1 {
		t.Errorf("数が違う: %d", counted)
	}
	wantPresences(t, f, domain.Online)

	// 残った接続も切れて、30秒が過ぎると、オフラインになる。
	f.now = second.Disconnected(ctx)
	second.Released(ctx)
	wantPresences(t, f, domain.Online, domain.Offline)
}

// PRES-01、AUTH-24、AUTH-26: ログイン状態の期限が、30秒より先に来る場合は、期限の時点で、数えるのをやめる。
// 期限の時点に閉じた接続は、待たずに、数えるのをやめる。
func TestPresenceReleasedAtExpiry(t *testing.T) {
	ctx := context.Background()
	for name, tt := range map[string]struct {
		left time.Duration
		// wait は、切れたことを知った時点から、数えるのをやめる時点まで。
		wait time.Duration
	}{
		"期限が、30秒より先に来る": {left: 10 * time.Second, wait: 10 * time.Second},
		"期限が、ちょうど30秒の後": {left: 30 * time.Second, wait: 30 * time.Second},
		"期限が、30秒より後に来る": {left: 31 * time.Second, wait: 30 * time.Second},
		"期限の時点に、閉じた":    {left: 0, wait: 0},
		"期限を過ぎてから、切れた":  {left: -time.Second, wait: -time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			expiresAt := f.now.Add(time.Hour)
			sub := f.connect(t, as(bob))
			f.now = expiresAt.Add(-tt.left)
			disconnectedAt := f.now
			at := sub.Disconnected(ctx)
			if !at.Equal(disconnectedAt.Add(tt.wait)) {
				t.Fatalf("数えるのをやめる時点が違う: %v の後", at.Sub(disconnectedAt))
			}
			if tt.wait > 0 {
				f.now = at.Add(-time.Nanosecond)
				sub.Released(ctx)
				wantPresences(t, f, domain.Online)
				f.now = at
			}
			sub.Released(ctx)
			wantPresences(t, f, domain.Online, domain.Offline)
		})
	}
}

// PRES-01、AUTH-26: 受け付けの間に、ログイン状態が無効になり、終わらされた登録を、数えない。
func TestPresenceTerminatedBeforeEstablished(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, sub, err := f.subscribe(as(bob), &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	f.delivery.Terminate(sessionOf(bob))
	sub.Established(ctx)
	if at := sub.Disconnected(ctx); !at.Equal(f.now) {
		t.Errorf("数えていない接続で、待たせる: %v", at.Sub(f.now))
	}
	sub.Released(ctx)
	if counted, _ := f.delivery.CountOf(bob); counted != 0 {
		t.Errorf("数えた: %d", counted)
	}
	wantPresences(t, f)
	wantRecorded(t, f.log)
}

// PRES-01: 接続の受け付けに失敗した場合は、待たずに、登録を除く。変化は、起きない。
func TestPresenceNotEstablished(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	_, sub, err := f.subscribe(as(bob), &fakeSink{})
	if err != nil {
		t.Fatal(err)
	}
	if at := sub.Disconnected(ctx); !at.Equal(f.now) {
		t.Errorf("受け付けなかった接続で、待たせる: %v", at.Sub(f.now))
	}
	sub.Released(ctx)
	if len(f.delivery.registrations) != 0 {
		t.Errorf("登録が、残っている: %v", f.delivery.registrations)
	}
	wantPresences(t, f)
}

// PRES-01、PRES-02、PRES-04、AUTH-26: ログアウトした接続は、その時点で、数えなくなり、相手に届ける。切れた後に、待たせず、重ねて
// 届けない。切れた接続が残る間の、同じ端末でのログアウトも、同じである。別の端末でのログアウトでは、切れた接続を、数え続ける。
func TestPresenceLogout(t *testing.T) {
	ctx := context.Background()
	t.Run("切れる前", func(t *testing.T) {
		f := newFixture(t)
		sub := f.connect(t, as(bob))
		f.events = nil
		if err := f.logout(as(bob)); err != nil {
			t.Fatal(err)
		}
		wantEvents(t, f.events, "FindSession", "DeleteSession", "Terminate", "PartnersOf", "Directions", "Deliver")
		wantPresences(t, f, domain.Online, domain.Offline)
		if at := sub.Disconnected(ctx); !at.Equal(f.now) {
			t.Errorf("終わらされた接続で、待たせる: %v", at.Sub(f.now))
		}
		sub.Released(ctx)
		wantPresences(t, f, domain.Online, domain.Offline)
		// プレゼンスの変化を、記録しない(PRES-03)。
		wantRecorded(t, f.log)
	})
	t.Run("切れた接続が残る間", func(t *testing.T) {
		f := newFixture(t)
		sub := f.connect(t, as(bob))
		releaseAt := sub.Disconnected(ctx)
		if err := f.logout(as(bob)); err != nil {
			t.Fatal(err)
		}
		wantPresences(t, f, domain.Online, domain.Offline)
		f.now = releaseAt
		sub.Released(ctx)
		wantPresences(t, f, domain.Online, domain.Offline)
	})
	t.Run("切れた接続が残る間の、別の端末", func(t *testing.T) {
		f := newFixture(t)
		other, _ := f.otherDevice(t, bob)
		sub := f.connect(t, as(bob))
		f.connect(t, other)
		releaseAt := sub.Disconnected(ctx)
		if err := f.logout(other); err != nil {
			t.Fatal(err)
		}
		if counted, _ := f.delivery.CountOf(bob); counted != 1 {
			t.Errorf("数が違う: %d", counted)
		}
		wantPresences(t, f, domain.Online)
		f.now = releaseAt
		sub.Released(ctx)
		wantPresences(t, f, domain.Online, domain.Offline)
	})
	t.Run("数えていない接続", func(t *testing.T) {
		f := newFixture(t)
		if _, _, err := f.subscribe(as(bob), &fakeSink{}); err != nil {
			t.Fatal(err)
		}
		f.events = nil
		if err := f.logout(as(bob)); err != nil {
			t.Fatal(err)
		}
		wantEvents(t, f.events, "FindSession", "DeleteSession", "Terminate")
	})
	// 無効にした後に、要求が中断されても、届ける。
	t.Run("中断された要求", func(t *testing.T) {
		f := newFixture(t)
		f.connect(t, as(bob))
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if err := NewLogout(f.sessions, f.store, f.blocks, f.delivery, f.log, f.clock).Execute(canceled, inport.LogoutInput{Caller: as(bob)}); err != nil {
			t.Fatal(err)
		}
		wantPresences(t, f, domain.Online, domain.Offline)
	})
}

// invalidation は、bob のログイン状態(sessionOf)を、無効にする操作。
type invalidation struct {
	run func(t *testing.T, f *fixture) error
	// keepsOther は、bob の、別の端末のログイン状態(otherDevice)を、無効にしないことを示す。
	keepsOther bool
	// actor は、要求を行った利用者。
	actor domain.UserID
	// recorded は、操作が成功した時に、記録する出来事。
	recorded func(f *fixture) []outport.Event
}

func invalidations() map[string]invalidation {
	login := func(contact string) func(*testing.T, *fixture) error {
		return func(_ *testing.T, f *fixture) error {
			_, err := f.login(as(bob).Token, ptr(contact), ptr(validSecret))
			return err
		}
	}
	loggedIn := func(subject domain.UserID) func(*fixture) []outport.Event {
		return func(f *fixture) []outport.Event {
			return []outport.Event{f.loginEvent(outport.EventLoginSucceeded, bob, subject)}
		}
	}
	return map[string]invalidation{
		"ログアウト": {
			run:        func(_ *testing.T, f *fixture) error { return f.logout(as(bob)) },
			keepsOther: true, actor: bob,
			recorded: func(*fixture) []outport.Event { return nil },
		},
		"同じ端末での、同じ利用者のログイン": {run: login("bob@example.com"), keepsOther: true, actor: bob, recorded: loggedIn(bob)},
		// 変わるのは、以前のログイン状態の利用者(bob)だけである。
		"同じ端末での、別の利用者のログイン": {run: login("alice@example.com"), keepsOther: true, actor: bob, recorded: loggedIn(alice)},
		"再設定の完了": {
			run: func(t *testing.T, f *fixture) error {
				return f.completeReset(ptr(f.addReset(t, bob, 1).Reveal()), ptr(newSecret))
			},
			recorded: func(f *fixture) []outport.Event {
				return []outport.Event{f.completeResetEvent(outport.EventSecretReset, bob)}
			},
		},
		"ほかの端末での、秘密の変更": {
			run: func(t *testing.T, f *fixture) error {
				caller, _ := f.otherDevice(t, bob)
				return f.changeSecret(caller, ptr(validSecret), ptr(newSecret))
			},
			keepsOther: true, actor: bob,
			recorded: func(f *fixture) []outport.Event {
				return []outport.Event{f.changeEvent(outport.EventSecretChanged, bob)}
			},
		},
	}
}

// PRES-01、PRES-04、AUTH-26: ログイン状態が無効になると、その端末の接続を、すべて、その時点で、数えなくなり、相手に、1度だけ届ける。
// 別の端末の接続が残れば、オンラインのままであり、届けない。
func TestPresenceInvalidated(t *testing.T) {
	for name, op := range invalidations() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, as(bob))
			f.connect(t, as(bob))
			f.log.recorded = nil
			if err := op.run(t, f); err != nil {
				t.Fatal(err)
			}
			if counted, _ := f.delivery.CountOf(bob); counted != 0 {
				t.Errorf("数えている: %d", counted)
			}
			wantPresences(t, f, domain.Online, domain.Offline)
			wantRecorded(t, f.log, op.recorded(f)...)
		})
		t.Run(name+"(別の端末の接続が残る)", func(t *testing.T) {
			f := newFixture(t)
			other, _ := f.otherDevice(t, bob)
			f.connect(t, as(bob))
			f.connect(t, other)
			if err := op.run(t, f); err != nil {
				t.Fatal(err)
			}
			if op.keepsOther {
				wantPresences(t, f, domain.Online)
			} else {
				wantPresences(t, f, domain.Online, domain.Offline)
			}
		})
	}
}

// PRES-04、AUTH-26: ログイン状態を無効にする、どの操作でも、ブロックの関係にある相手を、宛先から除く。
func TestPresenceInvalidatedBlocked(t *testing.T) {
	for name, op := range invalidations() {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, as(bob))
			f.blocks.blocks = []fakeBlock{{blocker: alice, blocked: bob}}
			if err := op.run(t, f); err != nil {
				t.Fatal(err)
			}
			changed := f.delivery.presences[1:]
			if len(changed) != 1 || changed[0].item.Presence != domain.Offline {
				t.Fatalf("届けた変化が違う: %+v", changed)
			}
			wantRecipients(t, changed[0].to, carol)
		})
	}
}

// recipientFailures は、宛先を求められない場合のそれぞれ。相手を引けない場合と、ブロックの向きを引けない場合である。
func recipientFailures() map[string]func(f *fixture) {
	return map[string]func(f *fixture){
		"相手":      func(f *fixture) { f.store.partnersErr = errInjected },
		"ブロックの向き": func(f *fixture) { f.blocks.errs["Directions"] = errInjected },
	}
}

// PRES-04、CMN-12: ログイン状態を無効にする操作は、宛先を求められなくても、成功で戻り、届けられなかったことを、1件、記録する。
// 記録から、きっかけになった操作と、変わった後のプレゼンスを、見分けられる値(操作の名前、ログインした利用者など)を、含めない。
func TestPresenceInvalidatedDeliveryFailure(t *testing.T) {
	for name, op := range invalidations() {
		for cause, inject := range recipientFailures() {
			t.Run(name+"("+cause+")", func(t *testing.T) {
				f := newFixture(t)
				f.connect(t, as(bob))
				inject(f)
				f.log.recorded = nil
				if err := op.run(t, f); err != nil {
					t.Fatalf("操作の結果が、変わった: %v", err)
				}
				if counted, _ := f.delivery.CountOf(bob); counted != 0 {
					t.Errorf("数えている: %d", counted)
				}
				wantPresences(t, f, domain.Online)
				failure := outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "deliver_presence", Source: testSource, Actor: op.actor}
				wantRecorded(t, f.log, append([]outport.Event{failure}, op.recorded(f)...)...)
			})
		}
	}
}

// PRES-04、CMN-12: 宛先を求められなかった場合は、届けず、やり直さず、処理の失敗として、1件、記録する。数えることは、変わらない。
// 時刻は、知らせを受けた時点のものであり、エラーの文面に、相手と、変わった後のプレゼンスを、含めない。
func TestPresenceDeliveryFailure(t *testing.T) {
	ctx := context.Background()
	for cause, inject := range recipientFailures() {
		t.Run(cause, func(t *testing.T) {
			f := newFixture(t)
			_, sub, err := f.subscribe(as(bob), &fakeSink{})
			if err != nil {
				t.Fatal(err)
			}
			inject(f)
			event := func() outport.Event {
				return outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "deliver_presence", Source: testSource, Actor: bob}
			}

			f.now = f.now.Add(time.Minute)
			sub.Established(ctx)
			established := event()
			if counted, _ := f.delivery.CountOf(bob); counted != 1 {
				t.Errorf("成り立った接続を、数えていない: %d", counted)
			}
			releaseAt := sub.Disconnected(ctx)
			f.now = releaseAt.Add(time.Millisecond)
			sub.Released(ctx)
			released := event()
			if counted, _ := f.delivery.CountOf(bob); counted != 0 {
				t.Errorf("数えるのを、やめていない: %d", counted)
			}

			wantPresences(t, f)
			wantRecorded(t, f.log, established, released)
			for _, recorded := range f.log.recorded {
				for _, word := range []string{string(alice), string(carol), "オンライン", "オフライン", "nline"} {
					if strings.Contains(recorded.Err.Error(), word) {
						t.Errorf("エラーの文面に、%q がある: %v", word, recorded.Err)
					}
				}
			}
			if f.log.recorded[0].Err.Error() != f.log.recorded[1].Err.Error() {
				t.Errorf("エラーの文面から、変わった後のプレゼンスを、見分けられる: %v、%v", f.log.recorded[0].Err, f.log.recorded[1].Err)
			}
		})
	}
}
