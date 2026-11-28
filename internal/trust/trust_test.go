package trust

import (
	"testing"
	"time"
)

func TestIssuedDeviceIsValid(t *testing.T) {
	store := New(30 * 24 * time.Hour)

	id := store.Issue("session-token")
	if id == "" {
		t.Fatal("empty device id")
	}
	if len(id) < 40 {
		t.Fatalf("device id looks weak: %d characters", len(id))
	}
	if !store.Valid(id, "session-token") {
		t.Fatal("issued device should be valid")
	}
}

func TestDeviceIsBoundToSessionToken(t *testing.T) {
	store := New(30 * 24 * time.Hour)
	id := store.Issue("first-session")

	if store.Valid(id, "second-session") {
		t.Fatal("device accepted a different session token")
	}
	if !store.Valid(id, "first-session") {
		t.Fatal("device rejected its own session token")
	}
}

func TestExpiredDeviceIsRejected(t *testing.T) {
	store := New(40 * time.Millisecond)
	id := store.Issue("session")

	time.Sleep(70 * time.Millisecond)

	if store.Valid(id, "session") {
		t.Fatal("expired device accepted")
	}
	if store.Count() != 0 {
		t.Fatalf("expired devices were not purged: %d", store.Count())
	}
}

func TestRevokeAndClear(t *testing.T) {
	store := New(time.Hour)

	first := store.Issue("session")
	second := store.Issue("session")

	store.Revoke(first)
	if store.Valid(first, "session") {
		t.Fatal("revoked device still valid")
	}
	if !store.Valid(second, "session") {
		t.Fatal("revoking one device killed another")
	}

	store.Clear()
	if store.Valid(second, "session") {
		t.Fatal("clear did not remove devices")
	}
	if store.Count() != 0 {
		t.Fatalf("expected zero devices, got %d", store.Count())
	}
}

func TestEmptyAndUnknownIdentifiersAreRejected(t *testing.T) {
	store := New(time.Hour)

	if store.Valid("", "session") {
		t.Fatal("empty id accepted")
	}
	if store.Valid("does-not-exist", "session") {
		t.Fatal("unknown id accepted")
	}
}

func TestDefaultTTLIsThirtyDays(t *testing.T) {
	store := New(0)
	if store.TTL() != 30*24*time.Hour {
		t.Fatalf("unexpected default ttl: %s", store.TTL())
	}
}
