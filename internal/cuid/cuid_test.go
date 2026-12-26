package cuid

import "testing"

func TestNewShape(t *testing.T) {
	for range 1000 {
		s := New()
		if !Valid(s) {
			t.Fatalf("invalid id %q", s)
		}
	}
}

func TestNoCollisions(t *testing.T) {
	n := 200_000
	if testing.Short() {
		n = 20_000
	}
	seen := make(map[string]struct{}, n)
	for range n {
		s := New()
		if _, dup := seen[s]; dup {
			t.Fatalf("collision after %d ids: %s", len(seen), s)
		}
		seen[s] = struct{}{}
	}
}

func TestValid(t *testing.T) {
	for _, s := range []string{"", "1abcdefghijklmnopqrstuvw", "abc", "Abcdefghijklmnopqrstuvwx", "abcdefghijklmnopqrstuv-x", "abcdefghijklmnopqrstuvwxy"} {
		if Valid(s) {
			t.Fatalf("%q should be invalid", s)
		}
	}
	if !Valid("abcdefghijklmnopqrstu123") {
		t.Fatal("valid id rejected")
	}
}
