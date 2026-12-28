package secrethash

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

var ctx = context.Background()

func mustHash(t *testing.T, h *Hasher, raw string) domain.StoredSecret {
	t.Helper()
	secret, err := domain.NewSecret(raw)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := h.Hash(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func verify(t *testing.T, h *Hasher, stored domain.StoredSecret, secret string) bool {
	t.Helper()
	match, err := h.Verify(ctx, stored, secret)
	if err != nil {
		t.Fatal(err)
	}
	return match
}

// AUTH-18: 保管する値は、方式、条件、ソルト、計算した値を持ち、秘密を含まない。同じ秘密でも、呼ぶたびに、異なる。
func TestHash(t *testing.T) {
	h := New()
	const raw = "correct horse battery"
	first, second := mustHash(t, h, raw), mustHash(t, h, raw)
	form := regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`)
	if !form.MatchString(first.String()) {
		t.Errorf("保管する値の形が違う: %q", first.String())
	}
	if first == second {
		t.Error("同じ秘密の、2つの値が、一致した")
	}
	if strings.Contains(first.String(), raw) {
		t.Error("保管する値が、秘密を含む")
	}
	if !verify(t, h, first, raw) || !verify(t, h, second, raw) {
		t.Error("正しい秘密が、一致しない")
	}
}

// AUTH-07: 秘密を、切り詰めず、揃えずに、照合する。
func TestVerifyUsesWholeSecret(t *testing.T) {
	h := New()
	base := strings.Repeat("あ", 127) // 128文字で、384バイトになる
	stored := mustHash(t, h, base+"い")
	if !verify(t, h, stored, base+"い") {
		t.Error("正しい秘密が、一致しない")
	}
	for name, secret := range map[string]string{
		"末尾の1文字が違う": base + "う",
		"末尾の1文字がない": base,
		"後に空白がある":   base + "い ",
		"空":         "",
	} {
		if verify(t, h, stored, secret) {
			t.Errorf("%sの秘密が、一致した", name)
		}
	}
	// 見た目が同じでも、符号位置の並びが異なる秘密は、別の秘密である。
	composed := mustHash(t, h, strings.Repeat("a", 14)+"\u00e9")
	if verify(t, h, composed, strings.Repeat("a", 14)+"e\u0301") {
		t.Error("符号位置の並びが異なる秘密が、一致した")
	}
}

// AUTH-22: 保管した値がない場合も、計算を行って、一致しないと返す。どの秘密でも、一致しない。
func TestVerifyWithoutStoredSecret(t *testing.T) {
	h := New()
	for _, secret := range []string{"", "correct horse battery"} {
		if verify(t, h, domain.StoredSecret{}, secret) {
			t.Error("保管した値がないのに、一致した")
		}
	}
	// 計算を行うことは、空きがない間に、待つことで確かめる。
	waitsForSlot(t, h, func(ctx context.Context) error {
		_, err := h.Verify(ctx, domain.StoredSecret{}, "correct horse battery")
		return err
	})
}

// 照合は、保管した値が持つ条件で行う。条件を、後で変えても、既にある値を、照合できるようにするためである。
func TestVerifyUsesStoredParameters(t *testing.T) {
	v := hashed{memory: 64, time: 3, threads: 2, salt: []byte("another-salt")}
	v.key = argon2.IDKey([]byte("secret"), v.salt, v.time, v.memory, v.threads, 24)
	stored := domain.RestoreStoredSecret(v.encode())
	h := New()
	if !verify(t, h, stored, "secret") {
		t.Error("別の条件で計算した値が、一致しない")
	}
	if verify(t, h, stored, "secreT") {
		t.Error("異なる秘密が、一致した")
	}
}

// 読めない値は、一致しないとせずに、エラーにする(処理の失敗になる)。文面に、値を含めない(CMN-04)。
func TestVerifyUnreadableStoredSecret(t *testing.T) {
	const salt, key = "c2FsdHNhbHQ", "a2V5a2V5a2V5"
	valid := "$argon2id$v=19$m=64,t=1,p=1$" + salt + "$" + key
	h := New()
	if _, err := h.Verify(ctx, domain.RestoreStoredSecret(valid), "secret"); err != nil {
		t.Fatalf("読める値を、読めなかった: %v", err)
	}
	for _, stored := range []string{
		"plain",
		"$argon2i$v=19$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=16$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1$" + salt + "$" + key,
		"$argon2id$v=19$t=1,m=64,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=0,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=0$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=256$" + salt + "$" + key,
		"$argon2id$v=19$m=-1,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$" + salt + "$",
		"$argon2id$v=19$m=64,t=1,p=1$" + salt + "$!!!!",
		valid + "$",
		valid + "=",
	} {
		match, err := h.Verify(ctx, domain.RestoreStoredSecret(stored), "secret")
		if !errors.Is(err, errStoredUnreadable) || match {
			t.Errorf("%q: 結果が違う: %v %v", stored, match, err)
			continue
		}
		if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "plain") {
			t.Errorf("エラーの文面が、値を含む: %q", err.Error())
		}
	}
}

// 同時に行う計算の数に、上限がある。計算と、照合の、どちらも待つ。
func TestConcurrentComputationsAreLimited(t *testing.T) {
	h := New()
	if cap(h.slots) != 4 {
		t.Errorf("上限が違う: %d", cap(h.slots))
	}
	stored := mustHash(t, h, "correct horse battery")
	waitsForSlot(t, h, func(ctx context.Context) error {
		_, err := h.Hash(ctx, domain.Secret{})
		return err
	})
	waitsForSlot(t, h, func(ctx context.Context) error {
		_, err := h.Verify(ctx, stored, "correct horse battery")
		return err
	})
	if len(h.slots) != 0 {
		t.Errorf("計算の後に、空きが戻っていない: %d", len(h.slots))
	}
}

// waitsForSlot は、compute が、空きがない間は待ち、空けば進み、待つ間に ctx が終われば、エラーになることを確かめる。
func waitsForSlot(t *testing.T, h *Hasher, compute func(ctx context.Context) error) {
	t.Helper()
	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := compute(canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("待つ間に終わった場合の、エラーが違う: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- compute(ctx) }()
	select {
	case err := <-done:
		t.Errorf("空きがないのに、進んだ: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	<-h.slots
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("空いた後に、進まない")
	}
	for range cap(h.slots) - 1 {
		<-h.slots
	}
}
