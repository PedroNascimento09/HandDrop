//go:build windows

package appui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

// The window paints itself with GDI: no WebView2, no Chromium, no renderer
// process. Each pane does what the browser UI does, by calling the same
// loopback endpoints: Send makes a drop, Receive makes a receive code, and
// Settings writes the same preferences.

const (
	// The default window is exactly one design frame, so a 100% display gets
	// the layout at its authored size.
	windowW = designWidth
	windowH = designHeight

	wmDestroy       = 0x0002
	wmSetIcon       = 0x0080
	wmNCCalcSize    = 0x0083
	wmNCHitTest     = 0x0084
	wmNCActivate    = 0x0086
	wmNCPaint       = 0x0085
	wmClose         = 0x0010
	wmSize          = 0x0005
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmKeyDown       = 0x0100
	wmSysKeyDown    = 0x0104
	wmSysChar       = 0x0106
	wmChar          = 0x0102
	wmLButtonUp     = 0x0202
	wmMouseMove     = 0x0200
	wmMouseWheel    = 0x020A
	wmDropFiles     = 0x0233
	wmApp           = 0x8000

	wmAppRefresh  = wmApp + 1
	wmAppEntrance = wmApp + 6
	wmTimer       = 0x0113

	// wmAppDpiHook is how a probe asks for a display change: Windows refuses
	// to deliver a WM_DPICHANGED it did not send itself, so the request comes
	// in as a private message and the window hands itself the real one.
	wmAppDpiHook = wmApp + 5

	// The caption is ours: a borderless top-level window with a sizing frame.
	// WM_NCCALCSIZE gives the whole window to the client, and WM_NCHITTEST
	// re-creates the resize edges and the drag strip the caption used to give.
	wsPopup        = 0x80000000
	wsThickFrame   = 0x00040000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsSysMenu      = 0x00080000
	wsClipSiblings = 0x04000000
	windowStyle    = wsPopup | wsThickFrame | wsMinimizeBox | wsMaximizeBox | wsSysMenu | wsClipSiblings
	wsVisible      = 0x10000000
	cwUseDefault   = 0x80000000

	swHide       = 0
	swShowNormal = 1
	swShow       = 5
	swRestore    = 9
	swMinimize   = 6
	swMaximize   = 3

	htClient      = 1
	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	iconSmall = 0
	iconBig   = 1

	idcArrow = 32512
	idcHand  = 32649

	defaultCharSet = 1
	clearType      = 5
	fwNormal       = 400
	fwSemibold     = 600
	fwBold         = 700

	dtLeft        = 0x00000000
	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
	dtSingleLine  = 0x00000020
	dtRight       = 0x00000002
	dtWordBreak   = 0x00000010
	dtEndEllipse  = 0x00008000
	dtCalcRect    = 0x00000400
	dtNoPrefix    = 0x00080000
	srccopy       = 0x00CC0020
	qrSize        = 768
	contentMargin = 32
	nullBrush     = 5
	vkBack        = 0x08
	vkTab         = 0x09
	vkReturn      = 0x0D
	vkShift       = 0x10
	vkControl     = 0x11
	vkMenu        = 0x12
	vkEscape      = 0x1B
	vkSpace       = 0x20
	vkPrior       = 0x21
	vkNext        = 0x22
	vkEnd         = 0x23
	vkHome        = 0x24
	vkLeft        = 0x25
	vkUp          = 0x26
	vkRight       = 0x27
	vkR           = 0x52
	vkDown        = 0x28
	vkLShift      = 0xA0
	vkRShift      = 0xA1
	vkLControl    = 0xA2
	vkRControl    = 0xA3
	vkLMenu       = 0xA4
	vkRMenu       = 0xA5
	vkLWin        = 0x5B
	vkRWin        = 0x5C
)

// pane is the visible section of the window. Home is the zero value on
// purpose: a fresh window opens on the cards, never on a tool.
type pane int

const (
	paneHome pane = iota
	paneSend
	paneReceive
	panePC
	paneDirect
	paneSettings
)

func (p pane) name() string {
	switch p {
	case paneSend:
		return "Send"
	case paneReceive:
		return "Receive"
	case panePC:
		return "PC"
	case paneDirect:
		return "Direct"
	case paneSettings:
		return "Settings"
	default:
		return "Home"
	}
}

// Options describe the window to open. BaseURL is the running server, e.g.
// http://127.0.0.1:8778.
type Options struct {
	Title   string
	BaseURL string
	Width   int
	Height  int
	Theme   string
	// SavedWidth and SavedHeight are the physical pixels the window was left
	// at. SavedX and SavedY are its screen position; zero means the centred
	// default.
	SavedWidth  int
	SavedHeight int
	SavedX      int
	SavedY      int
}

// ErrUnsupported is returned on systems without a native window.
var ErrUnsupported = errors.New("a native window is not available on this system")

// Window is the app's own window.
type Window struct {
	mu    sync.Mutex
	state snapshot

	send    *drop
	receive *request
	// pauseLedger keeps completed work in a paused episode, so a finished
	// direction cannot make the aggregate percentage fall.
	pauseLedger drainLedger
	// pauseSeq orders the reports sent to the phone page; pausePosted skips
	// an unchanged report without inventing a second state source.
	pauseSeq        uint64
	pausePosted     bool
	lastPauseReport pauseReport
	pausePostMu     sync.Mutex

	qr *frame

	// thumbs are keyed by received file ID, not by cursor position. The list
	// can scroll, poll, or gain new arrivals without making an old image appear
	// on a different photo's row.
	receivedThumbs   map[string]*frame
	receivedPreview  map[string]receivedPreviewState
	receivedInflight map[string]bool
	receivedSel      string
	receivedScroll   int
	receivedDir      int8
	receivedIndex    map[string]int
	receivedIndexLen int
	receivedPruneAt  int
	receivedPruneFor int
	receivedShimmer  uint8
	shimmerTicking   bool

	// Motion: the tab slide and the success pulse share one 16ms clock that
	// stops itself the moment nothing is animating.
	phonesOpen   bool
	slide        float64
	successPulse float64
	motionOn     bool
	motionPrimed bool
	lastReceived int

	arrivalsBox     rect
	arrivalsVisible int
	arrivalsTotal   int
	// PC-to-PC send choice: chosen PCs waiting for files, the multi-PC picker
	// and the incoming offer card.
	beamTargets  []peerInfo
	beamZip      bool
	beamDrop     []dropItem
	beamBusy     string
	lastOffer    string
	beamPicker   bool
	beamLink     bool
	beamPick     map[string]bool
	beamPickPage int

	qrFor        string
	qrBase       string
	recvQR       *frame
	recvID       string
	hotspotQR    *frame
	hotspotQRFor string
	// qrZoom is the inline code-size offset from the default 260 px (-1, 0,
	// +1), and qrFull opens the clean full-window code over the pane.
	qrZoom int
	qrFull bool

	// stateETag is the last /api/state validator. Sending it back keeps an
	// idle window from downloading and decoding the same JSON every second.
	stateETag string

	base string
	// theme is the last theme the window knows, used before the first state
	// fetch and whenever the server cannot answer. Without it a failed launch
	// paints the light room even though the user saved dark.
	theme string
	pane  pane
	// homeFocus is the keyboard focus slot on the Home cards: 0 none, then
	// 1 phone, 2 another PC, 3 PC on another Wi-Fi, 4 phone on another Wi-Fi,
	// 5 from your phone.
	homeFocus int
	// The tutorial prompt is answered per open code: doneSend and doneReceive
	// hold the code id whose row was already shown, so a new code offers the
	// guide again while a dismissed row never comes back on the same one.
	tutorialOpen        bool
	tutorialKind        string
	tutorialID          string
	tutorialDoneSend    string
	tutorialDoneReceive string
	// welcomeShown keeps the one-time onboarding write from repeating.
	welcomeShown bool
	pin          string
	// pinEditing shows the six-box PIN editor; the row that opens it is the
	// only thing visible while it is closed. pinInvalid turns the editor red
	// when the PIN was asked for and is not six digits yet.
	pinEditing bool
	pinInvalid bool
	// nameEditing is the inline PC-name field in Settings. It takes the same
	// keys as the PIN editor, but accepts any printable character up to 32.
	nameEditing bool
	nameInput   string
	nameInvalid bool
	// noteOpen is the Send pane's text-or-link card. It is modal for the pane:
	// the drop sheet behind it is not clickable while the note is typed.
	noteOpen    bool
	noteInput   string
	noteInvalid bool
	noteError   string
	noteSending bool
	// settingsScroll is the Settings page offset in design units, and
	// settingsMax the largest offset the last paint measured. The page is the
	// only pane that can scroll as a whole; every other pane fits its box.
	settingsScroll int
	settingsMax    int
	// settingsNav maps each Settings category to the scroll offset that puts
	// its card at the top of the viewport. The last paint measures it, so a
	// click on the sidebar lands on the same place a resize would.
	settingsNav map[string]int
	// settingsFocus is the id of the Settings control the keyboard is on, or
	// empty when the pointer owns the page. It is only ever one of the
	// controls the last paint recorded and drew.
	settingsFocus string
	// quitting is set by Close so the X button and the tray's Quit share one
	// door: X hides when close_to_tray is on, Quit always destroys the window.
	quitting bool
	// activityKind, activityAt, activitySent and activityRate are the sampler
	// behind the tab-row status line while a transfer is in flight.
	activityKind string
	activityAt   time.Time
	activitySent int64
	activityRate float64

	// regions names parts of the last frame that are not click targets, for
	// the layout dump tools/hdprobe reads. lastZoom, clientW and clientH travel
	// with it so a caller can turn design units into client pixels.
	regions  map[string]rect
	lastZoom float64
	clientW  int32
	clientH  int32
	// recording is the shortcut row waiting for keys: "send", "receive" or
	// empty when nothing is listening.
	recording string
	recordSeq uint64
	// updatePrompt is the one modal the window owns. updateDismissed remembers
	// the release the user put off, so the same version does not reopen on every
	// state poll.
	updatePrompt    bool
	updateDismissed string
	updateFor       string
	updateState     downloadState
	updatePolling   bool
	hotspotPrompt   bool
	// langMenuOpen is the dropdown under the masthead's language chip, and
	// langFocus is the row the keyboard is on (-1 when the pointer opened it).
	langMenuOpen bool
	langFocus    int
	noticeBad    bool
	notice       string
	busy         string
	// toast is the short confirmation over the page when the phone ends its
	// side of a transfer. One message, three seconds, and a cross that closes
	// it early: it is not a notification centre.
	toast     string
	toastTill time.Time

	hwnd  syscall.Handle
	once  sync.Once
	done  chan struct{}
	stop  chan struct{}
	fonts windowFonts
	hits  []hotspot
	hover string

	// dpi is the monitor scale this window draws at; fontScale is the zoom
	// the current font handles were cut for. surface is the frame buffer.
	// forced overrides dpi when someone asks for a specific scale by hand.
	dpi       int32
	forced    float64
	fontScale float64
	surface   *surface

	// lastClient is the client the last frame was composed for. Click maths
	// uses it when there is no window yet (the off-screen frames) and when it
	// must agree with the frame the user is looking at.
	lastClient rect

	// cornerMode is 0 until the window knows whether DWM can round it, 1 when
	// DWM owns the corners and 2 when a window region is the fallback.
	cornerMode int
	decorTheme string

	// The entrance is a short fade-and-lift after the first launch and after
	// the tray restores the window. It is driven by the window's own timer, so
	// the paint thread and the animation can never disagree about the frame.
	entranceActive bool
	entranceFrame  int
	entranceTarget rect
	entranceLift   int32
	// moved is set as soon as the user starts dragging the window. Windows'
	// initial WM_DPICHANGED can arrive after the entrance and carry a suggested
	// rectangle that is not where the user expects the window; until a drag,
	// the window keeps its own centred position and only adopts the new scale.
	moved bool
	// savedW, savedH, savedX and savedY keep a drag from writing the same
	// placement twice.
	savedW int32
	savedH int32
	savedX int32
	savedY int32

	fast *http.Client
}

// snapshot is what /api/state reports, narrowed to the fields the window uses.
type snapshot struct {
	PC               string            `json:"pc"`
	Version          string            `json:"version"`
	LocalBuild       bool              `json:"local_build"`
	PinSet           bool              `json:"pin_set"`
	SecurityMode     bool              `json:"security_mode"`
	ReceiveZip       bool              `json:"receive_zip"`
	AutoSave         bool              `json:"auto_save"`
	HTTPS            bool              `json:"https"`
	HTTPSActive      bool              `json:"https_active"`
	CheckUpdates     bool              `json:"check_updates"`
	StartWithWindows bool              `json:"start_with_windows"`
	CloseToTray      bool              `json:"close_to_tray"`
	ContextMenu      bool              `json:"context_menu"`
	PhoneFolders     map[string]string `json:"phone_folders"`
	Theme            string            `json:"theme"`
	Language         string            `json:"language"`
	LastPane         string            `json:"last_pane"`
	Paused           bool              `json:"paused"`
	Onboarded        bool              `json:"onboarded"`
	Address          string            `json:"address"`
	URL              string            `json:"url"`
	Folder           string            `json:"folder"`
	ReceiveFolder    string            `json:"receive_folder"`
	Hotkey           string            `json:"hotkey"`
	ReceiveHotkey    string            `json:"receive_hotkey"`
	Drop             *batch            `json:"drop"`
	Shared           []file            `json:"shared"`
	Received         []file            `json:"received"`
	Pairs            []pair            `json:"pairs"`
	Update           *updateInfo       `json:"update"`
	DiscoveryNote    string            `json:"discovery_note"`
	Hotspot          hotspotStatus     `json:"hotspot"`
	Beam             beamState         `json:"beam"`
	Err              string            `json:"-"`
	At               time.Time         `json:"-"`
}

// hotspotStatus is the loopback-only direct network status. The password is
// painted in Settings because the person at the PC must type it on the phone;
// it never appears in a phone page or in a QR URL.
type hotspotStatus struct {
	Available bool   `json:"available"`
	State     string `json:"state"`
	SSID      string `json:"ssid"`
	Password  string `json:"password"`
	Address   string `json:"address"`
	Invite    string `json:"invite"`
	Clients   int    `json:"clients"`
	Owned     bool   `json:"owned"`
	Stale     bool   `json:"stale"`
	Note      string `json:"note"`
}

// updateInfo is the slice of the release check the window paints. The server
// only exposes an update when both the installer and its checksum are already
// attached to the release.
// downloadState is the window's copy of the installer progress. The server is
// the source of truth; polling only mirrors it for the modal.
type downloadState struct {
	Stage      string
	Downloaded int64
	Total      int64
	Error      string
	Ready      bool
}

type updateInfo struct {
	Available   bool      `json:"available"`
	Current     string    `json:"current"`
	Version     string    `json:"version"`
	URL         string    `json:"url"`
	AssetURL    string    `json:"asset_url"`
	AssetName   string    `json:"asset_name"`
	ChecksumURL string    `json:"checksum_url"`
	Notes       string    `json:"notes"`
	PublishedAt time.Time `json:"published_at"`
	CanInstall  bool      `json:"can_install"`
}

// batch is the open PC-to-phone drop the server is holding. The window adopts
// it, so a batch made by the hotkey or the tray shows up in the Send tab too.
type batch struct {
	ID         string         `json:"id"`
	Count      int            `json:"count"`
	Summary    dropSummary    `json:"summary"`
	ExpiresAt  time.Time      `json:"expiresAt"`
	Scanned    bool           `json:"scanned"`
	Unlocked   bool           `json:"unlocked"`
	Devices    int            `json:"devices"`
	Claims     int            `json:"claims"`
	Done       bool           `json:"done"`
	SentBytes  int64          `json:"sentBytes"`
	TotalBytes int64          `json:"totalBytes"`
	Connection connectionInfo `json:"connection"`
}

type file struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Type    string `json:"type"`
	At      string `json:"at"`
	Preview string `json:"preview"`
	Thumb   string `json:"thumb"`
}

type pair struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	LastSeen string `json:"lastSeen"`
}

// drop is the current PC→phone batch.
type drop struct {
	id         string
	expires    time.Time
	count      int
	summary    dropSummary
	scanned    bool
	unlocked   bool
	devices    int
	claims     int
	done       bool
	sent       int64
	total      int64
	connection connectionInfo
}

// receiveFile is one staged photo as /api/receive reports it. The server
// sends objects (name, size, type, path, preview), not bare path strings.
type receiveFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Type    string `json:"type"`
	Path    string `json:"path"`
	Preview string `json:"preview"`
	Thumb   string `json:"thumb"`
}

// receiveState is the loopback answer the window polls. Keeping the shape in
// one named type makes a server change (files used to be bare strings) a test
// failure here instead of a Save button that never appears.
type receiveState struct {
	State      string         `json:"state"`
	Count      int            `json:"count"`
	Uploaded   int            `json:"uploaded"`
	Files      []receiveFile  `json:"files"`
	Expired    bool           `json:"expired"`
	Scanned    bool           `json:"scanned"`
	Connection connectionInfo `json:"connection"`
}

// request is the current phone→PC code.
type request struct {
	id      string
	expires time.Time
	files   []receiveFile
	// folder and zip are the options the code was created with. Save always
	// sends the confirmed folder, and the strip above the buttons can say
	// whether this batch becomes one archive.
	folder string
	zip    bool
	// chosen is the folder the save card shows and Save uses; choosing is set
	// while the native picker is open, so the window can keep painting and the
	// Change button cannot be pressed twice.
	chosen   string
	choosing bool
	// count is how many photos the phone promised, so a paused upload can
	// say how much of the hand-off has actually landed. uploaded is the
	// live staged count while Files is still empty.
	count    int
	uploaded int
	// etag is the last valid receive-state response, so a large staged batch
	// is not downloaded again on every one-second tick.
	etag string
	// thumbs is the small contact sheet the receive pane draws while the
	// originals wait for Save. It is filled asynchronously from the loopback
	// preview route and never replaces the original bytes.
	thumbs     []*frame
	state      string
	scanned    bool
	connection connectionInfo
}

// connectionInfo is the transport-independent phase the server publishes. The
// window only uses it for copy and a colour; it never opens a socket itself.
type connectionInfo struct {
	Phase     string `json:"phase"`
	Transport string `json:"transport"`
}

// frame is a square of BGRA pixels ready for StretchDIBits.
type frame struct {
	pix  []byte
	size int
}

// hotspot is a clickable rectangle built while painting.
type hotspot struct {
	id  string
	box rect
}

var (
	activeMu sync.Mutex
	active   *Window
	classSet bool
)

// Open creates the window and pumps its messages on a locked OS thread.
func Open(opts Options) (*Window, error) {
	// Before anything is created: without this the compositor renders the
	// window at 96 DPI and stretches it, which is what makes text look soft.
	enableDPIAwareness()

	if opts.Title == "" {
		opts.Title = "HandDrop"
	}
	if opts.Width <= 0 {
		opts.Width = windowW
	}
	if opts.Height <= 0 {
		opts.Height = windowH
	}
	if opts.BaseURL == "" {
		return nil, errors.New("no server to show")
	}
	if opts.Theme != "dark" {
		opts.Theme = "light"
	}

	w := &Window{
		base:   strings.TrimRight(opts.BaseURL, "/"),
		theme:  opts.Theme,
		forced: scaleOverrideFromEnv(os.Getenv(scaleEnv)),
		savedW: int32(opts.SavedWidth),
		savedH: int32(opts.SavedHeight),
		savedX: int32(opts.SavedX),
		savedY: int32(opts.SavedY),
		done:   make(chan struct{}),
		stop:   make(chan struct{}),
		fast:   localhttp.Client(1200 * time.Millisecond),
	}
	w.state.Theme = opts.Theme

	ready := make(chan error, 1)
	go func() {
		// Win32 wants all of a window's messages on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		instance, _, _ := procGetModuleHandleW.Call(0)
		// The palette and the window class background must already be the saved
		// room before the first visible frame; fetching /api/state afterwards is
		// only allowed to confirm it.
		applyPalette(opts.Theme == "dark")
		if err := registerClass(syscall.Handle(instance), opts.Theme); err != nil {
			ready <- err
			return
		}

		class, _ := syscall.UTF16PtrFromString(className())
		title, _ := syscall.UTF16PtrFromString(opts.Title)
		x, y, wantW, wantH := initialPlacement(opts.Width, opts.Height, w.forced,
			opts.SavedWidth, opts.SavedHeight, opts.SavedX, opts.SavedY)
		handle, _, lastErr := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(class)),
			uintptr(unsafe.Pointer(title)),
			// The window is shown only after the first state fetch, so the
			// entrance animation never begins with a flash of unlaid-out UI.
			windowStyle,
			uintptr(x), uintptr(y),
			uintptr(wantW), uintptr(wantH),
			0, 0, instance, 0,
		)
		if handle == 0 {
			ready <- lastErr
			return
		}
		w.hwnd = syscall.Handle(handle)
		// The class already carries both icons; setting them on the window as
		// well makes the taskbar switch immediately instead of waiting for a
		// shell refresh.
		big, small := windowIcons()
		if big != 0 {
			procSendMessageW.Call(handle, wmSetIcon, iconBig, uintptr(big))
		}
		if small != 0 {
			procSendMessageW.Call(handle, wmSetIcon, iconSmall, uintptr(small))
		}
		w.mu.Lock()
		w.dpi = dpiForWindow(w.hwnd)
		w.mu.Unlock()
		w.applyRoundedCorners()
		w.updateFrameDecor(opts.Theme)
		procDragAcceptFiles.Call(handle, 1)

		activeMu.Lock()
		active = w
		activeMu.Unlock()

		if w.fetch() {
			w.repaint()
		}

		// CreateWindowEx does not show the window above. Start the entrance
		// before ShowWindow so the first visible frame is already translucent
		// and a few pixels low; Windows restores the final position when the
		// timer reaches its last frame.
		w.beginEntrance()
		procShowWindow.Call(handle, swShowNormal)
		procSetForegroundWindow.Call(handle)
		ready <- nil

		var message msg
		for {
			got, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
			if int32(got) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
		}
		w.once.Do(func() { close(w.done) })
	}()

	if err := <-ready; err != nil {
		return nil, err
	}

	go w.poll()
	return w, nil
}

// Closed fires when the owner closes the window.
func (w *Window) Closed() <-chan struct{} {
	if w == nil {
		return nil
	}
	return w.done
}

// Close asks the window to close, from any goroutine.
func (w *Window) Close() {
	if w == nil {
		return
	}
	closeOnce(w.stop)
	w.mu.Lock()
	w.quitting = true
	w.mu.Unlock()
	if w.hwnd != 0 {
		procPostMessageW.Call(uintptr(w.hwnd), wmClose, 0, 0)
	}
}

func closeOnce(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}

// rememberSize stores the size the user chose, once per drag. Position is
// deliberately left out: a monitor that is no longer attached must not strand
// the window off-screen.
func (w *Window) rememberSize() {
	if w.hwnd == 0 {
		return
	}
	if zoomed, _, _ := procIsZoomed.Call(uintptr(w.hwnd)); zoomed != 0 {
		return
	}
	var r rect
	if ok, _, _ := procGetWindowRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return
	}
	width, height := r.right-r.left, r.bottom-r.top
	if width <= 0 || height <= 0 {
		return
	}
	w.mu.Lock()
	if r.left == w.savedX && r.top == w.savedY && width == w.savedW && height == w.savedH {
		w.mu.Unlock()
		return
	}
	w.savedX, w.savedY, w.savedW, w.savedH = r.left, r.top, width, height
	w.mu.Unlock()
	go func() {
		_, _ = w.post("/api/settings", map[string]any{
			"window_x": int(r.left), "window_y": int(r.top),
			"window_width": int(width), "window_height": int(height),
		})
	}()
}

// Activate brings a window that is already open to the front. Launching the
// icon twice should reuse it instead of opening a second one.
func Activate() bool {
	class, _ := syscall.UTF16PtrFromString(className())
	handle, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0)
	if handle == 0 {
		return false
	}
	iconic, _, _ := procIsIconic.Call(handle)
	visible, _, _ := procIsWindowVisible.Call(handle)
	restoring := iconic != 0 || visible == 0
	if restoring {
		// Layered at zero alpha before the restore, so the restored frame
		// cannot appear fully painted for one frame before the fade starts.
		prepareEntrance(handle)
		// SW_RESTORE on a normal or maximized window would undo its size.
		// Only a minimized/hidden window needs ShowWindow here.
		if iconic != 0 {
			procShowWindow.Call(handle, swRestore)
		} else {
			procShowWindow.Call(handle, swShowNormal)
		}
	}
	procSetForegroundWindow.Call(handle)
	// SetForegroundWindow is refused when the caller is in the background; the
	// shell's own "switch to this window" is what a taskbar click uses, and it
	// raises the window anyway.
	procSwitchToThisWindow.Call(handle, 1)
	if restoring {
		// The window thread owns the timer. Posting the entrance keeps the
		// animation on the same thread as painting.
		procPostMessageW.Call(handle, wmAppEntrance, 0, 0)
	}
	return true
}

// OwnsConsole reports whether this process created its own console, which is
// what happens when the app is started from Explorer or a shortcut.
func OwnsConsole() bool {
	var list [8]uint32
	count, _, _ := procGetConsoleProcList.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(len(list)))
	return count <= 1
}

// HideConsoleIfOwned hides the console this process created. Call it before
// writing anything, or the terminal is already on screen with text in it.
func HideConsoleIfOwned() {
	if !OwnsConsole() {
		return
	}
	handle, _, _ := procGetConsoleWindow.Call()
	if handle == 0 {
		return
	}
	procShowWindow.Call(handle, 0)
}

func className() string { return "HandDropApp" }

func registerClass(instance syscall.Handle, theme string) error {
	activeMu.Lock()
	done := classSet
	activeMu.Unlock()
	if done {
		return nil
	}

	name, _ := syscall.UTF16PtrFromString(className())
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	big, small := windowIcons()
	class := wndClassEx{
		size:      uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:   syscall.NewCallback(windowProc),
		instance:  instance,
		icon:      big,
		iconSmall: small,
		cursor:    syscall.Handle(cursor),
		className: name,
	}
	if brush, _, _ := procCreateSolidBrush.Call(paper); brush != 0 {
		class.background = syscall.Handle(brush)
	}
	if ok, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		return err
	}

	activeMu.Lock()
	classSet = true
	activeMu.Unlock()
	return nil
}

func windowProc(handle syscall.Handle, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		paintWindow(handle)
		return 0
	case wmSize:
		// Windows does not always invalidate a borderless client while the
		// sizing loop is running. Repaint synchronously on every size event so
		// the layout follows the drag instead of waiting for the mouse release.
		if wParam != 1 { // SIZE_MINIMIZED
			if w := current(); w != nil {
				w.resizeDecor()
			}
			procInvalidateRect.Call(uintptr(handle), 0, 0)
			procUpdateWindow.Call(uintptr(handle))
		}
		return 0
	case wmEnterSizeMove:
		// From now on the window is where the user put it; a DPI change may use
		// Windows' suggested rectangle instead of preserving the old centre.
		if w := current(); w != nil {
			w.mu.Lock()
			w.moved = true
			w.mu.Unlock()
		}
		return 0
	case wmExitSizeMove:
		if w := current(); w != nil {
			w.rememberSize()
		}
		return 0
	case wmNCCalcSize:
		// With a custom caption the client is the whole window. The resize
		// edges are re-created in WM_NCHITTEST instead of by the frame.
		if wParam != 0 {
			return 0
		}
	case wmNCActivate:
		// Suppress the native caption painting; the masthead is already there.
		return 1
	case wmNCPaint:
		return 0
	case wmNCHitTest:
		if w := current(); w != nil {
			return w.nonClientHit(lParam)
		}
	case wmAppRefresh:
		procInvalidateRect.Call(uintptr(handle), 0, 0)
		return 0
	case wmAppEntrance:
		if w := current(); w != nil {
			w.beginEntrance()
		}
		return 0
	case wmTimer:
		if w := current(); w != nil {
			switch wParam {
			case entranceTimerID:
				w.stepEntrance()
				return 0
			case shimmerTimerID:
				w.stepShimmer()
				return 0
			case motionTimerID:
				w.stepMotion()
				return 0
			}
		}
		return 0
	case wmCopyData:
		if w := current(); w != nil {
			return w.describeLayout(lParam)
		}
		return 0
	case wmEraseBkgnd:
		// paintWindow fills the whole client itself; letting Windows erase
		// first only produces a white flash and stray white corners.
		return 1
	case wmMouseMove:
		if w := current(); w != nil {
			w.point(int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF)))
		}
		return 0
	case wmMouseWheel:
		if w := current(); w != nil {
			// lParam is in screen coordinates for the wheel message, unlike
			// the client coordinates used by clicks.
			x, y := int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF))
			point := struct{ x, y int32 }{x, y}
			procScreenToClient.Call(uintptr(handle), uintptr(unsafe.Pointer(&point)))
			delta := int32(int16((wParam >> 16) & 0xFFFF))
			w.scrollArrivals(point.x, point.y, delta)
		}
		return 0
	case wmAppDpiHook:
		if w := current(); w != nil {
			w.simulateDpiChange(int32(wParam&0xFFFF), int32(lParam&0xFFFF), int32((lParam>>16)&0xFFFF))
		}
		return 0
	case wmDropFiles:
		if w := current(); w != nil && wParam != 0 {
			w.dropped(syscall.Handle(wParam))
		}
		return 0
	case wmLButtonUp:
		if w := current(); w != nil {
			w.click(int32(int16(lParam&0xFFFF)), int32(int16((lParam>>16)&0xFFFF)))
		}
		return 0
	case wmChar:
		if w := current(); w != nil {
			w.typed(rune(wParam))
		}
		return 0
	case wmDpiChanged:
		// The window moved to a monitor with a different scale. Windows hands
		// over the rectangle that keeps its physical size.
		if w := current(); w != nil {
			suggested := rect{}
			if lParam != 0 {
				suggested = *(*rect)(pointerAt(lParam))
			}
			w.setDPI(int32(wParam&0xFFFF), suggested)
		}
		return 0
	case wmDpiChangedAfterParent:
		if w := current(); w != nil {
			w.setDPI(int32(wParam&0xFFFF), rect{})
		}
		return 0
	case wmGetMinMaxInfo:
		if w := current(); w != nil {
			w.minimumSize(lParam)
		}
		return 0
	case wmSysChar:
		// Alt+letter is a system character; while recording it must not beep
		// or open a menu, and the shortcut handler already saw the key below.
		// Outside recording, let Windows handle it: Alt+F4 still closes us.
		if w := current(); w != nil && w.recordingKeys() {
			return 0
		}
	case wmSysKeyDown:
		if w := current(); w != nil && w.keyPressed(uint32(wParam)) {
			return 0
		}
	case wmKeyDown:
		if w := current(); w != nil && w.keyPressed(uint32(wParam)) {
			return 0
		}
		if w := current(); w != nil && w.langKey(uint32(wParam)) {
			return 0
		}
		if w := current(); w != nil && w.listKey(uint32(wParam)) {
			return 0
		}
		if w := current(); w != nil && w.homeKey(uint32(wParam)) {
			return 0
		}
		if w := current(); w != nil && w.settingsKey(uint32(wParam)) {
			return 0
		}
		if w := current(); w != nil {
			if id := tabShortcut(uint32(wParam), ctrlDown()); id != "" {
				w.run(id)
				return 0
			}
		}
		switch wParam {
		case vkBack:
			if w := current(); w != nil {
				w.typed(0)
			}
		case vkReturn:
			if w := current(); w != nil {
				w.pressed()
			}
		case vkEscape:
			if w := current(); w != nil {
				w.cancelled()
			}
		}
		return 0
	case wmClose:
		// With Close to the tray on, the X button hides the window and the
		// server stays up, so the phone links keep working. Tray Quit calls
		// Close, which sets quitting and reaches DestroyWindow below.
		if w := current(); w != nil {
			w.mu.Lock()
			hide := w.state.CloseToTray && !w.quitting
			w.mu.Unlock()
			if hide {
				procShowWindow.Call(uintptr(handle), swHide)
				return 0
			}
		}
		procDestroyWindow.Call(uintptr(handle))
		return 0
	case wmDestroy:
		procKillTimer.Call(uintptr(handle), entranceTimerID)
		procKillTimer.Call(uintptr(handle), shimmerTimerID)
		activeMu.Lock()
		if active != nil {
			closeOnce(active.stop)
			active.dropSurface()
			active.dropFonts()
		}
		activeMu.Unlock()
		procPostQuitMessage.Call(0)
		return 0
	}
	value, _, _ := procDefWindowProcW.Call(uintptr(handle), uintptr(message), wParam, lParam)
	return value
}

// poll refreshes the window from the server. One request a second on loopback
// costs less than a frame of Chromium; the frame itself is only drawn when
// something on it actually changed.
func (w *Window) poll() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	since := time.Now()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			// While minimized nobody can see the pane change; the native tray
			// keeps watching the inbox. Keep the session alive, skip the state
			// round-trip and repaint, then catch up on the next restore.
			if w.hwnd != 0 {
				if iconic, _, _ := procIsIconic.Call(uintptr(w.hwnd)); iconic != 0 {
					// A receive code still has to notice the upload and raise the
					// window. A paused drain also has to keep polling: the tray
					// shows its percentage and must fall back to PAUSED when the
					// last file lands. Every other pane can stay asleep.
					w.mu.Lock()
					waiting := needsMinimizedPoll(w.state.Paused, w.send, w.receive)
					w.mu.Unlock()
					if !waiting {
						if time.Since(since) > 45*time.Second {
							since = time.Now()
							go w.post("/api/keepalive", nil)
						}
						continue
					}
				}
			}
			dirty := w.fetch()
			if time.Since(since) > 45*time.Second {
				since = time.Now()
				// The desktop session expires unless the UI asks it not to,
				// exactly as the browser tab does while it is visible.
				go w.post("/api/keepalive", nil)
			}
			// Nothing on screen and nothing to count down: skip the frame
			// instead of repainting the same pixels every second.
			if !dirty && !w.live() {
				continue
			}
			if w.hwnd != 0 {
				procPostMessageW.Call(uintptr(w.hwnd), wmAppRefresh, 0, 0)
			}
		}
	}
}

// live reports whether the visible pane changes with the clock, which is the
// only reason to redraw a window nothing else has touched.
func (w *Window) live() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.send != nil || w.receive != nil || w.busy != "" || w.notice != "" ||
		w.state.Hotspot.State == "starting" || w.state.Hotspot.State == "stopping"
}

// fetch reads /api/state plus the status of whatever code is on screen, and
// reports whether anything the window draws has changed.
func (w *Window) fetch() bool {
	// Every exit, including the 304 fast path, republishes what the tray
	// should say; the pause and the drain both move through this function.
	defer w.publishPause()
	client := w.fast
	changed := false
	var next snapshot

	request, requestErr := http.NewRequest(http.MethodGet, w.base+"/api/state", nil)
	if requestErr != nil {
		next.Err = "HandDrop is not answering on this PC."
	} else {
		w.mu.Lock()
		etag := w.stateETag
		// If a code's image did not arrive on the previous 200, force a
		// fresh state response so the normal branch below can retry it
		// instead of a 304 loop leaving the card empty forever.
		if (w.send != nil && w.qrFor != w.send.id) || (w.receive != nil && w.recvID != w.receive.id) {
			etag = ""
		}
		w.mu.Unlock()
		if etag != "" {
			request.Header.Set("If-None-Match", etag)
		}
		response, err := client.Do(request)
		switch {
		case err != nil:
			next.Err = "HandDrop is not answering on this PC."
		case response.StatusCode == http.StatusNotModified:
			// Nothing the window paints changed. Keep the last good state,
			// but still poll the open code because its files and status live
			// on a separate endpoint.
			response.Body.Close()
			w.mu.Lock()
			sendID, receiveID := w.openCodeIDs()
			w.mu.Unlock()
			if receiveID != "" {
				w.pollReceive(client, receiveID)
			}
			if sendID != "" {
				if w.pollDrop(client, sendID) {
					return true
				}
			}
			return false
		default:
			w.mu.Lock()
			w.stateETag = response.Header.Get("ETag")
			w.mu.Unlock()
			err = json.NewDecoder(response.Body).Decode(&next)
			response.Body.Close()
			if err != nil {
				next.Err = "HandDrop sent something this window could not read."
			}
		}
	}
	next.At = time.Now()

	recordOnboarding := false
	startUpdatePoll := false
	w.mu.Lock()
	// A failed or partial state response must not erase the saved room. The
	// fallback is the theme this window started with, or the last good one.
	if next.Theme == "" {
		next.Theme = w.theme
	}
	if next.Theme != "dark" {
		next.Theme = "light"
	}
	w.theme = next.Theme
	// The window always opens on Home, whatever pane was last used: the cards
	// are the welcome, and a saved tab would only skip them.
	if !w.welcomeShown && !next.Onboarded {
		w.welcomeShown = true
		recordOnboarding = true
	}
	if w.noteBaseChange(next.URL) {
		changed = true
	}
	// One source of truth: whatever the server says is open is what the pane
	// shows, whether it came from this window, the hotkey or the tray.
	switch {
	case next.Drop != nil && next.Drop.ID != "":
		if w.send == nil || w.send.id != next.Drop.ID {
			w.send = &drop{id: next.Drop.ID, count: next.Drop.Count, summary: next.Drop.Summary,
				expires: next.Drop.ExpiresAt,
				claims:  next.Drop.Claims, done: next.Drop.Done, sent: next.Drop.SentBytes,
				total: next.Drop.TotalBytes, connection: next.Drop.Connection}
			w.qrFor = ""
			changed = true
		} else {
			w.send.count = next.Drop.Count
			w.send.summary = next.Drop.Summary
			w.send.expires = next.Drop.ExpiresAt
			w.send.claims = next.Drop.Claims
			w.send.done = next.Drop.Done
			w.send.sent = next.Drop.SentBytes
			w.send.total = next.Drop.TotalBytes
			w.send.connection = next.Drop.Connection
		}
		w.send.scanned = next.Drop.Scanned
		w.send.unlocked = next.Drop.Unlocked
		w.send.devices = next.Drop.Devices
	case w.send != nil:
		w.send = nil
		w.qr = nil
		w.qrFor = ""
		w.qrFull = false
		changed = true
	}

	sendID, receiveID := w.openCodeIDs()
	w.mu.Unlock()

	if recordOnboarding {
		// Not under the lock: the one-time settings write is an HTTP call.
		go w.markOnboarded()
	}
	if sendID != "" {
		w.pollDrop(client, sendID)
	}

	if receiveID != "" {
		w.pollReceive(client, receiveID)
	}

	sendQR := sendID != "" && sendID != w.qrFor
	receiveQR := false
	w.mu.Lock()
	if w.receive != nil && w.receive.id != w.recvID {
		receiveQR = true
	}
	w.mu.Unlock()

	if sendQR {
		// The code must open the batch itself: /qr.png is the phone page.
		if picture := w.image(client, "/d/"+sendID+"/qr.png"); picture != nil {
			w.mu.Lock()
			w.qr = picture
			w.qrFor = sendID
			w.mu.Unlock()
			changed = true
		}
	}
	if receiveQR {
		if picture := w.image(client, "/api/receive/"+receiveID+"/qr.png"); picture != nil {
			w.mu.Lock()
			w.recvQR = picture
			w.recvID = receiveID
			w.mu.Unlock()
			changed = true
		}
	}
	if next.Hotspot.State == "on" && next.Hotspot.SSID != "" && next.Hotspot.Password != "" {
		key := next.Hotspot.SSID + "\x00" + next.Hotspot.Password
		w.mu.Lock()
		need := w.hotspotQRFor != key
		w.mu.Unlock()
		if need {
			if picture := w.image(client, "/api/hotspot/wifi.png"); picture != nil {
				w.mu.Lock()
				w.hotspotQR = picture
				w.hotspotQRFor = key
				w.mu.Unlock()
				changed = true
			}
		}
	}

	w.mu.Lock()
	if next.Update != nil && next.Update.Available && next.Update.Version != "" && w.updateFor != next.Update.Version {
		w.updateFor = next.Update.Version
		w.updateState = downloadState{}
	}
	if next.Update == nil || !next.Update.Available {
		if w.busy == "" {
			w.updatePrompt = false
		}
	} else if next.Update.Version != "" && next.Update.Version != w.updateDismissed && !w.updatePrompt {
		w.updatePrompt = true
		startUpdatePoll = true
		changed = true
	}
	if setUILanguage(next.Language) {
		changed = true
	}
	dirty := changed || !sameSnapshot(w.state, next)
	receivedChanged := !reflect.DeepEqual(w.state.Received, next.Received)
	if next.URL != w.state.URL || next.Hotspot.Address != w.state.Hotspot.Address {
		// A direct network changes the address inside every QR. Forget the
		// old image so the next fetch draws the new code instead of leaving
		// a scan target that is no longer the reachable one.
		w.qr = nil
		w.qrFor = ""
		w.recvQR = nil
		w.recvID = ""
		w.hotspotQR = nil
		w.hotspotQRFor = ""
		changed = true
	}
	raiseOffer := false
	pendingID := ""
	if offer := firstPendingOffer(next.Beam); offer != nil {
		pendingID = offer.ID
	}
	if pendingID != "" && pendingID != w.lastOffer {
		w.pane = paneReceive
		raiseOffer = true
		changed = true
	}
	w.lastOffer = pendingID
	// A tutorial belongs to the code that opened it. When that code ends,
	// the files arrive or another modal takes the screen, the guide closes
	// instead of floating over a different page.
	if w.tutorialOpen {
		stale := w.updatePrompt || w.hotspotPrompt || w.beamPicker || w.beamLink || pendingID != ""
		switch w.tutorialKind {
		case "send":
			stale = stale || w.pane != paneSend || w.send == nil || w.send.id != w.tutorialID
		case "receive":
			stale = stale || w.pane != paneReceive || w.receive == nil ||
				w.receive.id != w.tutorialID || len(w.receive.files) > 0
		default:
			stale = true
		}
		if stale {
			w.tutorialOpen = false
			changed = true
		}
	}
	firstFetch := w.state.At.IsZero()
	previousJobs := make(map[string]string, len(w.state.Beam.Outbound))
	for _, job := range w.state.Beam.Outbound {
		previousJobs[job.ID] = job.State
	}
	w.state = next
	if !firstFetch {
		notice, noticeBad := "", false
		for _, job := range next.Beam.Outbound {
			previous, seen := previousJobs[job.ID]
			if previous == job.State {
				continue
			}
			if !seen && previous == "" && job.State == "" {
				continue
			}
			switch job.State {
			case "done":
				sent, total := 0, 0
				for _, other := range next.Beam.Outbound {
					if other.DropID == job.DropID {
						total++
						if other.State == "done" {
							sent++
						}
					}
				}
				if total > 1 {
					notice = fmt.Sprintf("Sent to %d of %d PCs.", sent, total)
				} else {
					notice = "Sent to " + job.PeerName + "."
				}
			case "refused":
				notice, noticeBad = job.PeerName+" refused.", true
			case "failed":
				notice, noticeBad = "Could not send to "+job.PeerName+".", true
			}
		}
		if notice != "" {
			w.notice, w.noticeBad = notice, noticeBad
		}
	}
	if receivedChanged || w.receivedIndex == nil || w.receivedIndexLen != len(next.Received) {
		w.rebuildReceivedIndexLocked()
		w.dropMissingReceivedPreviewsLocked()
	}
	w.reconcileReceivedSelectionLocked()
	w.mu.Unlock()
	if startUpdatePoll {
		// The server starts downloading as soon as a release is found. Mirror
		// its progress into the card as soon as the card opens, so the bar and
		// the Restart button arrive without a second click.
		go w.pollUpdateProgress()
	}
	if raiseOffer && w.hwnd != 0 {
		go Activate()
	}
	w.ensureReceivedThumbs()
	return dirty
}

// sameSnapshot compares only the fields the window paints. /api/state also
// carries timestamps that change every poll; repainting for those would defeat
// the point of skipping frames.
func sameSnapshot(a, b snapshot) bool {
	if a.PC != b.PC || a.Version != b.Version || a.Err != b.Err || a.Language != b.Language {
		return false
	}
	if a.PinSet != b.PinSet || a.SecurityMode != b.SecurityMode || a.ReceiveZip != b.ReceiveZip || a.AutoSave != b.AutoSave || a.HTTPS != b.HTTPS || a.HTTPSActive != b.HTTPSActive {
		return false
	}
	if a.CheckUpdates != b.CheckUpdates || a.StartWithWindows != b.StartWithWindows || a.CloseToTray != b.CloseToTray ||
		a.ContextMenu != b.ContextMenu {
		return false
	}
	if a.Theme != b.Theme {
		return false
	}
	if a.Address != b.Address || a.URL != b.URL || a.Folder != b.Folder || a.ReceiveFolder != b.ReceiveFolder {
		return false
	}
	if a.Hotkey != b.Hotkey || a.ReceiveHotkey != b.ReceiveHotkey {
		return false
	}
	if !reflect.DeepEqual(a.Update, b.Update) {
		return false
	}
	if (a.Drop == nil) != (b.Drop == nil) {
		return false
	}
	if a.Drop != nil && *a.Drop != *b.Drop {
		return false
	}
	if !reflect.DeepEqual(a.Beam, b.Beam) {
		return false
	}
	if !reflect.DeepEqual(a.Received, b.Received) || !reflect.DeepEqual(a.Pairs, b.Pairs) {
		return false
	}
	if a.DiscoveryNote != b.DiscoveryNote {
		return false
	}
	if !reflect.DeepEqual(a.PhoneFolders, b.PhoneFolders) {
		return false
	}
	if !reflect.DeepEqual(a.Hotspot, b.Hotspot) {
		return false
	}
	return len(a.Shared) == len(b.Shared)
}

func (r rect) centerY() int32 { return (r.top + r.bottom) / 2 }

type dropStatus struct {
	Scanned    bool
	Unlocked   bool
	Devices    int
	Claims     int
	Done       bool
	SentBytes  int64
	TotalBytes int64
	Summary    dropSummary
	Connection connectionInfo
	Expired    bool
}

// noteBaseChange forgets both cached codes when the address a phone has to
// open changes. A direct link swaps the router's address for 192.168.137.1, and
// a code kept from before would open a network the phone is no longer on. The
// caller holds w.mu.
func (w *Window) noteBaseChange(url string) bool {
	if url == w.qrBase {
		return false
	}
	w.qrBase = url
	w.qr, w.recvQR = nil, nil
	w.qrFor, w.recvID = "", ""
	return true
}

// openCodeIDs returns the ids the caller must poll. The window lock must be
// held by the caller.
func (w *Window) openCodeIDs() (sendID, receiveID string) {
	if w.send != nil {
		sendID = w.send.id
	}
	if w.receive != nil {
		receiveID = w.receive.id
	}
	return sendID, receiveID
}

// pollDrop refreshes one send code's phone status and reports whether the code
// expired, which is the only change that needs a repaint when /api/state was
// not modified.
func (w *Window) pollDrop(client *http.Client, id string) bool {
	status, ok := w.dropStatus(client, id)
	if !ok {
		return false
	}
	expired := false
	finished := false
	w.mu.Lock()
	if w.send != nil && w.send.id == id {
		// The phone's Finish is a transition, not a state: the toast fires
		// once, on the poll that first sees it.
		finished = status.Done && !w.send.done
		w.send.scanned = status.Scanned
		w.send.unlocked = status.Unlocked
		w.send.devices = status.Devices
		w.send.claims = status.Claims
		w.send.done = status.Done
		w.send.sent = status.SentBytes
		w.send.total = status.TotalBytes
		w.send.summary = status.Summary
		if status.Connection.Phase != "" {
			w.send.connection = status.Connection
		}
		if status.Expired {
			w.send = nil
			w.qr = nil
			w.qrFor = ""
			expired = true
		}
	}
	w.mu.Unlock()
	if finished {
		w.showToast("The phone finished. This code is done.", 3*time.Second)
	}
	return expired
}

func (w *Window) dropStatus(client *http.Client, id string) (dropStatus, bool) {
	var body struct {
		Scanned    bool           `json:"scanned"`
		Unlocked   bool           `json:"unlocked"`
		Devices    int            `json:"devices"`
		Claims     int            `json:"claims"`
		Done       bool           `json:"done"`
		SentBytes  int64          `json:"sentBytes"`
		TotalBytes int64          `json:"totalBytes"`
		Summary    dropSummary    `json:"summary"`
		Connection connectionInfo `json:"connection"`
		Ok         bool           `json:"ok"`
	}
	response, err := client.Get(w.base + "/api/drop/" + id + "/status")
	if err != nil {
		return dropStatus{}, false
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusGone {
		return dropStatus{Expired: true}, true
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return dropStatus{}, false
	}
	return dropStatus{Scanned: body.Scanned, Unlocked: body.Unlocked, Devices: body.Devices,
		Claims: body.Claims, Done: body.Done, SentBytes: body.SentBytes, TotalBytes: body.TotalBytes,
		Summary: body.Summary, Connection: body.Connection}, true
}

// pollReceive keeps the receive code's state in the window.
func (w *Window) pollReceive(client *http.Client, id string) {
	w.mu.Lock()
	etag := ""
	if w.receive != nil && w.receive.id == id {
		etag = w.receive.etag
	}
	w.mu.Unlock()

	request, err := http.NewRequest(http.MethodGet, w.base+"/api/receive/"+id, nil)
	if err != nil {
		return
	}
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	response, err := client.Do(request)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified {
		return
	}

	var body receiveState
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.receive == nil || w.receive.id != id {
		return
	}
	if response.StatusCode == http.StatusGone || body.Expired {
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.qrFull = false
		w.notice = "That receive code expired."
		return
	}
	w.receive.etag = response.Header.Get("ETag")
	arrived := len(body.Files) > 0 && len(w.receive.files) == 0
	w.receive.count = body.Count
	w.receive.uploaded = body.Uploaded
	w.receive.state = body.State
	w.receive.scanned = body.Scanned
	w.receive.files = body.Files
	if body.Connection.Phase != "" {
		w.receive.connection = body.Connection
	}
	if arrived {
		// A new batch starts a new save decision: a half-open destination card
		// belongs to the photos it was opened for, not to these.
		w.receive.chosen = ""
		w.receive.choosing = false
		// The phone has just finished. Show the receive pane and raise the PC
		// window so the Save / Ignore choice is in front of the person
		// instead of behind the window they were using while photos uploaded.
		w.pane = paneReceive
		go Activate()
		files := append([]receiveFile(nil), body.Files...)
		go w.loadReceiveThumbs(id, files)
	}
}

func (w *Window) image(client *http.Client, path string) *frame {
	response, err := client.Get(w.base + path)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	encoded := new(bytes.Buffer)
	if _, err := encoded.ReadFrom(response.Body); err != nil {
		return nil
	}
	picture, err := png.Decode(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		return nil
	}
	return toBGRA(picture, qrSize)
}

// photoFrame fetches one loopback preview and center-crops it for the contact
// sheet. The preview route already caps the image at 2048 px, so three of them
// stay inexpensive and the original is never decoded here.
func (w *Window) photoFrame(client *http.Client, path string, size int) *frame {
	response, err := client.Get(w.base + path)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	encoded := new(bytes.Buffer)
	if _, err := encoded.ReadFrom(response.Body); err != nil {
		return nil
	}
	picture, err := jpeg.Decode(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		picture, err = png.Decode(bytes.NewReader(encoded.Bytes()))
		if err != nil {
			return nil
		}
	}
	return toSquareBGRA(picture, size)
}

// photoFrameFallback asks for the compact preview first and only touches the
// 2048 px preview when the small cache is missing. Either way the original is
// never requested for a tile.
func (w *Window) photoFrameFallback(client *http.Client, thumbPath, previewPath string, size int) *frame {
	if thumbPath != "" {
		if thumb := w.photoFrame(client, thumbPath, size); thumb != nil {
			return thumb
		}
	}
	if previewPath == "" {
		return nil
	}
	return w.photoFrame(client, previewPath, size)
}

// ensureReceivedThumbs loads only the rows near the viewport. The visible rows
// come first in the job list, followed by the look-ahead and look-behind
// margins. The same IDs are promoted in the server's prewarm queue before the
// first request, so a 200-photo batch fills what the user is looking at first.
// A row is marked loading while its request is in flight; neither the one-
// second poll nor a repaint can enqueue it a second time.
func (w *Window) ensureReceivedThumbs() {
	w.mu.Lock()
	if len(w.state.Received) == 0 {
		w.mu.Unlock()
		return
	}
	if w.receivedThumbs == nil {
		w.receivedThumbs = make(map[string]*frame)
	}
	if w.receivedPreview == nil {
		w.receivedPreview = make(map[string]receivedPreviewState)
	}
	if w.receivedInflight == nil {
		w.receivedInflight = make(map[string]bool)
	}
	jobs := w.receivedThumbJobsLocked()
	for _, item := range jobs {
		w.receivedPreview[item.ID] = receivedPreviewLoading
		w.receivedInflight[item.ID] = true
	}
	w.mu.Unlock()
	if len(jobs) == 0 {
		return
	}
	go func() {
		// One HTTP request at a time: a first visit to a folder should not ask
		// the server to decode a page of images simultaneously. The server
		// prewarm pool is also bounded, so this never becomes one goroutine per
		// row.
		w.prioritizeReceived(jobs)
		for _, item := range jobs {
			w.loadReceivedThumb(item)
		}
	}()
}

// receivedThumbJobsLocked returns the rows that still need a request, in
// display order: the viewport, then ahead, then the margin behind. It is a
// pure read so the 200-item work-bound test can count candidates without
// touching the network. The caller holds w.mu.
func (w *Window) receivedThumbJobsLocked() []file {
	if len(w.state.Received) == 0 {
		return nil
	}
	visible := w.receivedVisibleLocked()
	offset := clampReceivedScroll(w.receivedScroll, len(w.state.Received), visible)
	selected := w.receivedIndexLocked()
	order := receivedThumbOrder(len(w.state.Received), selected, offset, visible, receivedMargin, w.receivedDir)
	jobs := make([]file, 0, len(order))
	seen := make(map[string]bool, len(order))
	add := func(index int) {
		item := w.state.Received[index]
		if seen[item.ID] || w.receivedThumbs[item.ID] != nil || w.receivedPreview[item.ID] != 0 || w.receivedInflight[item.ID] ||
			(item.Thumb == "" && item.Preview == "") {
			return
		}
		seen[item.ID] = true
		jobs = append(jobs, item)
	}
	for _, index := range order {
		add(index)
	}
	return jobs
}

func (w *Window) prioritizeReceived(jobs []file) {
	if len(jobs) == 0 || w.base == "" {
		return
	}
	ids := make([]string, 0, len(jobs))
	for _, item := range jobs {
		ids = append(ids, item.ID)
	}
	_, _ = w.postTimeout("/api/received/warm", map[string]any{"ids": ids}, 2*time.Second)
}

func (w *Window) loadReceivedThumb(item file) {
	client := localhttp.Client(12 * time.Second)
	thumb := w.photoFrameFallback(client, item.Thumb, item.Preview, 64)
	w.mu.Lock()
	if w.receivedThumbs == nil {
		w.receivedThumbs = make(map[string]*frame)
	}
	if w.receivedPreview == nil {
		w.receivedPreview = make(map[string]receivedPreviewState)
	}
	if w.receivedInflight == nil {
		w.receivedInflight = make(map[string]bool)
	}
	delete(w.receivedInflight, item.ID)
	delete(w.receivedPreview, item.ID)
	if thumb == nil {
		if w.receivedItemInWindowLocked(item.ID) {
			w.receivedPreview[item.ID] = receivedPreviewFailed
		}
	} else {
		w.receivedThumbs[item.ID] = thumb
	}
	w.mu.Unlock()
	w.repaint()
}

// scrollArrivals handles the wheel inside the received card, and hands the
// wheel to the Settings page when that page is open. The scroll is a row
// offset (or a pixel offset for Settings), so it stays correct when the window
// is resized and the number of visible rows changes.
func (w *Window) scrollArrivals(x, y int32, delta int32) {
	zoom := w.clientZoom()
	x, y = designPixels(x, zoom), designPixels(y, zoom)
	w.mu.Lock()
	if w.pane == paneSettings {
		modal := w.pinEditing || w.updatePrompt || w.hotspotPrompt || w.nameEditing || w.langMenuOpen
		w.mu.Unlock()
		if !modal {
			w.scrollSettings(delta)
		}
		return
	}
	if w.pane == paneHome || w.tutorialOpen || !inside(w.arrivalsBox, x, y) ||
		w.arrivalsTotal <= w.arrivalsVisible || w.arrivalsVisible <= 0 {
		w.mu.Unlock()
		return
	}
	step := int(-delta / 120)
	if step == 0 {
		if delta > 0 {
			step = -1
		} else {
			step = 1
		}
	}
	next := clampReceivedScroll(w.receivedScroll+step, w.arrivalsTotal, w.arrivalsVisible)
	changed := next != w.receivedScroll
	if changed {
		if next > w.receivedScroll {
			w.receivedDir = receivedDirectionDown
		} else {
			w.receivedDir = receivedDirectionUp
		}
	}
	w.receivedScroll = next
	w.mu.Unlock()
	if changed {
		w.ensureReceivedThumbs()
		w.repaint()
	}
}

func clampReceivedScroll(offset, total, visible int) int {
	maxOffset := total - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset < 0 {
		return 0
	}
	if offset > maxOffset {
		return maxOffset
	}
	return offset
}

// scrollSettings moves the Settings viewport by whole steps. The maximum comes
// from the last paint, which measured both columns exactly.
func (w *Window) scrollSettings(delta int32) {
	step := int32(-delta / 120)
	if step == 0 {
		if delta > 0 {
			step = -1
		} else {
			step = 1
		}
	}
	w.mu.Lock()
	next := w.settingsScroll + int(step*settingsScrollStep)
	if next < 0 {
		next = 0
	}
	if max := w.settingsMax; next > max {
		next = max
	}
	changed := next != w.settingsScroll
	w.settingsScroll = next
	w.mu.Unlock()
	if changed {
		w.repaint()
	}
}

// loadReceiveThumbs fills the contact sheet after the phone has finished. It
// runs off the polling goroutine so the Save / Discard buttons appear at once,
// and it only publishes the result if the same code is still open.
func (w *Window) loadReceiveThumbs(id string, files []receiveFile) {
	if len(files) == 0 {
		return
	}
	client := localhttp.Client(12 * time.Second)
	thumbs := make([]*frame, 0, 3)
	for _, file := range files {
		if len(thumbs) == 3 {
			break
		}
		if thumb := w.photoFrameFallback(client, file.Thumb, file.Preview, 96); thumb != nil {
			thumbs = append(thumbs, thumb)
		}
	}
	if len(thumbs) == 0 {
		return
	}
	w.mu.Lock()
	if w.receive != nil && w.receive.id == id {
		w.receive.thumbs = thumbs
	}
	w.mu.Unlock()
	w.repaint()
}

// writeParts copies the files into the multipart body on its own goroutine,
// which is what lets the request start before the last byte is read. A file
// from a folder sends its relative path first, so the receiver rebuilds the
// tree instead of flattening it.
func writeParts(form *multipart.Writer, items []dropItem) error {
	for _, item := range items {
		file, err := os.Open(item.Path)
		if err != nil {
			continue
		}
		if item.Rel != "" {
			if err := form.WriteField("path", item.Rel); err != nil {
				file.Close()
				return err
			}
		}
		part, err := form.CreateFormFile("file", filepath.Base(item.Path))
		if err != nil {
			file.Close()
			return err
		}
		_, err = io.Copy(part, file)
		file.Close()
		if err != nil {
			return err
		}
	}
	return form.Close()
}

// toBGRA scales any image to a square of BGRA pixels for StretchDIBits.
func toBGRA(src image.Image, size int) *frame {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 || size <= 0 {
		return nil
	}
	pix := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		sy := bounds.Min.Y + y*sh/size
		for x := 0; x < size; x++ {
			sx := bounds.Min.X + x*sw/size
			r, g, b, a := src.At(sx, sy).RGBA()
			i := (y*size + x) * 4
			pix[i] = byte(b >> 8)
			pix[i+1] = byte(g >> 8)
			pix[i+2] = byte(r >> 8)
			pix[i+3] = byte(a >> 8)
		}
	}
	return &frame{pix: pix, size: size}
}

// toSquareBGRA center-crops before scaling, so a landscape photo in the
// contact sheet is not stretched into a square.
func toSquareBGRA(src image.Image, size int) *frame {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 || size <= 0 {
		return nil
	}
	side := sw
	if sh < side {
		side = sh
	}
	ox := bounds.Min.X + (sw-side)/2
	oy := bounds.Min.Y + (sh-side)/2
	pix := make([]byte, size*size*4)
	for y := 0; y < size; y++ {
		sy := oy + y*side/size
		for x := 0; x < size; x++ {
			sx := ox + x*side/size
			r, g, b, a := src.At(sx, sy).RGBA()
			i := (y*size + x) * 4
			pix[i] = byte(b >> 8)
			pix[i+1] = byte(g >> 8)
			pix[i+2] = byte(r >> 8)
			pix[i+3] = byte(a >> 8)
		}
	}
	return &frame{pix: pix, size: size}
}

// post sends JSON to the server and returns the decoded reply.
func (w *Window) post(path string, payload any) (map[string]any, error) {
	return w.postTimeout(path, payload, 30*time.Second)
}

func (w *Window) postTimeout(path string, payload any, timeout time.Duration) (map[string]any, error) {
	var body *bytes.Reader
	if payload == nil {
		body = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(http.MethodPost, w.base+path, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	client := localhttp.Client(timeout)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	var reply map[string]any
	_ = json.NewDecoder(response.Body).Decode(&reply)
	if response.StatusCode >= 300 {
		message, _ := reply["error"].(string)
		if message == "" {
			message = "HandDrop could not do that."
		}
		return reply, errors.New(message)
	}
	return reply, nil
}

// getJSON reads a small local JSON endpoint. It is used for update progress,
// where the window needs the bytes long before the regular state poll.
func (w *Window) getJSON(path string, timeout time.Duration) (map[string]any, error) {
	request, err := http.NewRequest(http.MethodGet, w.base+path, nil)
	if err != nil {
		return nil, err
	}
	response, err := (localhttp.Client(timeout)).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var reply map[string]any
	_ = json.NewDecoder(response.Body).Decode(&reply)
	if response.StatusCode >= 300 {
		message, _ := reply["error"].(string)
		if message == "" {
			message = "HandDrop could not do that."
		}
		return reply, errors.New(message)
	}
	return reply, nil
}

// delete calls a DELETE endpoint and ignores its body.
func (w *Window) delete(path string) {
	request, err := http.NewRequest(http.MethodDelete, w.base+path, nil)
	if err != nil {
		return
	}
	response, err := (localhttp.Client(10 * time.Second)).Do(request)
	if err != nil {
		return
	}
	response.Body.Close()
}

// upload sends the chosen files as one drop and returns its id. The body is
// streamed from disk rather than built in memory, so a large batch starts
// moving immediately and never doubles the RAM it needs.
func (w *Window) upload(items []dropItem) (string, error) {
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		writer.CloseWithError(writeParts(form, items))
	}()

	request, err := http.NewRequest(http.MethodPost, w.base+"/api/drop", reader)
	if err != nil {
		reader.CloseWithError(err)
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	client := localhttp.Client(10 * time.Minute)
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	var reply struct {
		ID      string `json:"id"`
		Count   int    `json:"count"`
		Expires string `json:"expiresAt"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return "", err
	}
	if response.StatusCode >= 300 {
		if reply.Error == "" {
			reply.Error = "HandDrop could not take those files."
		}
		return "", errors.New(reply.Error)
	}
	return reply.ID, nil
}
