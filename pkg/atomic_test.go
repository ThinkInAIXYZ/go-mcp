package pkg

import "testing"

func TestAtomicString_CompareAndSwap(t *testing.T) {
	s := NewAtomicString()
	s.Store("session-2")

	// An expired session-1 must not clear session-2.
	if s.CompareAndSwap("session-1", "") {
		t.Fatal("CompareAndSwap with a stale old value reported a swap")
	}
	if got := s.Load(); got != "session-2" {
		t.Fatalf("Load() = %q, want %q", got, "session-2")
	}

	if !s.CompareAndSwap("session-2", "") {
		t.Fatal("CompareAndSwap with the current value did not swap")
	}
	if got := s.Load(); got != "" {
		t.Fatalf("Load() = %q, want empty", got)
	}
}
