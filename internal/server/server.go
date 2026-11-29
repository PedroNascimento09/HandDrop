package server

import (
	"crypto/rand"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PedroNascimento09/handdrop"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/drops"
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

func init() {
	// Go's built-in mime table predates .webmanifest; without this the
	// manifest is served as text/plain and browsers ignore the link.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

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
	tempDir      string
	tempMu       sync.RWMutex
	mux          *http.ServeMux
	guard        *limiter
	pinGuard     *pinAttempts
	// attemptSecret signs the per-phone attempt cookie so a client cannot mint
	// a fresh identity for every guess. It is never exposed to clients.
	attemptSecret []byte
	mu            sync.Mutex
	zipLocks      sync.Map
	// receiveMu serialises the PC's final Save of one staged phone batch.
	receiveMu sync.Mutex
	counter   int

	// Photos sent through a linked phone wait here for the native tray to
	// ask about the clipboard. Local paths stay on loopback.
	phoneMu    sync.Mutex
	phoneFiles []phoneFile

	// These two are changed at runtime from the PC's Settings drawer. The
	// rest of the configuration is loaded once at start.
	security   atomic.Bool
	receiveZip atomic.Bool

	// hotkeyUpdater lets the Windows tray re-register shortcuts without a
	// restart. It is nil in a browser-only build, where the config is still
	// saved for the next native launch.
	hotkeyMu      sync.RWMutex
	hotkeyUpdater func(send, receive string) error
	// hotkeySuspender temporarily removes the global hotkeys while the window
	// records a new combination. Without this, Windows swallows the very keys
	// the recorder is waiting for.
	hotkeySuspender func(paused bool)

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
		tempDir:  tempDir,
		guard:    newLimiter(),
		pinGuard: newPINAttempts(),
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

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /icon.svg", s.handleIcon)
	mux.HandleFunc("GET /icon.png", s.handleIconPNG)
	mux.HandleFunc("GET /hand.png", s.handleHand)
	mux.HandleFunc("GET /theme.css", s.handleThemeCSS)
	mux.HandleFunc("GET /theme.js", s.handleThemeJS)
	mux.HandleFunc("GET /fonts/newsreader.woff2", s.handleFont("newsreader.woff2"))
	mux.HandleFunc("GET /fonts/newsreader-italic.woff2", s.handleFont("newsreader-italic.woff2"))
	mux.HandleFunc("GET /api/session", s.handleSession)
	mux.HandleFunc("POST /api/pin", s.handlePin)
	mux.HandleFunc("POST /api/forget", s.handleForget)
	mux.HandleFunc("GET /api/files", s.handleFiles)
	mux.HandleFunc("GET /api/share", s.handleShare)
	mux.HandleFunc("POST /api/upload", s.handleUpload)
	mux.HandleFunc("GET /f/{id}", s.handleFile)
	mux.HandleFunc("GET /qr.png", s.localOnly(s.handleQR))

	mux.HandleFunc("GET /api/state", s.localOnly(s.handleState))
	mux.HandleFunc("POST /api/hotspot/start", s.localOnly(s.handleHotspotStart))
	mux.HandleFunc("POST /api/hotspot/stop", s.localOnly(s.handleHotspotStop))
	mux.HandleFunc("GET /api/hotspot/wifi.png", s.localOnly(s.handleHotspotWiFiQR))
	mux.HandleFunc("POST /api/keepalive", s.localOnly(s.handleKeepAlive))
	mux.HandleFunc("GET /api/diagnostics", s.localOnly(s.handleDiagnostics))
	mux.HandleFunc("POST /api/settings", s.localOnly(s.handleSettings))
	mux.HandleFunc("POST /api/hotkeys/pause", s.localOnly(s.handleHotkeysPause))
	mux.HandleFunc("POST /api/hotkeys/resume", s.localOnly(s.handleHotkeysResume))
	mux.HandleFunc("POST /api/update/check", s.localOnly(s.handleUpdateCheck))
	mux.HandleFunc("POST /api/update/apply", s.localOnly(s.handleUpdateApply))
	mux.HandleFunc("GET /api/update/progress", s.localOnly(s.handleUpdateProgress))
	mux.HandleFunc("POST /api/update/restart", s.localOnly(s.handleUpdateRestart))
	mux.HandleFunc("POST /api/share/upload", s.localOnly(s.handleShareUpload))
	mux.HandleFunc("POST /api/share/reset", s.localOnly(s.handleShareReset))
	mux.HandleFunc("GET /api/received", s.localOnly(s.handleReceived))
	mux.HandleFunc("POST /api/received/warm", s.localOnly(s.handleReceivedWarm))
	mux.HandleFunc("POST /api/received/clear", s.localOnly(s.handleClearReceived))
	mux.HandleFunc("POST /api/received/open", s.localOnly(s.handleOpenFolder))
	mux.HandleFunc("POST /api/received/{id}/open", s.localOnly(s.handleReceivedAction))
	mux.HandleFunc("POST /api/received/{id}/reveal", s.localOnly(s.handleReceivedAction))
	mux.HandleFunc("POST /api/logs/open", s.localOnly(s.handleOpenLog))
	mux.HandleFunc("GET /received/{id}", s.localOnly(s.handleReceivedFile))

	// One QR per screenshot, not one per session: the tray uploads through
	// /api/drop and the popup draws the returned link.
	mux.HandleFunc("POST /api/drop", s.localOnly(s.handleDropCreate))
	mux.HandleFunc("DELETE /api/drop/{id}", s.localOnly(s.handleDropDelete))
	mux.HandleFunc("GET /d/{id}", s.handleDropPage)
	mux.HandleFunc("POST /d/{id}/scan", s.handleDropScan)
	mux.HandleFunc("POST /d/{id}/unlock", s.handleDropUnlock)
	mux.HandleFunc("GET /api/drop/{id}/status", s.localOnly(s.handleDropStatus))
	mux.HandleFunc("GET /d/{id}/state", s.handleDropState)
	mux.HandleFunc("GET /d/{id}/photo", s.handleDropPhoto)
	mux.HandleFunc("GET /d/{id}/zip", s.handleDropZip)
	mux.HandleFunc("GET /d/{id}/qr.png", s.handleDropQR)
	mux.HandleFunc("POST /d/{id}/claim", s.handleDropClaim)
	mux.HandleFunc("POST /d/{id}/done", s.handleDropDone)
	mux.HandleFunc("POST /d/{id}/discard", s.handleDropDiscard)
	mux.HandleFunc("GET /drop.css", s.handleDropAsset("drop.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /drop.js", s.handleDropAsset("drop.js", "text/javascript; charset=utf-8"))

	// Phone to PC: the PC opens a disposable receive code, the phone scans
	// it and sends straight into the destination folder. One use, no PIN.
	mux.HandleFunc("POST /api/receive", s.localOnly(s.handleReceiveCreate))
	mux.HandleFunc("DELETE /api/receive/{id}", s.localOnly(s.handleReceiveCancel))
	mux.HandleFunc("GET /api/receive/{id}", s.localOnly(s.handleReceiveState))
	mux.HandleFunc("GET /api/receive/{id}/events", s.localOnly(s.handleReceiveEvents))
	mux.HandleFunc("GET /api/receive/{id}/qr.png", s.localOnly(s.handleReceiveQR))
	mux.HandleFunc("GET /api/receive/{id}/preview", s.localOnly(s.handleReceivePreview))
	mux.HandleFunc("POST /api/receive/{id}/save", s.localOnly(s.handleReceiveSave))
	mux.HandleFunc("POST /api/receive/{id}/discard", s.localOnly(s.handleReceiveDiscard))
	mux.HandleFunc("POST /api/folder", s.localOnly(s.handleFolderPick))
	mux.HandleFunc("POST /api/security/pin", s.localOnly(s.handleSecurityPIN))
	mux.HandleFunc("GET /r/{id}", s.handleReceivePage)
	mux.HandleFunc("POST /r/{id}/scan", s.handleReceiveScan)
	mux.HandleFunc("POST /r/{id}/unlock", s.handleReceiveUnlock)
	mux.HandleFunc("GET /r/{id}/state", s.handleReceivePageState)
	mux.HandleFunc("POST /r/{id}/send", s.handleReceiveSend)
	mux.HandleFunc("GET /receive.css", s.handleReceiveAsset("receive.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /receive.js", s.handleReceiveAsset("receive.js", "text/javascript; charset=utf-8"))

	// A phone that completed a receive code is linked to this PC. The stable
	// /phone page then sends without a new QR or PIN; the receive QR remains
	// the guest door and the only way to create a new link.
	mux.HandleFunc("GET /phone", s.handlePhonePage)
	mux.HandleFunc("GET /phone.css", s.handlePhoneAsset("phone.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /phone.js", s.handlePhoneAsset("phone.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /phone.webmanifest", s.handlePhoneManifest)
	mux.HandleFunc("GET /api/phone", s.handlePhoneInfo)
	mux.HandleFunc("POST /api/phone/upload", s.handlePhoneUpload)
	mux.HandleFunc("POST /api/phone/forget", s.handlePhoneForget)
	mux.HandleFunc("GET /api/phone/inbox", s.localOnly(s.handlePhoneInbox))
	mux.HandleFunc("GET /api/pairs", s.localOnly(s.handlePairs))
	mux.HandleFunc("DELETE /api/pairs/{id}", s.localOnly(s.handlePairDelete))

	if mobile, err := fs.Sub(handdrop.MobileFS, "frontend/mobile"); err == nil {
		mux.Handle("GET /", http.FileServer(http.FS(mobile)))
	}

	s.mux = mux
	return s
}

func (s *Server) Handler() http.Handler {
	return withHeaders(withCompression(s.mux))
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

// SetHotkeyUpdater wires the Windows tray into the Settings handler. Calls
// happen before a settings save, so an occupied shortcut is reported instead
// of silently persisting a binding that never took effect.
func (s *Server) SetHotkeyUpdater(updater func(send, receive string) error) {
	s.hotkeyMu.Lock()
	s.hotkeyUpdater = updater
	s.hotkeyMu.Unlock()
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
