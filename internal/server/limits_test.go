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

// Spreading wrong PINs over many phones must still hit a shared ceiling:
// once the total failures in the window reach the cap, every phone waits one
// cooldown and then the count starts again.
func TestPINGlobalBudgetStopsDistributedGuesses(t *testing.T) {
	attempts := newPINAttempts()
	for phone := 0; phone < maxGlobalPINFailures/4; phone++ {
		key := fmt.Sprintf("phone:%d", phone)
		for try := 0; try < 4; try++ {
			blocked, _, _ := attempts.fail(key)
			if blocked {
				if phone < maxGlobalPINFailures/4-1 {
					t.Fatalf("phone %d blocked early on try %d", phone, try)
				}
				break
			}
		}
	}
	blocked, left, retry := attempts.status("phone:fresh")
	if !blocked || left != 0 || retry <= 0 {
		t.Fatalf("fresh phone after the cap: blocked=%v left=%d retry=%v", blocked, left, retry)
	}
	if blocked, _, _ := attempts.fail("phone:fresh"); !blocked {
		t.Fatal("a wrong PIN during the global cooldown was accepted")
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
