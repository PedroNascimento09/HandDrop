package session

import (
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/pinauth"
)

// Authorize compares with a constant-time helper that answers "equal" for two
// empty strings. The only thing that keeps an empty request from unlocking the
// session is the `token != ""` guard, so this test holds that guard in place.
func TestEmptyCredentialsNeverAuthorize(t *testing.T) {
	s := New("PC", time.Hour)

	if s.Authorize("", "") {
		t.Fatal("a session authorized a request that carried neither token nor PIN")
	}
	if s.Authorize(" ", " ") {
		t.Fatal("a session authorized blank credentials")
	}
	if s.Authorize(s.Token(), "") != true {
		t.Fatal("the real token stopped working")
	}
	if s.Authorize("", s.Pin()) != true {
		t.Fatal("the real PIN stopped working")
	}
}

// SetPin is what Settings calls after the owner types a new PIN. If the old
// persisted hash survives, the PIN the owner just replaced still opens the
// session — the exact failure that makes "change your PIN" untrustworthy.
func TestSetPinForgetsThePersistedHash(t *testing.T) {
	salt, hash, err := pinauth.Hash("123456")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	s := New("PC", time.Hour)
	s.SetPinHash(salt, hash)
	if !s.Authorize("", "123456") {
		t.Fatal("the persisted PIN did not work before the change")
	}

	s.SetPin("654321")
	if s.Authorize("", "123456") {
		t.Fatal("the replaced PIN still opens the session")
	}
	if !s.Authorize("", "654321") {
		t.Fatal("the new PIN does not open the session")
	}
}

// A reset mints a new token but must not silently replace the PIN the owner
// chose: the PIN is never displayed again, so a replacement would lock the
// owner out of their own setting.
func TestRotateTokenKeepsTheAccessPin(t *testing.T) {
	s := New("PC", time.Hour)
	s.SetPin("135790")
	before := s.Token()

	after := s.RotateToken()
	if after == before {
		t.Fatal("RotateToken handed back the same token")
	}
	if s.Token() != after {
		t.Fatal("RotateToken did not store the token it returned")
	}
	if s.Authorize(before, "") {
		t.Fatal("the previous token still opens the session")
	}
	if !s.Authorize("", "135790") {
		t.Fatal("RotateToken replaced the Access PIN")
	}
}

// Rotate is the full reset: new token, new PIN, empty lists. RotateToken is
// deliberately weaker, so the two must not drift into each other.
func TestRotateReplacesThePinAndClearsBothLists(t *testing.T) {
	s := New("PC", time.Hour)
	s.SetPin("135790")
	s.AddShared(File{ID: "a"})
	s.AddReceived(File{ID: "b"})

	token, pin := s.Rotate()
	if token != s.Token() || pin != s.Pin() {
		t.Fatal("Rotate returned values it did not store")
	}
	if pin == "135790" {
		t.Fatal("Rotate kept the PIN the owner chose")
	}
	if len(s.Shared()) != 0 || len(s.Received()) != 0 {
		t.Fatal("Rotate kept file history")
	}
	if s.Authorize("", "135790") {
		t.Fatal("the pre-reset PIN still opens the session")
	}
}

// The history lists are what /api/state serialises on every poll. They are
// capped so a long session cannot turn that into an unbounded walk.
func TestSharedHistoryIsBoundedAndKeepsTheNewest(t *testing.T) {
	s := New("PC", time.Hour)
	files := make([]File, maxHistory+120)
	for i := range files {
		files[i] = File{ID: string(rune('a'+i%26)) + time.Duration(i).String()}
	}
	s.AddShared(files...)

	got := s.Shared()
	if len(got) != maxHistory {
		t.Fatalf("shared history kept %d files, want %d", len(got), maxHistory)
	}
	if got[len(got)-1].ID != files[len(files)-1].ID {
		t.Fatal("the newest shared file was dropped")
	}
	if got[0].ID != files[len(files)-maxHistory].ID {
		t.Fatal("the cap did not drop from the oldest end")
	}
}

// Callers read the lists to render them. A slice that aliases the session's
// own storage would let a reader corrupt it, and a concurrent Add would then
// race with that reader.
func TestListsAreCopiesOfTheSessionsStorage(t *testing.T) {
	s := New("PC", time.Hour)
	s.AddShared(File{ID: "keep"})
	s.AddReceived(File{ID: "keep"})

	shared := s.Shared()
	shared[0].ID = "changed"
	if s.Shared()[0].ID != "keep" {
		t.Fatal("Shared handed out the session's own slice")
	}

	received := s.Received()
	received[0].ID = "changed"
	if s.Received()[0].ID != "keep" {
		t.Fatal("Received handed out the session's own slice")
	}
}

// ClearReceived forgets the arrivals strip without touching the files on disk
// or the shared list the phone is still downloading from.
func TestClearReceivedKeepsTheSharedList(t *testing.T) {
	s := New("PC", time.Hour)
	s.AddShared(File{ID: "shared"})
	s.AddReceived(File{ID: "arrived"})

	s.ClearReceived()
	if len(s.Received()) != 0 {
		t.Fatal("ClearReceived kept the arrivals")
	}
	if len(s.Shared()) != 1 {
		t.Fatal("ClearReceived touched the shared list")
	}
}

func TestExpiresAtIsCreatedPlusTTL(t *testing.T) {
	s := New("PC", 90*time.Minute)
	created := s.ExpiresAt().Add(-90 * time.Minute)
	if drift := time.Since(created); drift < 0 || drift > time.Second {
		t.Fatalf("ExpiresAt is %v away from the session's creation", drift)
	}
	if s.Expired() {
		t.Fatal("a fresh session reports itself expired")
	}
}
