package trust

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"sync"
	"time"
)

// maxDevices stops a hostile LAN client from filling the trusted-device map
// with valid cookies. The oldest entry is evicted when the limit is reached.
const maxDevices = 512

type device struct {
	token   string
	expires time.Time
}

type Store struct {
	mu      sync.Mutex
	devices map[string]device
	ttl     time.Duration
	now     func() time.Time
}

func New(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	return &Store{
		devices: make(map[string]device),
		ttl:     ttl,
		now:     time.Now,
	}
}

func (s *Store) Issue(sessionToken string) string {
	id := randomID()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.purgeLocked()
	if len(s.devices) >= maxDevices {
		s.evictOldestLocked()
	}
	s.devices[id] = device{token: sessionToken, expires: s.now().Add(s.ttl)}
	return id
}

func (s *Store) Valid(id, sessionToken string) bool {
	if id == "" {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.devices[id]
	if !ok {
		return false
	}
	if s.now().After(entry.expires) {
		delete(s.devices, id)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(entry.token), []byte(sessionToken)) != 1 {
		return false
	}
	return true
}

func (s *Store) Revoke(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.devices, id)
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices = make(map[string]device)
}

func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked()
	return len(s.devices)
}

func (s *Store) TTL() time.Duration {
	return s.ttl
}

func (s *Store) purgeLocked() {
	now := s.now()
	for id, entry := range s.devices {
		if now.After(entry.expires) {
			delete(s.devices, id)
		}
	}
}

func (s *Store) evictOldestLocked() {
	var oldestID string
	var oldest time.Time
	for id, entry := range s.devices {
		if oldestID == "" || entry.expires.Before(oldest) {
			oldestID = id
			oldest = entry.expires
		}
	}
	if oldestID != "" {
		delete(s.devices, oldestID)
	}
}

func randomID() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
