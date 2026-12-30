// Package beam carries a file batch from one PC to another PC.
//
// The sender offers a batch to a nearby HandDrop. An unknown sender waits for
// one Accept click on the receiving PC; accepting issues a pairing token, so
// every later send from that PC is accepted without a click. Paired tokens are
// stored as SHA-256 hashes, exactly like linked phones.
package beam

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// StatePending waits for an Accept click on the receiving PC.
	StatePending = "pending"
	// StateAccepted means the receiver is ready to take the bytes.
	StateAccepted = "accepted"
	StateRefused  = "refused"
	StateDone     = "done"
	StateFailed   = "failed"
	// StateUploading means accepted bytes are arriving file by file; the
	// sender can keep resuming until the offer is finished.
	StateUploading = "uploading"
)

const (
	maxDevices   = 32
	defaultTTL   = 5 * time.Minute
	acceptedTTL  = 2 * time.Hour
	maxLabelRune = 40
)

// File is one entry in an offer. Only metadata crosses the wire before the
// upload; the bytes follow in the same order as one multipart body.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Type string `json:"type,omitempty"`
	// Rel is the folder-relative path when the batch came from a folder.
	Rel string `json:"rel,omitempty"`
}

// Offer is one batch a nearby PC wants to deliver.
type Offer struct {
	ID        string    `json:"id"`
	FromID    string    `json:"fromId"`
	FromName  string    `json:"fromName"`
	Files     []File    `json:"files"`
	Total     int64     `json:"total"`
	ExpiresAt time.Time `json:"expiresAt"`
	State     string    `json:"state"`

	// secret authorises the byte upload once the offer is accepted. pairGrant
	// is the encrypted pairing token handed back to the sender on first
	// accept; it can only be opened with the offer's session key.
	secret    string
	pairGrant string
	// zipChoice is the sender's delivery choice: true asks for one ZIP file,
	// false asks for loose originals with folders kept. nil leaves the choice
	// to the receiver's own ZIP setting.
	zipChoice  *bool
	sessionKey []byte
}

// Device is one paired PC kept by the receiver. Hash is the stored form of
// the sender's pairing token.
type Device struct {
	ID       string    `json:"id"`
	Hash     string    `json:"hash"`
	Label    string    `json:"label"`
	LastSeen time.Time `json:"lastSeen"`
}

// Known is a paired receiver remembered by the sender, with the raw token
// needed to present on the next offer. It never leaves this PC.
type Known struct {
	PeerID string `json:"peerId"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Token  string `json:"token"`
}

// Manual is a PC the person added by address, for networks where automatic
// discovery is off. It is kept on this PC and never leaves it.
type Manual struct {
	PeerID string `json:"peerId"`
	Name   string `json:"name"`
	URL    string `json:"url"`
}

type stored struct {
	ID      string   `json:"id"`
	Devices []Device `json:"devices"`
	Known   []Known  `json:"known"`
	Manual  []Manual `json:"manual,omitempty"`
}

// Store keeps incoming offers in memory and pairings on disk.
type Store struct {
	mu      sync.Mutex
	id      string
	path    string
	ttl     time.Duration
	offers  map[string]*Offer
	devices map[string]Device
	known   map[string]Known
	manual  map[string]Manual
}

// Open loads pairings saved at path. An empty path keeps them in memory only.
func Open(path string, ttl time.Duration) (*Store, error) {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	store := &Store{
		path:    path,
		ttl:     ttl,
		offers:  make(map[string]*Offer),
		devices: make(map[string]Device),
		known:   make(map[string]Known),
		manual:  make(map[string]Manual),
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			var file stored
			if json.Unmarshal(raw, &file) == nil {
				store.id = file.ID
				now := time.Now()
				for _, device := range file.Devices {
					if device.ID != "" && device.Hash != "" && now.Before(device.LastSeen.Add(ttl)) {
						store.devices[device.ID] = device
					}
				}
				for _, k := range file.Known {
					if k.PeerID != "" && k.Token != "" {
						store.known[k.PeerID] = k
					}
				}
				for _, m := range file.Manual {
					if m.PeerID != "" && m.URL != "" {
						store.manual[m.PeerID] = m
					}
				}
			}
		} else if !os.IsNotExist(err) {
			return store, err
		}
	}
	if store.id == "" {
		store.id = NewID()
		store.saveQuietly()
	}
	return store, nil
}

// ID is this PC's stable identity in offers and pairings.
func (s *Store) ID() string { return s.id }

// NewID returns an unguessable 128-bit token safe in a URL.
func NewID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Create registers an offer and returns the upload secret. Accepted offers
// can take the upload at once.
func (s *Store) Create(fromID, fromName string, files []File, accepted bool, total int64) (Offer, string, bool) {
	id := NewID()
	secret := NewID()
	if id == "" || secret == "" {
		return Offer{}, "", false
	}
	state := StatePending
	ttl := s.ttl
	if ttl > defaultTTL {
		ttl = defaultTTL
	}
	if accepted {
		state = StateAccepted
		ttl = acceptedTTL
	}
	now := time.Now()
	offer := &Offer{
		ID:        id,
		FromID:    strings.TrimSpace(fromID),
		FromName:  cleanLabel(fromName),
		Files:     append([]File(nil), files...),
		Total:     total,
		ExpiresAt: now.Add(ttl),
		State:     state,
		secret:    secret,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(now)
	s.offers[id] = offer
	return cloneOffer(offer), secret, true
}

// Get returns a live offer.
func (s *Store) Get(id string) (Offer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(time.Now())
	offer, ok := s.offers[id]
	if !ok {
		return Offer{}, false
	}
	return cloneOffer(offer), true
}

// Open lists live offers for the receiving PC's window.
func (s *Store) Open() []Offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(time.Now())
	out := make([]Offer, 0, len(s.offers))
	for _, offer := range s.offers {
		if offer.State == StatePending || offer.State == StateAccepted {
			out = append(out, cloneOffer(offer))
		}
	}
	return out
}

// Accept moves a pending offer to accepted.
func (s *Store) Accept(id string) (Offer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expireLocked(now)
	offer, ok := s.offers[id]
	if !ok || offer.State != StatePending {
		return Offer{}, false
	}
	offer.State = StateAccepted
	offer.ExpiresAt = now.Add(acceptedTTL)
	return cloneOffer(offer), true
}

// Refuse ends a pending offer without accepting it.
func (s *Store) Refuse(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok || offer.State != StatePending {
		return false
	}
	offer.State = StateRefused
	return true
}

// SetState records an end state.
func (s *Store) SetState(id, state string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok {
		return false
	}
	offer.State = state
	return true
}

// SetPairGrant remembers the encrypted pairing token the sender must collect.
// The stored value is ciphertext under the offer's session key, never the raw
// token, so the status response can carry it safely.
func (s *Store) SetPairGrant(id, grant string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok {
		return false
	}
	offer.pairGrant = grant
	return true
}

// SetZipChoice records the sender's delivery format for this offer. A nil
// choice keeps the receiver's own setting.
func (s *Store) SetZipChoice(id string, zip *bool) bool {
	if zip == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok {
		return false
	}
	value := *zip
	offer.zipChoice = &value
	return true
}

// ZipChoice reports the sender's delivery choice for an offer, or nil when
// the receiver's own ZIP preference decides.
func (s *Store) ZipChoice(id string) (*bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok {
		return nil, false
	}
	if offer.zipChoice == nil {
		return nil, true
	}
	value := *offer.zipChoice
	return &value, true
}

// SetE2E records the derived session key and replaces the random upload
// secret with the token derived from that session key. Both values stay in
// memory and are never returned to a client.
func (s *Store) SetE2E(id string, sessionKey []byte, uploadToken string) bool {
	if len(sessionKey) != 32 || uploadToken == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok {
		return false
	}
	offer.sessionKey = append([]byte(nil), sessionKey...)
	offer.secret = uploadToken
	return true
}

// SessionKey returns the offer's session key for decrypting file frames and
// sealing the pairing grant. It never leaves the process.
func (s *Store) SessionKey(id string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, ok := s.offers[id]
	if !ok || len(offer.sessionKey) == 0 {
		return nil, false
	}
	return append([]byte(nil), offer.sessionKey...), true
}

// DeviceHash returns the stored pairing hash for a paired sender. The hash is
// the input of the pair authentication key, and it never leaves this PC.
func (s *Store) DeviceHash(fromID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	device, ok := s.devices[strings.TrimSpace(fromID)]
	if !ok || device.Hash == "" {
		return "", false
	}
	return device.Hash, true
}

// Status returns the offer state and the encrypted pairing grant after Accept.
func (s *Store) Status(id string) (Offer, string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(time.Now())
	offer, ok := s.offers[id]
	if !ok {
		return Offer{}, "", "", false
	}
	return cloneOffer(offer), "", offer.pairGrant, true
}

// Authorize checks the upload secret before bytes are accepted. An accepted
// offer keeps its deadline for the rest of a slow, large transfer.
func (s *Store) Authorize(id, secret string) (Offer, bool) {
	if secret == "" {
		return Offer{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.expireLocked(now)
	offer, ok := s.offers[id]
	if !ok || (offer.State != StateAccepted && offer.State != StateUploading) {
		return Offer{}, false
	}
	if subtle.ConstantTimeCompare([]byte(offer.secret), []byte(secret)) != 1 {
		return Offer{}, false
	}
	offer.ExpiresAt = now.Add(acceptedTTL)
	return cloneOffer(offer), true
}

// Issue pairs a sending PC and returns the raw token once.
func (s *Store) Issue(fromID, label string) (string, error) {
	fromID = strings.TrimSpace(fromID)
	if fromID == "" {
		return "", errors.New("missing sender id")
	}
	token := NewID()
	if token == "" {
		return "", errors.New("could not create a pairing token")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.devices) >= maxDevices {
		s.evictLocked()
	}
	s.devices[fromID] = Device{
		ID:       fromID,
		Hash:     hashToken(token),
		Label:    cleanLabel(label),
		LastSeen: time.Now(),
	}
	return token, s.saveLocked()
}

// Validate checks a paired sender's token and slides its last-seen time.
func (s *Store) Validate(fromID, token string) bool {
	if fromID == "" || token == "" {
		return false
	}
	want := hashToken(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	device, ok := s.devices[fromID]
	if !ok || subtle.ConstantTimeCompare([]byte(device.Hash), []byte(want)) != 1 {
		return false
	}
	device.LastSeen = time.Now()
	s.devices[fromID] = device
	s.saveQuietly()
	return true
}

// Known returns a paired receiver remembered by this sender.
func (s *Store) Known(peerID string) (Known, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.known[peerID]
	return k, ok
}

// Knows reports whether this sender can reach peerID without an Accept click.
func (s *Store) Knows(peerID string) bool {
	_, ok := s.Known(peerID)
	return ok
}

// Remember stores the receiver's pairing token on the sending PC.
func (s *Store) Remember(peerID, name, url, token string) error {
	if peerID == "" || token == "" {
		return errors.New("missing pairing details")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known[peerID] = Known{PeerID: peerID, Name: cleanLabel(name), URL: strings.TrimRight(url, "/"), Token: token}
	return s.saveLocked()
}

// KnownPeers lists the receivers paired on this sending PC, without their
// tokens, so the window can show and forget them even when discovery is off.
func (s *Store) KnownPeers() []Known {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Known, 0, len(s.known))
	for _, k := range s.known {
		k.Token = ""
		out = append(out, k)
	}
	return out
}

// AddManual remembers a PC added by address, so it stays pickable when mDNS
// cannot see it.
func (s *Store) AddManual(peerID, name, url string) error {
	peerID = strings.TrimSpace(peerID)
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if peerID == "" || url == "" {
		return errors.New("missing PC details")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manual[peerID] = Manual{PeerID: peerID, Name: cleanLabel(name), URL: url}
	return s.saveLocked()
}

// ManualPeers lists the PCs added by address.
func (s *Store) ManualPeers() []Manual {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Manual, 0, len(s.manual))
	for _, m := range s.manual {
		out = append(out, m)
	}
	return out
}

// Forget removes a pairing on both sides kept by this store: the receiver
// remembered by the sender and the sender paired by the receiver. A PC added
// by address is forgotten too. The next send to that PC asks for Accept again.
func (s *Store) Forget(peerID string) bool {
	peerID = strings.TrimSpace(peerID)
	if peerID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := false
	if _, ok := s.known[peerID]; ok {
		delete(s.known, peerID)
		removed = true
	}
	if _, ok := s.devices[peerID]; ok {
		delete(s.devices, peerID)
		removed = true
	}
	if _, ok := s.manual[peerID]; ok {
		delete(s.manual, peerID)
		removed = true
	}
	if removed {
		s.saveQuietly()
	}
	return removed
}

// HasDevice reports whether fromID is already paired.
func (s *Store) HasDevice(fromID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.devices[fromID]
	return ok
}

// Devices lists paired senders for the receiving PC's UI.
func (s *Store) Devices() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.devices))
	for _, device := range s.devices {
		out = append(out, device)
	}
	return out
}

func (s *Store) expireLocked(now time.Time) {
	for id, offer := range s.offers {
		if now.Before(offer.ExpiresAt) {
			continue
		}
		if offer.State == StatePending || offer.State == StateAccepted {
			offer.State = StateFailed
		}
		// Keep finished offers briefly so the sender can read the end state.
		if now.Sub(offer.ExpiresAt) > 10*time.Minute {
			delete(s.offers, id)
		}
	}
}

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

func (s *Store) saveQuietly() {
	if err := s.saveLocked(); err != nil {
		// The pairing stays valid in memory; the caller sees the failure
		// through the returned value on the explicit paths.
		_ = err
	}
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	file := stored{ID: s.id}
	for _, device := range s.devices {
		file.Devices = append(file.Devices, device)
	}
	for _, k := range s.known {
		file.Known = append(file.Known, k)
	}
	for _, m := range s.manual {
		file.Manual = append(file.Manual, m)
	}
	raw, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".beam-*")
	if err != nil {
		return err
	}
	name := temp.Name()
	if _, err := temp.Write(raw); err != nil {
		temp.Close()
		os.Remove(name)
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

func cloneOffer(offer *Offer) Offer {
	cloned := *offer
	cloned.Files = append([]File(nil), offer.Files...)
	cloned.pairGrant = ""
	cloned.secret = ""
	cloned.sessionKey = nil
	cloned.zipChoice = nil
	if offer.zipChoice != nil {
		value := *offer.zipChoice
		cloned.zipChoice = &value
	}
	return cloned
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func cleanLabel(value string) string {
	value = strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if value == "" {
		return "PC"
	}
	runes := []rune(value)
	if len(runes) > maxLabelRune {
		value = string(runes[:maxLabelRune])
	}
	return value
}
