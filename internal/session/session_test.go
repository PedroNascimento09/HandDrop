package session

import (
	"fmt"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/pinauth"
)

func TestTokensAreRandomAndLongEnough(t *testing.T) {
	first := New("pc", time.Minute)
	second := New("pc", time.Minute)

	if first.Token() == second.Token() {
		t.Fatal("two sessions share the same token")
	}
	if len(first.Token()) < 20 {
		t.Fatalf("token too short: %d", len(first.Token()))
	}
}

func TestPinHasSixDigits(t *testing.T) {
	for i := 0; i < 50; i++ {
		pin := New("pc", time.Minute).Pin()
		if len(pin) != 6 {
			t.Fatalf("pin %q does not have six digits", pin)
		}
		for _, r := range pin {
			if r < '0' || r > '9' {
				t.Fatalf("pin %q contains a non digit", pin)
			}
		}
	}
}

func TestSetPinChangesTheAccessPIN(t *testing.T) {
	s := New("pc", time.Minute)
	s.SetPin("314159")
	if s.Pin() != "314159" {
		t.Fatalf("SetPin did not update the PIN: %q", s.Pin())
	}
	if !s.Authorize("", "314159") {
		t.Fatal("the new PIN was rejected")
	}
	if s.Authorize("", "000000") && s.Pin() != "000000" {
		t.Fatal("an old or unrelated PIN was accepted")
	}
}

func TestSetPinHashVerifiesWithoutPlaintext(t *testing.T) {
	s := New("pc", time.Minute)
	salt, hash, err := pinauth.Hash("271828")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	s.SetPinHash(salt, hash)
	if s.Pin() != "" {
		t.Fatalf("a hashed session kept a plaintext PIN: %q", s.Pin())
	}
	if !s.Authorize("", "271828") {
		t.Fatal("the stored hash did not authorize the PIN")
	}
	if s.Authorize("", "000000") {
		t.Fatal("a wrong PIN passed the stored hash")
	}
}

func TestAuthorizeByTokenAndPin(t *testing.T) {
	s := New("pc", time.Minute)

	if !s.Authorize(s.Token(), "") {
		t.Fatal("valid token rejected")
	}
	if !s.Authorize("", s.Pin()) {
		t.Fatal("valid pin rejected")
	}
	if s.Authorize("wrong", "") {
		t.Fatal("invalid token accepted")
	}
	if s.Authorize("", "000000") && s.Pin() != "000000" {
		t.Fatal("invalid pin accepted")
	}
	if s.Authorize("", "") {
		t.Fatal("empty credentials accepted")
	}
}

func TestExpiredSessionRejectsAccess(t *testing.T) {
	s := New("pc", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)

	if s.Authorize(s.Token(), "") {
		t.Fatal("expired session accepted a token")
	}
	if !s.Expired() {
		t.Fatal("session should be expired")
	}
}

func TestAuthorizeRefreshesExpiry(t *testing.T) {
	s := New("pc", 120*time.Millisecond)
	time.Sleep(80 * time.Millisecond)

	if !s.Authorize(s.Token(), "") {
		t.Fatal("session expired too early")
	}

	time.Sleep(80 * time.Millisecond)
	if s.Expired() {
		t.Fatal("valid use should refresh the session")
	}
}

func TestRotateInvalidatesPreviousCredentials(t *testing.T) {
	s := New("pc", time.Minute)
	oldToken := s.Token()
	oldPin := s.Pin()

	s.AddShared(File{ID: "a", Name: "a.png"})

	newToken, newPin := s.Rotate()

	if newToken == oldToken {
		t.Fatal("token was not rotated")
	}
	if newPin == oldPin && oldPin != newPin {
		t.Fatal("pin was not rotated")
	}
	if s.Authorize(oldToken, "") {
		t.Fatal("old token still works")
	}
	if len(s.Shared()) != 0 {
		t.Fatal("rotate should clear shared files")
	}
}

func TestSharedFilesAreCopied(t *testing.T) {
	s := New("pc", time.Minute)
	s.AddShared(File{ID: "a", Name: "a.png"})

	files := s.Shared()
	files[0].Name = "changed"

	if s.Shared()[0].Name != "a.png" {
		t.Fatal("shared list leaked internal state")
	}
}

func TestFindReturnsOnlySharedFiles(t *testing.T) {
	s := New("pc", time.Minute)
	s.AddShared(File{ID: "foto.png", Name: "foto.png"})
	s.AddReceived(File{ID: "recv.png", Name: "recv.png"})

	if _, ok := s.Find("foto.png"); !ok {
		t.Fatal("shared file not found")
	}
	if _, ok := s.Find("recv.png"); ok {
		t.Fatal("received files must not be downloadable by phone")
	}
}

func TestReceivedHistoryIsBoundedAndNewestWins(t *testing.T) {
	s := New("pc", time.Minute)
	for index := 0; index < maxHistory+25; index++ {
		s.AddReceived(File{ID: fmt.Sprintf("%d.jpg", index), Name: "photo.jpg"})
	}
	files := s.Received()
	if len(files) != maxHistory {
		t.Fatalf("history = %d, want %d", len(files), maxHistory)
	}
	if files[len(files)-1].ID != fmt.Sprintf("%d.jpg", maxHistory+24) {
		t.Fatalf("history did not keep the newest entry: %s", files[len(files)-1].ID)
	}
}

func TestRotateClearsReceivedHistory(t *testing.T) {
	s := New("pc", time.Minute)
	s.AddReceived(File{ID: "old.jpg", Name: "old.jpg"})
	s.Rotate()
	if len(s.Received()) != 0 {
		t.Fatal("reset must forget the old arrivals list")
	}
}

func TestKeepAliveRefusesExpiredSession(t *testing.T) {
	s := New("pc", 20*time.Millisecond)
	time.Sleep(40 * time.Millisecond)
	if s.KeepAlive() {
		t.Fatal("an expired session must not be resurrected by keepalive")
	}
}
