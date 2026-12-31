package domain

import (
	"errors"
	"testing"
)

// 自分自身は、相手にできない(CNV-03、MSG-11)。
func TestNewPairRejectsSelf(t *testing.T) {
	if _, err := NewPair("alice", "alice"); !errors.Is(err, ErrSelfPair) {
		t.Fatalf("エラーが違う: %v", err)
	}
	// 利用者の識別子は、検証しない。空どうしも、自分自身である。
	if _, err := NewPair("", ""); !errors.Is(err, ErrSelfPair) {
		t.Fatalf("エラーが違う: %v", err)
	}
}

// 同じ2人からは、どちらを先に渡しても、同じ値になる(CNV-05)。
func TestNewPairIsUnordered(t *testing.T) {
	ab, err := NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	ba, err := NewPair("bob", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if ab != ba {
		t.Fatalf("渡す順で、値が変わる")
	}
	if ab.Low() != "alice" || ab.High() != "bob" {
		t.Fatalf("並べ直した順が違う: %q, %q", ab.Low(), ab.High())
	}
}

// 参加者であるかを返す(CNV-06 の認可が、これを呼ぶ)。
func TestPairIncludes(t *testing.T) {
	pair, err := NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	for user, want := range map[UserID]bool{"alice": true, "bob": true, "carol": false, "": false} {
		if got := pair.Includes(user); got != want {
			t.Errorf("Includes(%q) = %v, want %v", user, got, want)
		}
	}
}

// 2人のうち、もう一方を返す(CNV-08 の、相手)。
func TestPairOther(t *testing.T) {
	pair, err := NewPair("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	for user, want := range map[UserID]UserID{"alice": "bob", "bob": "alice"} {
		if got := pair.Other(user); got != want {
			t.Errorf("Other(%q) = %q, want %q", user, got, want)
		}
	}
}

// 再現は、検証と、並べ直しを、やり直さない。
func TestRestorePair(t *testing.T) {
	pair, err := NewPair("bob", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if got := RestorePair(pair.Low(), pair.High()); got != pair {
		t.Fatalf("再現した値が、元と違う")
	}
}
