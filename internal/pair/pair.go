// Package pair remembers the phones that are allowed to send photos to this
// PC without showing a new receive code. A phone is linked once, when it
// completes a disposable receive code shown on the PC, and stays linked for
// the configured number of days.
package pair

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// maxDevices keeps the file (and the trust surface) small. A new pairing
// evicts the least recently used one.
const maxDevices = 16

// Device is one linked phone. Hash is the only form of the cookie token
// that ever reaches the disk; the token itself is returned once.
type Device struct {
	ID        string    `json:"id"`
	Hash      string    `json:"hash,omitempty"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type stored struct {
	Devices []Device `json:"devices"`
}

type Store struct {
	mu      sync.Mutex
	path    string
	ttl     time.Duration
	now     func() time.Time
	devices map[string]Device
}

// New loads the devices saved at path. An empty path keeps the store in
// memory only. A malformed file returns a usable, empty store and the read
// error so the caller can log it.
func New(path string, ttl time.Duration) (*Store, error) {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}

	store := &Store{
		path:    path,
		ttl:     ttl,
		now:     time.Now,
		devices: make(map[string]Device),
	}
	if path == "" {
		return store, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return store, err
	}

	var file stored
	if err := json.Unmarshal(raw, &file); err != nil {
		return store, err
	}

	now := store.now()
	for _, device := range file.Devices {
		if device.ID == "" || device.Hash == "" || now.After(device.ExpiresAt) {
			continue
		}
		if device.LastSeen.IsZero() {
			device.LastSeen = device.CreatedAt
		}
		store.devices[device.ID] = device
	}
	return store, nil
}

// Issue creates a new linked phone and returns the one token the cookie
// should carry. The device returned is safe to show to the PC window.
func (s *Store) Issue(label string) (string, Device, error) {
	token := randomToken()
	if token == "" {
		return "", Device{}, errors.New("could not create a pairing token")
	}

	now := s.now()
	device := Device{
		ID:        randomID(),
		Hash:      hashToken(token),
		Label:     cleanLabel(label),
		CreatedAt: now,
		LastSeen:  now,
		ExpiresAt: now.Add(s.ttl),
	}
	if device.ID == "" {
		return "", Device{}, errors.New("could not create a pairing id")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.purgeLocked(now)
	if len(s.devices) >= maxDevices {
		s.evictLocked()
	}
	s.devices[device.ID] = device
	err := s.saveLocked()
	if err != nil {
		delete(s.devices, device.ID)
		return "", Device{}, err
	}

	public := device
	public.Hash = ""
	return token, public, nil
}

// Valid checks a cookie token, refreshes its sliding expiry and returns the
// matching device. An expired token is forgotten.
func (s *Store) Valid(token string) (Device, bool) {
	if token == "" {
		return Device{}, false
	}

	want := hashToken(token)
	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()

	changed := s.purgeLocked(now)

	for id, device := range s.devices {
		if subtle.ConstantTimeCompare([]byte(device.Hash), []byte(want)) != 1 {
			continue
		}
		if now.After(device.ExpiresAt) {
			delete(s.devices, id)
			s.saveQuietly()
			return Device{}, false
		}

		// Slide the window at most once a minute; a daily user should never
		// meet the "link this phone" screen again.
		if now.Sub(device.LastSeen) >= time.Minute {
			device.LastSeen = now
			device.ExpiresAt = now.Add(s.ttl)
			s.devices[id] = device
			changed = true
		}
		if changed {
			s.saveQuietly()
		}

		public := device
		public.Hash = ""
		return public, true
	}

	if changed {
		s.saveQuietly()
	}
	return Device{}, false
}

// List returns the linked phones, most recently used first. Tokens and
// their hashes never leave this package.
func (s *Store) List() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	if s.purgeLocked(now) {
		s.saveQuietly()
	}

	out := make([]Device, 0, len(s.devices))
	for _, device := range s.devices {
		public := device
		public.Hash = ""
		out = append(out, public)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].LastSeen.After(out[j].LastSeen)
	})
	return out
}

func (s *Store) Revoke(id string) bool {
	if id == "" {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.devices[id]; !ok {
		return false
	}
	delete(s.devices, id)
	s.saveQuietly()
	return true
}

func (s *Store) RevokeToken(token string) bool {
	if token == "" {
		return false
	}

	want := hashToken(token)
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, device := range s.devices {
		if subtle.ConstantTimeCompare([]byte(device.Hash), []byte(want)) == 1 {
			delete(s.devices, id)
			s.saveQuietly()
			return true
		}
	}
	return false
}

func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.purgeLocked(s.now()) {
		s.saveQuietly()
	}
	return len(s.devices)
}

func (s *Store) TTL() time.Duration {
	return s.ttl
}

// purgeLocked drops expired devices and reports whether anything changed.
func (s *Store) purgeLocked(now time.Time) bool {
	changed := false
	for id, device := range s.devices {
		if now.After(device.ExpiresAt) {
			delete(s.devices, id)
			changed = true
		}
	}
	return changed
}

// evictLocked removes the phone that has gone unused the longest.
func (s *Store) evictLocked() {
	var oldestID string
	var oldest time.Time
	for id, device := range s.devices {
		if oldestID == "" || device.LastSeen.Before(oldest) {
			oldestID, oldest = id, device.LastSeen
		}
	}
	if oldestID != "" {
		delete(s.devices, oldestID)
	}
}

// saveQuietly records the change and reports a failed write. The caller keeps
// its in-memory answer, but a silent failure would let a revoked phone come
// back after a restart, which is the one thing this file must not hide.
func (s *Store) saveQuietly() {
	if err := s.saveLocked(); err != nil {
		log.Printf("paired phones: %v", err)
	}
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}

	devices := make([]Device, 0, len(s.devices))
	for _, device := range s.devices {
		devices = append(devices, device)
	}
	sort.Slice(devices, func(i, j int) bool {
		return devices[i].CreatedAt.Before(devices[j].CreatedAt)
	})

	raw, err := json.MarshalIndent(stored{Devices: devices}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	temp, err := os.CreateTemp(dir, ".paired-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	discard := func() {
		temp.Close()
		os.Remove(name)
	}

	if err := temp.Chmod(0o600); err != nil {
		discard()
		return err
	}
	if _, err := temp.Write(raw); err != nil {
		discard()
		return err
	}
	if err := temp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func randomToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func randomID() string {
	buf := make([]byte, 9)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// cleanLabel turns whatever the browser says into a short, safe name such
// as "iPhone" or "João's phone".
func cleanLabel(value string) string {
	var out strings.Builder
	space := false
	count := 0
	for _, r := range strings.TrimSpace(value) {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if count > 0 && !space {
				out.WriteByte(' ')
				space = true
				count++
			}
			continue
		}
		out.WriteRune(r)
		space = false
		count++
		if count >= 40 {
			break
		}
	}

	label := strings.TrimSpace(out.String())
	if label == "" {
		return "Phone"
	}
	return label
}
