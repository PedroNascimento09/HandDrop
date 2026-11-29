package drops

import (
	"testing"
	"time"
)

func file(name string) File {
	return File{ID: name, Name: name, Path: "/tmp/" + name, Type: "image/png", Size: 10}
}

func TestAddAndGet(t *testing.T) {
	store := New(time.Minute)

	drop := store.Add("abc", []File{file("print.png")})
	if drop.ID != "abc" || len(drop.Files) != 1 {
		t.Fatalf("unexpected drop: %+v", drop)
	}
	if store.Len() != 1 {
		t.Fatalf("expected one drop, got %d", store.Len())
	}

	got, ok := store.Get("abc")
	if !ok || got.Files[0].Name != "print.png" {
		t.Fatalf("drop not found: %+v ok=%v", got, ok)
	}
	if _, ok := store.Get("missing"); ok {
		t.Fatal("unknown id must not resolve")
	}
}

func TestExpiryRemovesTheDrop(t *testing.T) {
	store := New(30 * time.Millisecond)
	store.Add("abc", []File{file("print.png")})

	time.Sleep(60 * time.Millisecond)

	if _, ok := store.Get("abc"); ok {
		t.Fatal("expired drop still resolves")
	}
	if store.Len() != 0 {
		t.Fatalf("expired drop was not swept: %d", store.Len())
	}
}

func TestExpiredReturnsFilesForCleanup(t *testing.T) {
	store := New(20 * time.Millisecond)
	store.Add("abc", []File{file("print.png")})

	time.Sleep(50 * time.Millisecond)

	gone := store.Expired()
	if len(gone) != 1 || gone[0].ID != "abc" {
		t.Fatalf("expected the expired drop, got %+v", gone)
	}
	if again := store.Expired(); len(again) != 0 {
		t.Fatalf("drop returned twice: %+v", again)
	}
}

func TestPinnedDropSurvivesExpiryUntilRelease(t *testing.T) {
	store := New(20 * time.Millisecond)
	store.Add("abc", []File{file("print.png")})
	if _, ok := store.Retain("abc"); !ok {
		t.Fatal("retain failed")
	}

	time.Sleep(50 * time.Millisecond)
	if gone := store.Expired(); len(gone) != 0 {
		t.Fatalf("a pinned drop must not be swept: %+v", gone)
	}
	store.Release("abc")
	if gone := store.Expired(); len(gone) != 1 {
		t.Fatalf("released drop was not swept: %+v", gone)
	}
}

func TestClaimKeepsTheLinkAlive(t *testing.T) {
	store := New(time.Minute)
	store.Add("abc", []File{file("print.png")})

	claimed, ok := store.Claim("abc")
	if !ok || claimed.Claims != 1 {
		t.Fatalf("claim failed: %+v ok=%v", claimed, ok)
	}

	again, ok := store.Get("abc")
	if !ok {
		t.Fatal("claiming must not kill the link")
	}
	if again.Claims != 1 {
		t.Fatalf("claim was not recorded: %+v", again)
	}
}

func TestMarkDoneIsAnIdempotentDeliveryAcknowledgement(t *testing.T) {
	store := New(time.Minute)
	store.Add("abc", []File{file("print.png")})
	store.Claim("abc")

	done, ok := store.MarkDone("abc")
	if !ok || !done.Done || done.Claims != 1 {
		t.Fatalf("mark done failed: %+v ok=%v", done, ok)
	}
	again, ok := store.MarkDone("abc")
	if !ok || !again.Done {
		t.Fatalf("a repeated acknowledgement must stay done: %+v ok=%v", again, ok)
	}
	if _, ok := store.MarkDone("missing"); ok {
		t.Fatal("a missing drop must not be acknowledged")
	}
}

func TestSentBytesNeverMoveBackwards(t *testing.T) {
	store := New(time.Minute)
	store.Add("abc", []File{file("print.png")})

	store.RecordSent("abc", 0, 64)
	store.RecordSent("abc", 0, 32)
	store.RecordSent("abc", 0, 10)
	drop, ok := store.Get("abc")
	if !ok || drop.SentBytes() != 64 || drop.TotalBytes() != 10 {
		t.Fatalf("progress = %d/%d, ok=%v", drop.SentBytes(), drop.TotalBytes(), ok)
	}
	if drop.Sent[0] != 64 {
		t.Fatalf("progress moved backwards: %#v", drop.Sent)
	}
}

func TestRemoveReturnsTheDropOnce(t *testing.T) {
	store := New(time.Minute)
	store.Add("abc", []File{file("print.png")})

	removed, ok := store.Remove("abc")
	if !ok || removed.ID != "abc" {
		t.Fatalf("remove failed: %+v ok=%v", removed, ok)
	}
	if _, ok := store.Remove("abc"); ok {
		t.Fatal("remove must not succeed twice")
	}
}

func TestClear(t *testing.T) {
	store := New(time.Minute)
	store.Add("a", []File{file("a.png")})
	store.Add("b", []File{file("b.png")})

	if cleared := store.Clear(); len(cleared) != 2 {
		t.Fatalf("expected both drops, got %d", len(cleared))
	}
	if store.Len() != 0 {
		t.Fatalf("store not empty: %d", store.Len())
	}
}

func TestNewIDIsUniqueAndURLSafe(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 50; i++ {
		id := NewID()
		if len(id) < 20 {
			t.Fatalf("token too short: %q", id)
		}
		for _, r := range id {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
			if !ok {
				t.Fatalf("token has a URL-unsafe rune %q in %q", r, id)
			}
		}
		if seen[id] {
			t.Fatalf("duplicate token %q", id)
		}
		seen[id] = true
	}
}

func TestOpenGivesTheAlreadyOpenSheetAQuietGrace(t *testing.T) {
	store := New(time.Minute)
	store.Add("abc", []File{file("print.png")})

	opened, ok := store.Open("abc")
	if !ok || !opened.Opened {
		t.Fatalf("open was not recorded: %+v ok=%v", opened, ok)
	}
	if left := time.Until(opened.ExpiresAt); left < 90*time.Minute {
		t.Fatalf("an opened sheet should get a quiet grace period, got %s", left)
	}

	// The grace period is fixed at the first open, not extended by every
	// photo or preview request.
	again, _ := store.Open("abc")
	if again.ExpiresAt.Sub(opened.ExpiresAt).Abs() > time.Second {
		t.Fatalf("opening again moved the deadline: %s -> %s", opened.ExpiresAt, again.ExpiresAt)
	}
}
