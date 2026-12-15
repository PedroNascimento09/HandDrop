// Package drops keeps the short-lived links behind a single screenshot.
//
// Every QR the tray shows carries its own token, so a link only opens the
// photo it was drawn for. A drop dies when its five minutes run out, when
// the user closes the popup, or when the phone discards it.
package drops

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// File is one photo inside a drop. Path stays on the PC.
type File struct {
	ID   string
	Name string
	// Path is the untouched original; PreviewPath is a display-only JPEG for
	// HEIC on browsers that cannot draw it. Save and ZIP always use Path.
	Path        string
	PreviewPath string
	PreviewType string
	Type        string
	Size        int64
	// Rel is the folder-relative path when the batch came from a folder, so
	// a PC-to-PC or phone ZIP keeps the tree instead of flattening it.
	Rel string
}

// Drop is what a QR code points at.
type Drop struct {
	ID        string
	Files     []File
	ExpiresAt time.Time
	Claims    int
	// Scanned and Unlocked describe the phone-side security gate. Devices is
	// the set of trusted-device cookies that proved this code's PIN; several
	// phones may unlock the same batch. It is never serialised to a browser.
	Scanned  bool
	Scans    int
	Unlocked bool
	Devices  map[string]struct{}
	// Opened means a phone has already reached the save sheet. The QR is
	// short-lived, but the sheet that was opened from it is not a countdown:
	// it gets a quiet grace period so a slow save does not fail mid-transfer.
	Opened bool
	// Pinned is incremented while a download is reading the files. The TTL
	// sweep must not delete a directory that a browser is still serving.
	Pinned int
	// Transport is the path the last phone request used: "local" or
	// "hotspot". It is intentionally a string so this storage package does
	// not depend on the UI vocabulary.
	Transport string
	// Sequence is the order the PC created batches in, and Latest must use
	// it. Opening a cold batch pushes its deadline two hours ahead, so an
	// order based on ExpiresAt answered with an old batch instead of the
	// screenshot that had just been sent.
	Sequence uint64
	// Done means the phone page reached its delivery point: the download was
	// started, the share sheet completed, or the gallery loaded its full-size
	// image. It is a page acknowledgement, not a claim that the phone's gallery
	// has indexed the file yet.
	Done bool
	// Sent maps a file index to the furthest byte offset handed to a browser.
	// Taking the maximum makes retries and range requests safe: progress never
	// moves backwards when a browser asks for a suffix or restarts a range.
	Sent map[int]int64
}

// TotalBytes is the size of every original in the batch.
func (d Drop) TotalBytes() int64 {
	var total int64
	for _, file := range d.Files {
		total += file.Size
	}
	return total
}

// SentBytes reports how much of the originals has been written to a browser.
func (d Drop) SentBytes() int64 {
	var total int64
	for _, written := range d.Sent {
		total += written
	}
	return total
}

// SetTransport records the path a phone used to reach this drop. The PC only
// uses it to label the connection; it never changes the upload itself.
func (s *Store) SetTransport(id, transport string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if drop, ok := s.items[id]; ok {
		drop.Transport = transport
		return true
	}
	return false
}

// Allows reports whether this trusted device proved the PIN for this drop.
func (d Drop) Allows(device string) bool {
	if device == "" {
		return false
	}
	_, ok := d.Devices[device]
	return ok
}

// Store holds live drops in memory. It is safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	ttl     time.Duration
	openTTL time.Duration
	items   map[string]*Drop
	// sequence counts created batches and is never reset, so two batches
	// created in the same nanosecond still have an order.
	sequence uint64
}

func New(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Store{
		ttl:     ttl,
		openTTL: 2 * time.Hour,
		items:   make(map[string]*Drop),
	}
}

// NewID returns an unguessable 128-bit token, safe in a URL.
func NewID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Add registers a drop under an id the caller already used for its files.
func (s *Store) Add(id string, files []File) Drop {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())

	s.sequence++
	drop := &Drop{
		ID:        id,
		Files:     files,
		ExpiresAt: time.Now().Add(s.ttl),
		Sequence:  s.sequence,
	}
	s.items[id] = drop
	return cloneDrop(drop)
}

// Get returns a live drop, dropping it if its time is up.
func (s *Store) Get(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())

	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	return cloneDrop(drop), true
}

// Retain marks a drop as being read. Release must follow, usually with defer.
func (s *Store) Retain(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	drop.Pinned++
	return cloneDrop(drop), true
}

// Release gives up a download pin. The next sweep removes the drop if its
// deadline passed while it was pinned.
func (s *Store) Release(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if drop, ok := s.items[id]; ok && drop.Pinned > 0 {
		drop.Pinned--
	}
}

// Open marks that a phone has reached the save sheet. The QR itself expires
// after the configured drop time, but the already-opened sheet gets a quiet
// grace period without any visible countdown.
func (s *Store) Open(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.expireLocked(now)

	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	if !drop.Opened {
		drop.Opened = true
		drop.ExpiresAt = now.Add(s.openTTL)
	}
	drop.Scanned = true
	if drop.Scans == 0 {
		drop.Scans = 1
	}
	return cloneDrop(drop), true
}

// Scan records that a phone opened this QR without proving the PIN. It must
// not extend the QR deadline: only a real transfer may do that.
func (s *Store) Scan(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	drop.Scanned = true
	drop.Scans++
	return cloneDrop(drop), true
}

// Authorize records one phone that proved this code's PIN. The code stays
// usable by other phones that know it; there is deliberately no per-code
// lockout, because a wrong guess by one phone must not shut out its owner.
func (s *Store) Authorize(id, device string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	drop.Scanned = true
	if drop.Scans == 0 {
		drop.Scans = 1
	}
	if device != "" {
		if drop.Devices == nil {
			drop.Devices = make(map[string]struct{})
		}
		drop.Devices[device] = struct{}{}
		drop.Unlocked = true
	}
	return cloneDrop(drop), true
}

// Claim records that a phone saved the photo. The link stays alive for the
// rest of its grace period, so a second scan still sees the same picture.
func (s *Store) Claim(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())

	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	drop.Claims++
	return cloneDrop(drop), true
}

// MarkDone records the phone page's delivery acknowledgement. It is
// idempotent so a retry after a dropped response cannot change the state
// again or resurrect a removed drop.
func (s *Store) MarkDone(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	drop.Done = true
	return cloneDrop(drop), true
}

// RecordSent extends the high-water mark for one original. It is called on
// every write while a phone downloads, never for previews or JPEG fallbacks.
func (s *Store) RecordSent(id string, index int, written int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop, ok := s.items[id]
	if !ok || index < 0 || index >= len(drop.Files) {
		return
	}
	if drop.Sent == nil {
		drop.Sent = make(map[int]int64)
	}
	if written > drop.Sent[index] {
		drop.Sent[index] = written
	}
}

// DiscardFile removes one photo from a drop and returns it so the caller can
// delete it. The rest of the batch keeps its order: a phone discarding the
// photo on screen must still be able to save the others.
func (s *Store) DiscardFile(id string, index int) (File, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	drop, ok := s.items[id]
	if !ok || index < 0 || index >= len(drop.Files) {
		return File{}, false
	}
	file := drop.Files[index]
	drop.Files = append(drop.Files[:index], drop.Files[index+1:]...)
	// Progress is stored per position, so every photo after this one moves up.
	if len(drop.Sent) > 0 {
		sent := make(map[int]int64, len(drop.Sent))
		for at, written := range drop.Sent {
			switch {
			case at < index:
				sent[at] = written
			case at > index:
				sent[at-1] = written
			}
		}
		drop.Sent = sent
	}
	// An empty batch has nothing left to deliver, so the PC can stop waiting.
	if len(drop.Files) == 0 {
		drop.Done = true
	}
	return file, true
}

// Remove kills a drop now and returns it so the caller can delete its files.
func (s *Store) Remove(id string) (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	drop, ok := s.items[id]
	if !ok {
		return Drop{}, false
	}
	delete(s.items, id)
	return cloneDrop(drop), true
}

// Latest returns the newest drop that is still open, by creation order rather
// than by deadline: opening a batch moves its deadline, not its age. The window
// uses it to adopt a batch created by a hotkey or the tray, not only one it
// posted itself, so answering with an older batch showed the wrong QR.
func (s *Store) Latest() (Drop, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	var latest *Drop
	for _, drop := range s.items {
		if drop.Pinned != 0 || !drop.ExpiresAt.After(now) {
			continue
		}
		if latest == nil || drop.Sequence > latest.Sequence {
			latest = drop
		}
	}
	if latest == nil {
		return Drop{}, false
	}
	return cloneDrop(latest), true
}

// Expired removes every drop past its deadline and returns them.
func (s *Store) Expired() []Drop {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expireLocked(time.Now())
}

// Clear removes every drop and returns them, for a session reset.
func (s *Store) Clear() []Drop {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Drop, 0, len(s.items))
	for id, drop := range s.items {
		out = append(out, cloneDrop(drop))
		delete(s.items, id)
	}
	return out
}

// Len is the number of live drops.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(time.Now())
	return len(s.items)
}

func (s *Store) expireLocked(now time.Time) []Drop {
	var out []Drop
	for id, drop := range s.items {
		if drop.Pinned == 0 && !now.Before(drop.ExpiresAt) {
			out = append(out, cloneDrop(drop))
			delete(s.items, id)
		}
	}
	return out
}

func cloneDrop(drop *Drop) Drop {
	cloned := *drop
	if len(drop.Devices) > 0 {
		cloned.Devices = make(map[string]struct{}, len(drop.Devices))
		for device := range drop.Devices {
			cloned.Devices[device] = struct{}{}
		}
	}
	if len(drop.Sent) > 0 {
		cloned.Sent = make(map[int]int64, len(drop.Sent))
		for index, written := range drop.Sent {
			cloned.Sent[index] = written
		}
	}
	return cloned
}
