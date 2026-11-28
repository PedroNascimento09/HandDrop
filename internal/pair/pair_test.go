package pair

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// tempDir is a t.TempDir that tolerates Windows still indexing the file
// for a moment after the test closes it. The cleanup retries instead of
// failing the test on "The directory is not empty".
func tempDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "fotoshare-pair-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() {
		for attempt := 0; attempt < 20; attempt++ {
			if err := os.RemoveAll(dir); err == nil {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Logf("could not remove %s: %v", dir, err)
		}
	})
	return dir
}

func newTestStore(t *testing.T, ttl time.Duration) (*Store, string) {
	t.Helper()
	path := filepath.Join(tempDir(t), "paired.json")
	store, err := New(path, ttl)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store, path
}

func TestIssueAndValid(t *testing.T) {
	store, _ := newTestStore(t, 30*24*time.Hour)

	token, device, err := store.Issue("iPhone")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if token == "" || device.ID == "" {
		t.Fatal("issue returned an empty token or id")
	}
	if device.Hash != "" {
		t.Fatal("the public device must not carry the hash")
	}
	if device.Label != "iPhone" {
		t.Fatalf("label = %q", device.Label)
	}

	got, ok := store.Valid(token)
	if !ok {
		t.Fatal("the fresh token was not valid")
	}
	if got.ID != device.ID || got.Label != "iPhone" {
		t.Fatalf("valid returned %+v", got)
	}
	if got.Hash != "" {
		t.Fatal("Valid must not expose the token hash")
	}
	if _, ok := store.Valid(token + "x"); ok {
		t.Fatal("a tampered token was accepted")
	}
	if store.Count() != 1 {
		t.Fatalf("count = %d", store.Count())
	}
}

func TestSlidingExpiry(t *testing.T) {
	store, _ := newTestStore(t, time.Hour)
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	token, _, err := store.Issue("Android")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	// Still inside the window, and used again: the deadline moves forward.
	now = now.Add(50 * time.Minute)
	if _, ok := store.Valid(token); !ok {
		t.Fatal("token expired too early")
	}

	now = now.Add(50 * time.Minute)
	if _, ok := store.Valid(token); !ok {
		t.Fatal("the sliding expiry did not move")
	}

	now = now.Add(2 * time.Hour)
	if _, ok := store.Valid(token); ok {
		t.Fatal("an unused token outlived its expiry")
	}
	if store.Count() != 0 {
		t.Fatalf("expired device still counted: %d", store.Count())
	}
}

func TestPersistenceAndRevoke(t *testing.T) {
	store, path := newTestStore(t, 24*time.Hour)

	token, device, err := store.Issue("João's phone")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	reopened, err := New(path, 24*time.Hour)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if _, ok := reopened.Valid(token); !ok {
		t.Fatal("a saved phone did not survive a restart")
	}

	if !reopened.Revoke(device.ID) {
		t.Fatal("revoke did not find the device")
	}
	if _, ok := reopened.Valid(token); ok {
		t.Fatal("a revoked token is still valid")
	}

	again, err := New(path, 24*time.Hour)
	if err != nil {
		t.Fatalf("reopen after revoke: %v", err)
	}
	if again.Count() != 0 {
		t.Fatalf("revocation was not saved: %d", again.Count())
	}
}

func TestRevokeToken(t *testing.T) {
	store, _ := newTestStore(t, time.Hour)

	token, _, err := store.Issue("Phone")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !store.RevokeToken(token) {
		t.Fatal("RevokeToken did not find the cookie")
	}
	if _, ok := store.Valid(token); ok {
		t.Fatal("the cookie survived RevokeToken")
	}
}

func TestCapEvictsOldest(t *testing.T) {
	store, _ := newTestStore(t, time.Hour)
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	tokens := make([]string, 0, maxDevices+1)
	for i := 0; i < maxDevices+1; i++ {
		token, _, err := store.Issue("Phone")
		if err != nil {
			t.Fatalf("issue %d: %v", i, err)
		}
		tokens = append(tokens, token)
		now = now.Add(time.Second)
	}

	if store.Count() != maxDevices {
		t.Fatalf("count = %d, want %d", store.Count(), maxDevices)
	}
	if _, ok := store.Valid(tokens[0]); ok {
		t.Fatal("the oldest phone was not evicted")
	}
	if _, ok := store.Valid(tokens[len(tokens)-1]); !ok {
		t.Fatal("the newest phone was evicted")
	}
}

func TestCleanLabel(t *testing.T) {
	cases := map[string]string{
		"":            "Phone",
		"  iPhone  ":  "iPhone",
		"João\nphone": "João phone",
		"\x00\x01":    "Phone",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	for input, want := range cases {
		if got := cleanLabel(input); got != want {
			t.Errorf("cleanLabel(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMalformedFileIsUsable(t *testing.T) {
	path := filepath.Join(tempDir(t), "paired.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := New(path, time.Hour)
	if err == nil {
		t.Fatal("expected the read error")
	}
	if store == nil || store.Count() != 0 {
		t.Fatal("a malformed file should leave an empty, usable store")
	}
	if _, _, err := store.Issue("Phone"); err != nil {
		t.Fatalf("issue after malformed file: %v", err)
	}
}
