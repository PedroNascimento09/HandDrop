package session

import (
	"testing"
	"time"
)

// The sliding TTL alone lets a session that is polled forever live forever.
// The absolute deadline is the answer, and it must bind the token, the
// keepalive and the reported expiry together.
func TestAbsoluteLifetimeEndsATokenThatIsStillInUse(t *testing.T) {
	s := New("PC", time.Hour)
	token := s.Token()
	if !s.Authorize(token, "") {
		t.Fatal("a fresh token must authorize")
	}

	s.mu.Lock()
	s.started = time.Now().Add(-maxLifetime - time.Minute)
	s.mu.Unlock()

	if s.Authorize(token, "") {
		t.Fatal("a token past the absolute lifetime must not authorize")
	}
	if s.KeepAlive() {
		t.Fatal("KeepAlive must refuse a token past the absolute lifetime")
	}
	if !s.Expired() {
		t.Fatal("Expired must honour the absolute lifetime")
	}
	if until := time.Until(s.ExpiresAt()); until > 0 {
		t.Fatalf("ExpiresAt is %v in the future", until)
	}
}

// A rotation starts a new life: a session rotated after the old deadline must
// be usable again.
func TestRotateStartsAFreshAbsoluteLifetime(t *testing.T) {
	s := New("PC", time.Hour)
	s.mu.Lock()
	s.started = time.Now().Add(-maxLifetime - time.Minute)
	s.mu.Unlock()

	token := s.RotateToken()
	if !s.Authorize(token, "") {
		t.Fatal("a rotated token must authorize")
	}
	if s.Expired() {
		t.Fatal("a rotated session must not be expired")
	}
}
