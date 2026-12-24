// Rate limits for PIN guesses.

package server

import (
	"sync"
	"time"
)

// pinAttempts is the one and only PIN budget. Every door that accepts a PIN —
// /api/pin and /api/security/pin as well as each QR code — spends from the
// same per-phone allowance with the same cooldown, so "five wrong tries"
// means the same thing wherever the person taps. It is deliberately separate
// from the code stores: five wrong PINs block that phone for a short cooldown,
// while every other phone and the owner's PIN remain untouched.
const (
	maxPINAttempts   = 5
	pinBlockDuration = 2 * time.Minute
	// maxGlobalPINFailures caps wrong PINs across every phone in one window.
	// A six-digit PIN has a million values; without a shared ceiling an
	// attacker with many addresses could spread guesses across identities
	// and never meet the per-phone limit. Reaching the ceiling pauses every
	// PIN door for one cooldown, then the count starts again.
	maxGlobalPINFailures = 40
	pinGlobalWindow      = 10 * time.Minute
)

type pinAttempts struct {
	mu          sync.Mutex
	attempts    map[string]*pinAttempt
	globalFails []time.Time
	globalUntil time.Time
}

type pinAttempt struct {
	failures     int
	blockedUntil time.Time
	last         time.Time
}

func newPINAttempts() *pinAttempts {
	return &pinAttempts{attempts: make(map[string]*pinAttempt)}
}

// status reports whether this phone is in a cooldown and how many tries it
// has left. It does not consume a try.
func (p *pinAttempts) status(key string) (blocked bool, left int, retryAfter time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	p.pruneLocked(now)
	if now.Before(p.globalUntil) {
		return true, 0, p.globalUntil.Sub(now)
	}
	entry, ok := p.attempts[key]
	if !ok {
		return false, maxPINAttempts, 0
	}
	entry.last = now
	if now.Before(entry.blockedUntil) {
		return true, 0, entry.blockedUntil.Sub(now)
	}
	if !entry.blockedUntil.IsZero() {
		entry.blockedUntil = time.Time{}
		entry.failures = 0
	}
	left = maxPINAttempts - entry.failures
	if left < 0 {
		left = 0
	}
	return false, left, 0
}

// fail records one wrong PIN. The fifth wrong try puts this phone into a
// short cooldown; it never changes the code or the PIN itself.
func (p *pinAttempts) fail(key string) (blocked bool, left int, retryAfter time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	p.pruneLocked(now)
	if now.Before(p.globalUntil) {
		return true, 0, p.globalUntil.Sub(now)
	}
	entry, ok := p.attempts[key]
	if !ok {
		entry = &pinAttempt{last: now}
		p.attempts[key] = entry
	}
	entry.last = now
	if now.Before(entry.blockedUntil) {
		return true, 0, entry.blockedUntil.Sub(now)
	}
	entry.failures++
	// Every wrong PIN also counts against the shared ceiling, so spreading
	// guesses over many phones cannot go on forever.
	p.globalFails = append(p.globalFails, now)
	cutoff := now.Add(-pinGlobalWindow)
	kept := p.globalFails[:0]
	for _, at := range p.globalFails {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	p.globalFails = kept
	if len(p.globalFails) >= maxGlobalPINFailures {
		p.globalFails = p.globalFails[:0]
		p.globalUntil = now.Add(pinBlockDuration)
		return true, 0, pinBlockDuration
	}
	if entry.failures >= maxPINAttempts {
		entry.failures = 0
		entry.blockedUntil = now.Add(pinBlockDuration)
		// The fifth wrong try is itself the lockout: it returns a cooldown and
		// zero tries left, so nobody has to guess whether "no tries left"
		// still leaves one more request. Both the code gates and the PIN doors
		// answer through this one function, which is the point of the budget
		// being single.
		return true, 0, pinBlockDuration
	}
	return false, maxPINAttempts - entry.failures, 0
}

func (p *pinAttempts) reset(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.attempts, key)
}

func (p *pinAttempts) pruneLocked(now time.Time) {
	if len(p.attempts) <= 512 {
		return
	}
	for key, entry := range p.attempts {
		if now.Sub(entry.last) > 2*pinBlockDuration {
			delete(p.attempts, key)
		}
	}
	if len(p.attempts) <= 1024 {
		return
	}
	var oldestKey string
	var oldest time.Time
	for key, entry := range p.attempts {
		if oldestKey == "" || entry.last.Before(oldest) {
			oldestKey = key
			oldest = entry.last
		}
	}
	if oldestKey != "" {
		delete(p.attempts, oldestKey)
	}
}
