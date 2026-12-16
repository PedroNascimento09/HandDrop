package session

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/pinauth"
)

var ErrExpired = errors.New("session expired")

// maxHistory bounds the two in-memory lists. The session is a hand-off, not
// a photo library; keeping every file forever only makes /api/state slower.
const maxHistory = 500

// maxLifetime bounds a token even while it is being used on every request.
// The sliding TTL alone lets a session that is polled forever live forever,
// which is the wrong shape for a credential that is photographed off a screen.
const maxLifetime = 24 * time.Hour

type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Path is the untouched original. PreviewPath, when set, is a convenience
	// JPEG for the desktop thumbnail only; downloads and the clipboard always
	// use Path.
	Path        string `json:"-"`
	PreviewPath string `json:"-"`
	PreviewType string `json:"-"`
	Size        int64  `json:"size"`
	Type        string `json:"type"`
	// Rel is the folder-relative path a folder upload arrived with.
	Rel string    `json:"-"`
	At  time.Time `json:"at"`
}

type Session struct {
	mu       sync.RWMutex
	token    string
	pin      string
	pinSalt  string
	pinHash  string
	pcName   string
	ttl      time.Duration
	created  time.Time
	started  time.Time
	shared   []File
	received []File
}

func New(pcName string, ttl time.Duration) *Session {
	now := time.Now()
	s := &Session{
		pcName:  pcName,
		ttl:     ttl,
		created: now,
		started: now,
	}
	s.token = mustToken()
	s.pin = mustPin()
	return s
}

func (s *Session) Name() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pcName
}

// SetName renames this PC for the pages, offers and nearby HandDrop clients
// that ask for it from now on. The server validates the value first.
func (s *Session) SetName(name string) {
	s.mu.Lock()
	s.pcName = name
	s.mu.Unlock()
}

func (s *Session) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

func (s *Session) Pin() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pin
}

// SetPin replaces the six-digit Access PIN immediately. The Settings handler
// validates the value before calling this; a token stays valid, while every
// remembered device should be revoked by the caller so the new PIN is asked.
func (s *Session) SetPin(pin string) {
	s.mu.Lock()
	s.pin = pin
	s.pinSalt = ""
	s.pinHash = ""
	s.mu.Unlock()
}

// SetPinHash installs a persisted PIN without keeping the plaintext. This is
// what a restarted process uses; SetPin remains available for the PIN just
// chosen in Settings, where the plaintext is already in memory.
func (s *Session) SetPinHash(salt, hash string) {
	s.mu.Lock()
	s.pin = ""
	s.pinSalt = salt
	s.pinHash = hash
	s.mu.Unlock()
}

func (s *Session) ExpiresAt() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sliding := s.created.Add(s.ttl)
	if absolute := s.started.Add(maxLifetime); absolute.Before(sliding) {
		return absolute
	}
	return sliding
}

func (s *Session) Expired() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.expiredLocked()
}

// expiredLocked is the one place both the sliding and the absolute deadline
// are applied, so no caller can honour only half of the rule.
func (s *Session) expiredLocked() bool {
	return time.Since(s.created) > s.ttl || time.Since(s.started) > maxLifetime
}

func (s *Session) Authorize(token, pin string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.expiredLocked() {
		return false
	}

	if token != "" && equal(token, s.token) {
		s.created = time.Now()
		return true
	}
	if pin != "" && equal(pin, s.pin) {
		s.created = time.Now()
		return true
	}
	if pin != "" && s.pinHash != "" && pinauth.Verify(pin, s.pinSalt, s.pinHash) {
		s.created = time.Now()
		return true
	}
	return false
}

func (s *Session) Rotate() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.token = mustToken()
	s.pin = mustPin()
	s.pinSalt = ""
	s.pinHash = ""
	s.created = time.Now()
	s.started = s.created
	s.shared = nil
	s.received = nil
	return s.token, s.pin
}

// RotateToken starts a fresh hand-off without changing the Access PIN the
// owner chose in Settings. The PIN is no longer displayed anywhere, so a
// reset must not silently replace a value the person cannot look up again.
func (s *Session) RotateToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.token = mustToken()
	s.created = time.Now()
	s.started = s.created
	s.shared = nil
	s.received = nil
	return s.token
}

func (s *Session) AddShared(files ...File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shared = cappedFiles(append(s.shared, files...))
	s.created = time.Now()
}

func (s *Session) Shared() []File {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]File, len(s.shared))
	copy(out, s.shared)
	return out
}

func (s *Session) Find(id string) (File, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, file := range s.shared {
		if file.ID == id {
			return file, true
		}
	}
	return File{}, false
}

func (s *Session) AddReceived(files ...File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.received = cappedFiles(append(s.received, files...))
	s.created = time.Now()
}

func (s *Session) Received() []File {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]File, len(s.received))
	copy(out, s.received)
	return out
}

// ClearReceived keeps the files on disk and only forgets the in-memory
// arrivals list. The caller can still open the destination folder.
func (s *Session) ClearReceived() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.received = nil
}

// KeepAlive extends a live desktop session without minting a new token. It
// deliberately refuses an already expired session; the user must reset it.
func (s *Session) KeepAlive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.expiredLocked() {
		return false
	}
	s.created = time.Now()
	return true
}

func cappedFiles(files []File) []File {
	if len(files) <= maxHistory {
		return files
	}
	return append([]File(nil), files[len(files)-maxHistory:]...)
}

func equal(given, expected string) bool {
	if len(given) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(given), []byte(expected)) == 1
}

func randomToken() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func randomPin() string {
	// 24 random bits modulo 1,000,000 is not uniform: the lowest 777,216
	// PINs would be 6.25% more likely than the rest. Rejection sampling
	// keeps every PIN equally likely instead.
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func mustToken() string {
	token := randomToken()
	if token == "" {
		panic("handdrop: crypto/rand is unavailable; refusing to create an empty session token")
	}
	return token
}

func mustPin() string {
	pin := randomPin()
	if !pinauth.Valid(pin) {
		panic("handdrop: crypto/rand is unavailable; refusing to create a predictable PIN")
	}
	return pin
}
