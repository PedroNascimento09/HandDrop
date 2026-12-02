// Package inbox keeps the short-lived codes the PC shows when it wants
// photos from a phone.
//
// The PC creates a request, draws its 128-bit token as a QR code and the
// phone uploads into it. A request is one use, dies with its countdown, and
// never leaves anything behind on the phone.
package inbox

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// File describes one photo the phone delivered. The bytes live in the
// destination folder, not here.
type File struct {
	Name        string
	Size        int64
	Type        string
	Path        string
	PreviewPath string
	PreviewType string
	Rel         string
	// Permanent marks bytes that already moved into the user's destination.
	// Discarding or expiring the pending request must never delete those.
	Permanent bool
}

// Request is one open receive code.
type Request struct {
	ID        string
	ExpiresAt time.Time
	Sending   bool
	Used      bool
	Count     int
	// Uploaded is how many files the phone has already staged while Sending.
	// Files only appears at Finish, so this is the live progress the PC card
	// reads during a paused receive.
	Uploaded int
	Files    []File
	// Scanned and Unlocked describe the phone-side security gate. Devices is
	// the set of trusted-device cookies that proved this code's PIN; several
	// phones may unlock the same receive code. It is never serialised to a
	// browser.
	Scanned  bool
	Scans    int
	Unlocked bool
	Devices  map[string]struct{}
	// Committed becomes true only after the PC has chosen the folder and
	// format. Until then the files are parked in a staging directory.
	Committed bool
	// Opened means the phone has loaded the picker. The QR is short-lived;
	// the sheet that was already opened is not given a visible countdown.
	Opened bool
	// Folder and Zip are chosen on the PC before the QR is generated. They
	// let the same receive flow deliver loose originals or one archive into a
	// specific folder, without changing the default for every session.
	Folder string
	Zip    bool
	// Transport is the path the last phone request used: "local" or
	// "hotspot". It is a string so the inbox does not import the UI layer.
	Transport string
}

// SetTransport records the path a phone used to reach this receive code.
func (s *Store) SetTransport(id, transport string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if request, ok := s.items[id]; ok {
		request.Transport = transport
		return true
	}
	return false
}

// Allows reports whether this trusted device proved the PIN for this request.
func (r Request) Allows(device string) bool {
	if device == "" {
		return false
	}
	_, ok := r.Devices[device]
	return ok
}

// Store holds live requests in memory. It is safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	ttl     time.Duration
	openTTL time.Duration
	items   map[string]*Request
}

func New(ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Store{
		ttl:     ttl,
		openTTL: 2 * time.Hour,
		items:   make(map[string]*Request),
	}
}

// Add allocates an unguessable code for the next five minutes.
func (s *Store) Add() (Request, bool) {
	return s.AddWith("", false)
}

// AddWith allocates a code with an explicit save destination and format.
func (s *Store) AddWith(folder string, zip bool) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.expireLocked(now)

	for attempt := 0; attempt < 8; attempt++ {
		id := newID()
		if id == "" {
			continue
		}
		if _, taken := s.items[id]; taken {
			continue
		}

		request := &Request{ID: id, ExpiresAt: now.Add(s.ttl), Folder: folder, Zip: zip}
		s.items[id] = request
		return copyRequest(request), true
	}
	return Request{}, false
}

// Open marks that the phone has reached the picker. The QR has the configured
// short life; the already-opened picker gets a quiet grace period.
func (s *Store) Open(id string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.expireLocked(now)

	request, ok := s.items[id]
	if !ok {
		return Request{}, false
	}
	if !request.Opened {
		request.Opened = true
		request.ExpiresAt = now.Add(s.openTTL)
	}
	request.Scanned = true
	if request.Scans == 0 {
		request.Scans = 1
	}
	return copyRequest(request), true
}

// Scan records a phone opening the QR before it proves the PIN. It leaves
// the short QR deadline alone; only unlocking and uploading extend it.
func (s *Store) Scan(id string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	request, ok := s.items[id]
	if !ok {
		return Request{}, false
	}
	request.Scanned = true
	request.Scans++
	return copyRequest(request), true
}

// Authorize records one phone that proved this code's PIN. Other phones may
// still unlock the same receive code; the one-use upload reservation is what
// keeps two phones from sending through it at once.
func (s *Store) Authorize(id, device string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	request, ok := s.items[id]
	if !ok {
		return Request{}, false
	}
	request.Scanned = true
	if request.Scans == 0 {
		request.Scans = 1
	}
	if device != "" {
		if request.Devices == nil {
			request.Devices = make(map[string]struct{})
		}
		request.Devices[device] = struct{}{}
		request.Unlocked = true
	}
	return copyRequest(request), true
}

// Get returns a live request. It does not consume it.
func (s *Store) Get(id string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())

	request, ok := s.items[id]
	if !ok {
		return Request{}, false
	}
	return copyRequest(request), true
}

// Begin reserves the request for one upload. Any phone that proved the PIN
// may open the picker, but only one send can stage files through this code;
// a second send is refused while the first is uploading and after it finishes.
func (s *Store) Begin(id string) (Request, bool) {
	return s.BeginExpected(id, 0)
}

// BeginExpected also records how many photos the phone promised. The count is
// a hint until Finish: a truncated upload still reports what really landed.
func (s *Store) BeginExpected(id string, count int) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())

	request, ok := s.items[id]
	if !ok || request.Used || request.Sending {
		return Request{}, false
	}
	if count < 0 {
		count = 0
	}
	request.Sending = true
	request.Scanned = true
	request.Count = count
	request.Uploaded = 0
	// A large upload must not be swept away while its bytes are still
	// arriving. The QR deadline is extended only after the phone has proved
	// it may upload; a merely scanned code keeps its short deadline.
	request.ExpiresAt = time.Now().Add(s.openTTL)
	return copyRequest(request), true
}

// Lease extends a pending request while the PC is moving its files. Save can
// be slower than the QR lifetime when the destination is a network drive;
// the sweep must not delete the source mid-copy.
func (s *Store) Lease(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok {
		return false
	}
	request.ExpiresAt = time.Now().Add(s.openTTL)
	return true
}

// Reopen releases a reservation when the upload produced nothing, so the
// same QR can be tried again within its five minutes.
func (s *Store) Reopen(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if request, ok := s.items[id]; ok && !request.Used {
		request.Sending = false
		request.Uploaded = 0
		request.Count = 0
	}
}

// Progress records files already staged by the current upload. It never
// changes Files: those stay hidden until Finish so the PC cannot offer Save
// for a batch whose bytes are still arriving.
func (s *Store) Progress(id string, uploaded int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok || !request.Sending {
		return false
	}
	if uploaded < 0 {
		uploaded = 0
	}
	request.Uploaded = uploaded
	return true
}

// Finish spends the code and records what arrived.
func (s *Store) Finish(id string, files []File, count int) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok || !request.Sending {
		return Request{}, false
	}
	request.Sending = false
	request.Used = true
	request.Files = files
	request.Count = count
	request.Uploaded = count
	// The PC may take a while to review the photos. Pending files get the
	// same quiet grace as an opened picker; the QR deadline still applies.
	request.ExpiresAt = time.Now().Add(s.openTTL)
	return copyRequest(request), true
}

// Commit records the PC's save choice after the files have been placed in
// their final folder. It is separate from Finish so a failed move can leave
// the batch pending instead of silently marking it done.
func (s *Store) Commit(id string, files []File, count int) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok || !request.Used || request.Committed {
		return Request{}, false
	}
	request.Committed = true
	request.Files = files
	request.Count = count
	return copyRequest(request), true
}

// UpdateFiles records partial progress while the PC moves a batch into its
// destination. A retry can then see which files already landed and continue
// instead of trying to move them from a staging path that no longer exists.
func (s *Store) UpdateFiles(id string, files []File) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok || !request.Used || request.Committed {
		return false
	}
	request.Files = append([]File(nil), files...)
	return true
}

// Remove cancels a request, for the card's X.
func (s *Store) Remove(id string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	request, ok := s.items[id]
	if !ok {
		return Request{}, false
	}
	delete(s.items, id)
	return copyRequest(request), true
}

// Expired removes every request past its deadline.
func (s *Store) Expired() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.expireLocked(time.Now())
}

// Clear removes everything, for a session reset.
func (s *Store) Clear() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Request, 0, len(s.items))
	for id, request := range s.items {
		out = append(out, copyRequest(request))
		delete(s.items, id)
	}
	return out
}

// Len is the number of live requests.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.expireLocked(time.Now())
	return len(s.items)
}

func (s *Store) expireLocked(now time.Time) []Request {
	var out []Request
	for id, request := range s.items {
		if !now.Before(request.ExpiresAt) {
			out = append(out, copyRequest(request))
			delete(s.items, id)
		}
	}
	return out
}

func copyRequest(request *Request) Request {
	cloned := *request
	if len(request.Files) > 0 {
		cloned.Files = append([]File(nil), request.Files...)
	}
	if len(request.Devices) > 0 {
		cloned.Devices = make(map[string]struct{}, len(request.Devices))
		for device := range request.Devices {
			cloned.Devices[device] = struct{}{}
		}
	}
	return cloned
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
