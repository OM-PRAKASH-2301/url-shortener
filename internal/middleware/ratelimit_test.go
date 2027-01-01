package middleware

import (
	"testing"
	"time"
)

func TestMemoryLimiter_BurstThenDeny(t *testing.T) {
	l := NewMemoryLimiter(1, 3)

	want := []bool{true, true, true, false}
	for i, expected := range want {
		if got := l.Allow("1.2.3.4"); got != expected {
			t.Errorf("call %d: Allow = %v, want %v", i+1, got, expected)
		}
	}
}

func TestMemoryLimiter_PerKeyIsolation(t *testing.T) {
	l := NewMemoryLimiter(1, 2)

	// Drain "a" until it is denied.
	for l.Allow("a") {
	}

	if !l.Allow("b") {
		t.Errorf(`Allow("b") = false, want true — "b" must have its own fresh bucket`)
	}
}

func TestMemoryLimiter_RefillsOverTime(t *testing.T) {
	l := NewMemoryLimiter(100, 1)

	if !l.Allow("x") {
		t.Fatalf("first Allow = false, want true (bucket seeded at capacity-1)")
	}
	if l.Allow("x") {
		t.Fatalf("immediate second Allow = true, want false (no tokens yet)")
	}

	time.Sleep(20 * time.Millisecond)

	if !l.Allow("x") {
		t.Errorf("Allow after refill = false, want true")
	}
}
