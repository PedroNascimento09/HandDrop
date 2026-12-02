package server

import (
	"fmt"
	"testing"
	"time"
)

func TestPINPruneDropsStaleAttempts(t *testing.T) {
	attempts := newPINAttempts()
	now := time.Now()
	for i := 0; i < 600; i++ {
		attempts.attempts[fmt.Sprintf("stale-%d", i)] = &pinAttempt{
			last: now.Add(-3 * pinBlockDuration),
		}
	}

	attempts.pruneLocked(now)

	if len(attempts.attempts) != 0 {
		t.Fatalf("%d stale attempts survived the prune", len(attempts.attempts))
	}
}

func TestPINPruneKeepsFreshAttemptsUnderTheCap(t *testing.T) {
	attempts := newPINAttempts()
	now := time.Now()
	for i := 0; i < 800; i++ {
		attempts.attempts[fmt.Sprintf("phone-%d", i)] = &pinAttempt{last: now}
	}

	attempts.pruneLocked(now)

	// A busy network with 800 phones is still inside the hard cap, so a
	// fresh cooldown must not be forgotten.
	if len(attempts.attempts) != 800 {
		t.Fatalf("%d fresh attempts left, want 800", len(attempts.attempts))
	}
}

func TestPINPruneTrimsTheOldestEntryAboveTheHardCap(t *testing.T) {
	attempts := newPINAttempts()
	now := time.Now()
	const oldest = "phone-0"
	for i := 0; i < 1500; i++ {
		// Every entry stays inside the stale window, so only the hard cap
		// can decide which one goes: the least recent.
		attempts.attempts[fmt.Sprintf("phone-%d", i)] = &pinAttempt{
			last: now.Add(-time.Duration(1500-i) * 100 * time.Millisecond),
		}
	}

	attempts.pruneLocked(now)

	if _, exists := attempts.attempts[oldest]; exists {
		t.Fatal("the least recent attempt survived the hard cap")
	}
	if len(attempts.attempts) != 1499 {
		t.Fatalf("%d attempts left, want 1499", len(attempts.attempts))
	}
}
