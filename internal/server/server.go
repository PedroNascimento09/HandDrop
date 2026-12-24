package server

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/history"
	"github.com/PedroNascimento09/handdrop/internal/hotspot"
	"github.com/PedroNascimento09/handdrop/internal/inbox"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/trust"
	"github.com/PedroNascimento09/handdrop/internal/update"
	"github.com/PedroNascimento09/handdrop/internal/version"
)

// Version is kept as an alias for callers that already import server. The
// value comes from internal/version so the UI, release manifests and health
// endpoint cannot drift apart.
var Version = version.Version

const maxUpload = config.MaxUploadBytes

const deviceCookie = "handdrop_device"

// sessionCookie keeps the capability token out of browser storage after the
// first QR/PIN exchange. The query-token form remains for links and legacy
// clients, but same-origin fetch/XHR requests use this HttpOnly cookie.
const sessionCookie = "handdrop_session"

// attemptCookie identifies one browser's PIN budget even when several phones
// reach the PC through the same IP. It is deliberately separate from the
// trusted device cookie: it must exist before the PIN is known.
const attemptCookie = "handdrop_attempt"

// phoneCookie links one phone to this PC for remember_days. It is not a
// session cookie: it only allows sending photos into the destination folder.
const phoneCookie = "handdrop_phone"

type Server struct {
	cfg     config.Config
	cfgMu   sync.RWMutex
	session *session.Session
	store   *storage.Store
	trust   *trust.Store
	drops   *drops.Store
	inbox   *inbox.Store
	pairs   *pair.Store
	history *history.Store
	baseURL string
	baseMu  sync.RWMutex
	lanBase string
	direct  string

	// The direct Wi-Fi control is optional: tests and the non-Windows server
	// leave it nil, and the state endpoint still answers with an honest
	// unavailable status. The cached state is refreshed in the background so
	// an HTTP poll never waits for PowerShell to start.
	hotspotMu         sync.Mutex
	hotspotCtl        hotspot.Controller
	hotspotState      hotspot.Status
	hotspotChecked    time.Time
	hotspotRefreshing bool
	hotspotVersion    uint64
	// hotspotProbe checks that a new direct address accepts connections
	// before the window claims the link is ready. Tests leave it nil.
	hotspotProbe directProbe
	// directInviteCode is the Beam link invite for the live owned hotspot.
	// It is rebuilt on every start and never stored on disk.
	directInviteSSID string
	directInviteCode string
	tempDir          string
	tempMu           sync.RWMutex
	mux              *http.ServeMux
	// localRoutes records every loopback-only pattern at registration time,
	// so the test that proves they refuse foreign callers can walk the real
	// list instead of a copy that rots.
	localRoutes []string
	pinGuard    *pinAttempts
	// uploads caps how many bodies are written to disk at once. Two phones
	// sending at the same time is normal; twenty is a disk queue, and the
	// point of the cap is that the twentieth waits or is told to retry instead
	// of making every transfer slower.
	uploads chan struct{}
	// uploadWait is how long a batch waits for one of those slots before it is
	// refused. It is a field, not a constant, so a test can shorten it instead
	// of waiting twenty seconds for the same answer.
	uploadWait time.Duration
	// attemptSecret signs the per-phone attempt cookie so a client cannot mint
	// a fresh identity for every guess. It is never exposed to clients.
	attemptSecret []byte
	mu            sync.Mutex
	zipLocks      sync.Map
	// receiveMu serialises the PC's final Save of one staged phone batch.
	receiveMu sync.Mutex
	counter   int
	// pauseMu holds the aggregate the window published for the phone page.
	// It is opaque to the server: the desktop owns the drain rule.
	pauseMu     sync.Mutex
	pauseReport pauseReport

	// Photos sent through a linked phone wait here for the native tray to
	// ask about the clipboard. Local paths stay on loopback.
	phoneMu    sync.Mutex
	phoneFiles []phoneFile

	// resumeMu guards the chunked phone uploads: each in-flight file has a
	// temporary copy on disk, so a dropped Wi-Fi resumes from the last byte
	// instead of sending the whole file again.
	resumeMu   sync.Mutex
	resumeSess map[string]*resumeSession

	// These two are changed at runtime from the PC's Settings drawer. The
	// rest of the configuration is loaded once at start.
	security    atomic.Bool
	receiveZip  atomic.Bool
	autoSave    atomic.Bool
	https       atomic.Bool
	updateCheck atomic.Bool
	// httpsActive records whether this running listener actually serves TLS.
	// The Settings switch can ask for HTTPS while the listener stays plain
	// HTTP until the next restart, and /api/state reports both values.
	httpsActive atomic.Bool

	// hotkeyUpdater lets the Windows tray re-register shortcuts without a
	// restart. It is nil in a browser-only build, where the config is still
	// saved for the next native launch.
	hotkeyMu      sync.RWMutex
	hotkeyUpdater func(send, receive string) error
	// hotkeySuspender temporarily removes the global hotkeys while the window
	// records a new combination. Without this, Windows swallows the very keys
	// the recorder is waiting for.
	hotkeySuspender func(paused bool)
	// startupSyncer writes or removes the Windows sign-in entry. It is nil
	// outside the native Windows build, where the config is still saved.
	startupMu     sync.Mutex
	startupSyncer func(on bool) error
	// contextMenuSyncer writes or removes the Explorer right-click entry. It
	// is nil outside the native Windows build, where the config is still saved.
	contextMenuMu     sync.Mutex
	contextMenuSyncer func(on bool) error

	// updateMu guards the last GitHub release check and the installer the
	// window has downloaded. The release itself is fetched by WatchUpdates in
	// the background; the window only reads it and polls the progress.
	updateMu               sync.RWMutex
	updateRelease          *update.Info
	updateProgress         update.Progress
	updateInstaller        string
	updateInstallerVersion string
	updateError            string
	updateApplyMu          sync.Mutex

	// discoveryNote is the human explanation shown when mDNS could not bind
	// UDP 5353. It never disables the QR/direct URL path; it only tells the
	// user why automatic discovery is unavailable.
	discoveryMu   sync.RWMutex
	discoveryNote string

	// PC to PC: incoming offers and pairings, the nearby PC list and the
	// batches this PC is currently sending.
	beam       *beam.Store
	beamMu     sync.Mutex
	outbound   map[string]*outboundBeam
	peersMu    sync.RWMutex
	peers      []discovery.Service
	peerFinder func() ([]discovery.Service, error)
	// Beam link: PCs that joined this PC's private hotspot, and the host this
	// PC joined. Both live only in memory for the current session.
	linkMu       sync.Mutex
	linkPeers    map[string]discovery.Service
	linkUpstream *beamLinkUpstream
	linkJoining  bool
	linkJoin     func(context.Context, hotspot.Invite) error
	linkLeave    func(context.Context, string) error
}

type phoneFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

func New(cfg config.Config, sess *session.Session, store *storage.Store, trusted *trust.Store, pairs *pair.Store, baseURL string) *Server {
	if pairs == nil {
		pairs, _ = pair.New("", time.Duration(cfg.RememberDays)*24*time.Hour)
	}

	tempDir, err := os.MkdirTemp("", "handdrop-share-*")
	if err != nil {
		tempDir = filepath.Join(os.TempDir(), "handdrop-share")
		os.MkdirAll(tempDir, 0o700)
	}

	s := &Server{
		cfg:          cfg,
		session:      sess,
		store:        store,
		trust:        trusted,
		drops:        drops.New(cfg.DropTTL()),
		history:      history.New(historyPath(tempDir)),
		inbox:        inbox.New(cfg.DropTTL()),
		pairs:        pairs,
		baseURL:      strings.TrimRight(baseURL, "/"),
		lanBase:      strings.TrimRight(baseURL, "/"),
		direct:       "",
		hotspotProbe: waitForDirectReachable,
		hotspotState: hotspot.Status{
			Available: false,
			State:     hotspot.Unavailable,
			Note:      "Direct Wi-Fi is available in the Windows app.",
		},
		tempDir:    tempDir,
		pinGuard:   newPINAttempts(),
		uploads:    make(chan struct{}, maxConcurrentUploads),
		uploadWait: defaultUploadWait,
		outbound:   make(map[string]*outboundBeam),
		resumeSess: make(map[string]*resumeSession),
		linkPeers:  make(map[string]discovery.Service),
		linkJoin:   hotspot.Join,
		linkLeave:  hotspot.Leave,
	}
	if beamStore, err := beam.Open("", 0); err == nil {
		s.beam = beamStore
	}
	s.attemptSecret = make([]byte, 32)
	if _, err := rand.Read(s.attemptSecret); err != nil {
		s.attemptSecret = []byte(drops.NewID() + drops.NewID())
	}
	if store != nil {
		store.SetPreviewDir(filepath.Join(tempDir, "previews"))
	}
	chosenPIN := cfg.PINSet()
	if cfg.SecurityPINHash != "" {
		sess.SetPinHash(cfg.SecurityPINSalt, cfg.SecurityPINHash)
	} else if config.ValidPIN(cfg.SecurityPIN) {
		// Migrate a legacy plaintext config in memory. The next Save writes
		// only the salted hash; keeping the plaintext here lets the current
		// process continue to answer the PIN until that save happens.
		sess.SetPin(cfg.SecurityPIN)
		if salt, hash, err := config.HashPIN(cfg.SecurityPIN); err == nil {
			cfg.SecurityPINSalt, cfg.SecurityPINHash = salt, hash
		}
	}
	cfg.SecurityPIN = ""
	// An old config can say Security mode is on without a chosen PIN (the
	// old build generated one in memory). That combination has no way in:
	// the PIN is no longer displayed, so start with the gate open until the
	// owner chooses one in Settings.
	if cfg.SecurityMode && !chosenPIN {
		cfg.SecurityMode = false
	}
	s.security.Store(cfg.SecurityMode)
	s.receiveZip.Store(cfg.ReceiveZip)
	s.autoSave.Store(cfg.AutoSave)
	s.https.Store(cfg.HTTPS)
	s.updateCheck.Store(!cfg.DisableUpdateCheck)

	mux := http.NewServeMux()
	// local() writes through the same mux, so it must exist first.
	s.mux = mux

	s.routes(mux)

	return s
}

func (s *Server) Handler() http.Handler {
	return withHeaders(withCompression(s.languageCookie(s.mux)))
}

// languageCookie seeds the phone's language from Accept-Language once; the
// page's own switch then owns it in localStorage and in this cookie. The
// server never guesses again after the person has chosen.
func (s *Server) languageCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The language endpoint sets the new value itself; seeding here too
		// would send two Set-Cookie headers for the same name.
		if _, err := r.Cookie("hd_lang"); err != nil && r.URL.Path != "/api/language" {
			s.cfgMu.RLock()
			configured := s.cfg.Language
			s.cfgMu.RUnlock()
			lang := configured
			if lang == "" {
				lang = config.MatchLanguage(r.Header.Get("Accept-Language"))
			}
			if lang == "" {
				lang = "en"
			}
			// codeql[go/cookie-secure-not-set]
			s.putCookie(w, &http.Cookie{
				Name: "hd_lang", Value: lang, Path: "/", MaxAge: 60 * 60 * 24 * 365,
				SameSite: http.SameSiteLaxMode,
			})
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Close() error {
	// A direct network exists only for this HandDrop run. Stop it before the
	// server disappears so a closed app does not leave a Wi-Fi network behind.
	s.stopOwnedHotspot()
	// Join any preview workers before removing the temporary directory they
	// write into; otherwise a shutdown can race the cache and leave it behind.
	if s.store != nil {
		s.store.StopPreviews()
	}
	s.drops.Clear()
	s.inbox.Clear()
	return os.RemoveAll(s.tempDir)
}

func (s *Server) TrustedDevices() int {
	return s.trust.Count()
}

func (s *Server) shareURL() string {
	return s.base() + "/?t=" + url.QueryEscape(s.session.Token())
}

// PhoneURL is the authorized page a phone gets from the QR code. The
// terminal banner prints it as a scannable code for headless setups.
func (s *Server) PhoneURL() string {
	return s.shareURL()
}

func (s *Server) receiveURL(id string) string {
	return s.base() + "/r/" + url.PathEscape(id)
}

func (s *Server) base() string {
	s.baseMu.RLock()
	defer s.baseMu.RUnlock()
	return s.baseURL
}

// SetHTTPSActive records whether the listener was started with TLS. The
// window reads it through /api/state to explain when the switch has not taken
// effect yet.
func (s *Server) SetHTTPSActive(active bool) {
	s.httpsActive.Store(active)
}

// scheme is the URL scheme of the base address the server hands out.
func (s *Server) scheme() string {
	if strings.HasPrefix(s.base(), "https://") {
		return "https"
	}
	return "http"
}

// putCookie writes a cookie and marks it Secure whenever the running listener
// serves TLS. Plain-HTTP LAN sessions must keep working, so Secure follows the
// real connection instead of the HTTPS preference.
func (s *Server) putCookie(w http.ResponseWriter, cookie *http.Cookie) {
	if s.httpsActive.Load() {
		cookie.Secure = true
	}
	http.SetCookie(w, cookie)
}

// SetHotkeyUpdater wires the Windows tray into the Settings handler. Calls
// happen before a settings save, so an occupied shortcut is reported instead
// of silently persisting a binding that never took effect.
func (s *Server) SetHotkeyUpdater(updater func(send, receive string) error) {
	s.hotkeyMu.Lock()
	s.hotkeyUpdater = updater
	s.hotkeyMu.Unlock()
}

// SetStartupSyncer wires the Windows sign-in entry. handleSettings calls it
// before saving, so a refused registry write leaves the switch where it was.
func (s *Server) SetStartupSyncer(sync func(on bool) error) {
	s.startupMu.Lock()
	s.startupSyncer = sync
	s.startupMu.Unlock()
}

func (s *Server) syncStartup(on bool) error {
	s.startupMu.Lock()
	sync := s.startupSyncer
	s.startupMu.Unlock()
	if sync == nil {
		return nil
	}
	return sync(on)
}

// SetContextMenuSyncer wires the Explorer right-click entry. handleSettings
// calls it before saving, so a refused registry write leaves the switch where
// it was.
func (s *Server) SetContextMenuSyncer(sync func(on bool) error) {
	s.contextMenuMu.Lock()
	s.contextMenuSyncer = sync
	s.contextMenuMu.Unlock()
}

func (s *Server) syncContextMenu(on bool) error {
	s.contextMenuMu.Lock()
	sync := s.contextMenuSyncer
	s.contextMenuMu.Unlock()
	if sync == nil {
		return nil
	}
	return sync(on)
}

// SetHotkeySuspender wires the temporary unregister used while the shortcut
// recorder is open. It is optional: browser-only builds simply keep their
// shortcuts registered.
func (s *Server) SetHotkeySuspender(suspender func(paused bool)) {
	s.hotkeyMu.Lock()
	s.hotkeySuspender = suspender
	s.hotkeyMu.Unlock()
}

func (s *Server) suspendHotkeys(paused bool) {
	s.hotkeyMu.RLock()
	suspender := s.hotkeySuspender
	s.hotkeyMu.RUnlock()
	if suspender != nil {
		suspender(paused)
	}
}

func (s *Server) updateHotkeys(send, receive string) error {
	s.hotkeyMu.RLock()
	updater := s.hotkeyUpdater
	s.hotkeyMu.RUnlock()
	if updater == nil {
		return nil
	}
	return updater(send, receive)
}

// SetBaseURL refreshes the address used by new QR codes after a Wi-Fi or VPN
// change. Existing links keep the old address until they expire. While a
// direct hotspot is active this records the LAN address for later but keeps
// the direct URL pinned, because that is the address the waiting phone needs.
func (s *Server) SetBaseURL(value string) {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	if value == "" {
		return
	}
	s.baseMu.Lock()
	s.lanBase = value
	if s.direct == "" {
		s.baseURL = value
	}
	s.baseMu.Unlock()
}

// HotspotActive reports whether the QR address is currently pinned to the
// HandDrop hotspot. The network watcher keeps updating the LAN address in the
// background but must not overwrite a direct link while a phone is joining it.
func (s *Server) HotspotActive() bool {
	s.baseMu.RLock()
	defer s.baseMu.RUnlock()
	return s.direct != ""
}

func (s *Server) setDirectBase(base string) {
	s.baseMu.Lock()
	s.direct = base
	s.baseURL = base
	s.baseMu.Unlock()
}

func (s *Server) clearDirectBase() {
	s.baseMu.Lock()
	if s.direct != "" {
		s.direct = ""
		s.baseURL = s.lanBase
	}
	s.baseMu.Unlock()
}

// SetDiscoveryNote publishes the current mDNS explanation to /api/state and
// the native Settings pane. An empty note means discovery is working.
func (s *Server) SetDiscoveryNote(note string) {
	s.discoveryMu.Lock()
	s.discoveryNote = strings.TrimSpace(note)
	s.discoveryMu.Unlock()
}

func (s *Server) discoveryStatus() string {
	s.discoveryMu.RLock()
	defer s.discoveryMu.RUnlock()
	return s.discoveryNote
}

// receiveFolder is the remembered destination for phone-to-PC batches. An
// empty setting means the normal Downloads/HandDrop transfer folder.
func (s *Server) receiveFolder() string {
	s.cfgMu.RLock()
	folder := strings.TrimSpace(s.cfg.ReceiveFolder)
	s.cfgMu.RUnlock()
	if folder == "" {
		return s.store.Root()
	}
	return folder
}

// phoneFolder is the destination a linked phone chose in Settings -> Phones.
// An empty answer means the phone saves into the normal destination folder.
func (s *Server) phoneFolder(deviceID string) string {
	if deviceID == "" {
		return ""
	}
	s.cfgMu.RLock()
	folder := strings.TrimSpace(s.cfg.PhoneFolders[deviceID])
	s.cfgMu.RUnlock()
	return folder
}

// phoneFoldersPayload is the window's copy of the per-phone folders: only the
// phones that have their own folder, so a phone without one keeps the default.
func (s *Server) phoneFoldersPayload() map[string]string {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	out := make(map[string]string, len(s.cfg.PhoneFolders))
	for id, folder := range s.cfg.PhoneFolders {
		if strings.TrimSpace(folder) != "" {
			out[id] = folder
		}
	}
	return out
}

// saveReceivePreference records a folder chosen in the native dialog. It is
// called only from a successful pick or a successful save, never just by
// showing a dialog.
func (s *Server) saveReceivePreference(folder string, zip bool) error {
	s.cfgMu.Lock()
	if folder != "" {
		s.cfg.ReceiveFolder = folder
	}
	s.cfg.ReceiveZip = zip
	cfg := s.cfg
	err := cfg.Save()
	s.cfgMu.Unlock()
	if err == nil {
		s.receiveZip.Store(zip)
	}
	return err
}
