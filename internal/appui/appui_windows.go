//go:build windows

package appui

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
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

	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmPaint      = 0x000F
	wmEraseBkgnd = 0x0014
	wmKeyDown    = 0x0100
	wmChar       = 0x0102
	wmLButtonUp  = 0x0202
	wmMouseMove  = 0x0200
	wmDropFiles  = 0x0233
	wmApp        = 0x8000

	wmAppRefresh = wmApp + 1

	// wmAppDpiHook is how a probe asks for a display change: Windows refuses
	// to deliver a WM_DPICHANGED it did not send itself, so the request comes
	// in as a private message and the window hands itself the real one.
	wmAppDpiHook = wmApp + 5

	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	cwUseDefault       = 0x80000000

	swRestore = 9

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
	qrSize        = 512
	contentMargin = 32
	nullBrush     = 5
	vkBack        = 0x08
	vkTab         = 0x09
	vkReturn      = 0x0D
	vkShift       = 0x10
	vkControl     = 0x11
	vkMenu        = 0x12
	vkEscape      = 0x1B
	vkLShift      = 0xA0
	vkRShift      = 0xA1
	vkLControl    = 0xA2
	vkRControl    = 0xA3
	vkLMenu       = 0xA4
	vkRMenu       = 0xA5
	vkLWin        = 0x5B
	vkRWin        = 0x5C
)

// pane is the visible section of the window.
type pane int

const (
	paneSend pane = iota
	paneReceive
	paneSettings
)

func (p pane) name() string {
	switch p {
	case paneReceive:
		return "Receive"
	case paneSettings:
		return "Settings"
	default:
		return "Send"
	}
}

// Options describe the window to open. BaseURL is the running server, e.g.
// http://127.0.0.1:8778.
type Options struct {
	Title   string
	BaseURL string
	Width   int
	Height  int
}

// ErrUnsupported is returned on systems without a native window.
var ErrUnsupported = errors.New("a native window is not available on this system")

// Window is the app's own window.
type Window struct {
	mu    sync.Mutex
	state snapshot

	send    *drop
	receive *request

	qr     *frame
	qrFor  string
	recvQR *frame
	recvID string

	base string
	pane pane
	pin  string
	// pinEditing shows the six-box PIN editor; the row that opens it is the
	// only thing visible while it is closed. pinInvalid turns the editor red
	// when the PIN was asked for and is not six digits yet.
	pinEditing bool
	pinInvalid bool
	// recording is the shortcut row waiting for keys: "send", "receive" or
	// empty when nothing is listening.
	recording string
	noticeBad bool
	notice    string
	busy      string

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

	fast *http.Client
}

// snapshot is what /api/state reports, narrowed to the fields the window uses.
type snapshot struct {
	PC            string    `json:"pc"`
	Version       string    `json:"version"`
	PinSet        bool      `json:"pin_set"`
	SecurityMode  bool      `json:"security_mode"`
	ReceiveZip    bool      `json:"receive_zip"`
	Address       string    `json:"address"`
	URL           string    `json:"url"`
	Folder        string    `json:"folder"`
	ReceiveFolder string    `json:"receive_folder"`
	Hotkey        string    `json:"hotkey"`
	ReceiveHotkey string    `json:"receive_hotkey"`
	Drop          *batch    `json:"drop"`
	Shared        []file    `json:"shared"`
	Received      []file    `json:"received"`
	Pairs         []pair    `json:"pairs"`
	Err           string    `json:"-"`
	At            time.Time `json:"-"`
}

// batch is the open PC-to-phone drop the server is holding. The window adopts
// it, so a batch made by the hotkey or the tray shows up in the Send tab too.
type batch struct {
	ID        string    `json:"id"`
	Count     int       `json:"count"`
	ExpiresAt time.Time `json:"expiresAt"`
	Scanned   bool      `json:"scanned"`
	Unlocked  bool      `json:"unlocked"`
	Devices   int       `json:"devices"`
}

type file struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   string `json:"at"`
}

type pair struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	LastSeen string `json:"lastSeen"`
}

// drop is the current PC→phone batch.
type drop struct {
	id       string
	expires  time.Time
	count    int
	scanned  bool
	unlocked bool
	devices  int
}

// request is the current phone→PC code.
type request struct {
	id      string
	expires time.Time
	files   []string
	state   string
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

	w := &Window{
		base:   strings.TrimRight(opts.BaseURL, "/"),
		forced: scaleOverrideFromEnv(os.Getenv(scaleEnv)),
		done:   make(chan struct{}),
		stop:   make(chan struct{}),
		fast:   &http.Client{Timeout: 1200 * time.Millisecond},
	}

	ready := make(chan error, 1)
	go func() {
		// Win32 wants all of a window's messages on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		instance, _, _ := procGetModuleHandleW.Call(0)
		if err := registerClass(syscall.Handle(instance)); err != nil {
			ready <- err
			return
		}

		class, _ := syscall.UTF16PtrFromString(className())
		title, _ := syscall.UTF16PtrFromString(opts.Title)
		x, y, wantW, wantH := initialPlacement(opts.Width, opts.Height, w.forced)
		handle, _, lastErr := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(class)),
			uintptr(unsafe.Pointer(title)),
			wsOverlappedWindow|wsVisible,
			uintptr(x), uintptr(y),
			uintptr(wantW), uintptr(wantH),
			0, 0, instance, 0,
		)
		if handle == 0 {
			ready <- lastErr
			return
		}
		w.hwnd = syscall.Handle(handle)
		w.mu.Lock()
		w.dpi = dpiForWindow(w.hwnd)
		w.mu.Unlock()
		procDragAcceptFiles.Call(handle, 1)

		activeMu.Lock()
		active = w
		activeMu.Unlock()

		w.fetch()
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

// Activate brings a window that is already open to the front. Launching the
// icon twice should reuse it instead of opening a second one.
func Activate() bool {
	class, _ := syscall.UTF16PtrFromString(className())
	handle, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0)
	if handle == 0 {
		return false
	}
	procShowWindow.Call(handle, swRestore)
	procSetForegroundWindow.Call(handle)
	// SetForegroundWindow is refused when the caller is in the background; the
	// shell's own "switch to this window" is what a taskbar click uses, and it
	// raises the window anyway.
	procSwitchToThisWindow.Call(handle, 1)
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

func registerClass(instance syscall.Handle) error {
	activeMu.Lock()
	done := classSet
	activeMu.Unlock()
	if done {
		return nil
	}

	name, _ := syscall.UTF16PtrFromString(className())
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	class := wndClassEx{
		size:      uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:   syscall.NewCallback(windowProc),
		instance:  instance,
		cursor:    syscall.Handle(cursor),
		className: name,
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
	case wmAppRefresh:
		procInvalidateRect.Call(uintptr(handle), 0, 0)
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
	case wmKeyDown:
		if w := current(); w != nil && w.keyPressed(uint32(wParam)) {
			return 0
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
		procDestroyWindow.Call(uintptr(handle))
		return 0
	case wmDestroy:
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
	return w.send != nil || w.receive != nil || w.busy != "" || w.notice != ""
}

// fetch reads /api/state plus the status of whatever code is on screen, and
// reports whether anything the window draws has changed.
func (w *Window) fetch() bool {
	client := w.fast
	changed := false
	var next snapshot

	response, err := client.Get(w.base + "/api/state")
	if err != nil {
		next.Err = "HandDrop is not answering on this PC."
	} else {
		err = json.NewDecoder(response.Body).Decode(&next)
		response.Body.Close()
		if err != nil {
			next.Err = "HandDrop sent something this window could not read."
		}
	}
	next.At = time.Now()

	w.mu.Lock()
	// One source of truth: whatever the server says is open is what the pane
	// shows, whether it came from this window, the hotkey or the tray.
	switch {
	case next.Drop != nil && next.Drop.ID != "":
		if w.send == nil || w.send.id != next.Drop.ID {
			w.send = &drop{id: next.Drop.ID, count: next.Drop.Count, expires: next.Drop.ExpiresAt}
			w.qrFor = ""
			changed = true
		} else {
			w.send.count = next.Drop.Count
			w.send.expires = next.Drop.ExpiresAt
		}
		w.send.scanned = next.Drop.Scanned
		w.send.unlocked = next.Drop.Unlocked
		w.send.devices = next.Drop.Devices
	case w.send != nil:
		w.send = nil
		w.qr = nil
		w.qrFor = ""
		changed = true
	}

	sendID, receiveID := "", ""
	if w.send != nil {
		sendID = w.send.id
	}
	if w.receive != nil {
		receiveID = w.receive.id
	}
	w.mu.Unlock()

	if sendID != "" {
		if status, ok := w.dropStatus(client, sendID); ok {
			w.mu.Lock()
			if w.send != nil && w.send.id == sendID {
				w.send.scanned = status.Scanned
				w.send.unlocked = status.Unlocked
				w.send.devices = status.Devices
				if status.Expired {
					w.send = nil
				}
			}
			w.mu.Unlock()
		}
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

	w.mu.Lock()
	dirty := changed || !sameSnapshot(w.state, next)
	w.state = next
	w.mu.Unlock()
	return dirty
}

// sameSnapshot compares only the fields the window paints. /api/state also
// carries timestamps that change every poll; repainting for those would defeat
// the point of skipping frames.
func sameSnapshot(a, b snapshot) bool {
	if a.PC != b.PC || a.Version != b.Version || a.Err != b.Err {
		return false
	}
	if a.PinSet != b.PinSet || a.SecurityMode != b.SecurityMode || a.ReceiveZip != b.ReceiveZip {
		return false
	}
	if a.Address != b.Address || a.URL != b.URL || a.Folder != b.Folder || a.ReceiveFolder != b.ReceiveFolder {
		return false
	}
	if a.Hotkey != b.Hotkey || a.ReceiveHotkey != b.ReceiveHotkey {
		return false
	}
	if (a.Drop == nil) != (b.Drop == nil) {
		return false
	}
	if a.Drop != nil && *a.Drop != *b.Drop {
		return false
	}
	if !reflect.DeepEqual(a.Received, b.Received) || !reflect.DeepEqual(a.Pairs, b.Pairs) {
		return false
	}
	return len(a.Shared) == len(b.Shared)
}

func (r rect) centerY() int32 { return (r.top + r.bottom) / 2 }

type dropStatus struct {
	Scanned  bool
	Unlocked bool
	Devices  int
	Expired  bool
}

func (w *Window) dropStatus(client *http.Client, id string) (dropStatus, bool) {
	var body struct {
		Scanned  bool `json:"scanned"`
		Unlocked bool `json:"unlocked"`
		Devices  int  `json:"devices"`
		Ok       bool `json:"ok"`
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
	return dropStatus{Scanned: body.Scanned, Unlocked: body.Unlocked, Devices: body.Devices}, true
}

// pollReceive keeps the receive code's state in the window.
func (w *Window) pollReceive(client *http.Client, id string) {
	response, err := client.Get(w.base + "/api/receive/" + id)
	if err != nil {
		return
	}
	defer response.Body.Close()

	var body struct {
		State   string   `json:"state"`
		Files   []string `json:"files"`
		Expired bool     `json:"expired"`
		Scanned bool     `json:"scanned"`
	}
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
		w.notice = "That receive code expired."
		return
	}
	w.receive.state = body.State
	w.receive.files = body.Files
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

// writeParts copies the files into the multipart body on its own goroutine,
// which is what lets the request start before the last byte is read.
func writeParts(form *multipart.Writer, paths []string) error {
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		part, err := form.CreateFormFile("file", filepath.Base(path))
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

// post sends JSON to the server and returns the decoded reply.
func (w *Window) post(path string, payload any) (map[string]any, error) {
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
	client := &http.Client{Timeout: 30 * time.Second}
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

// delete calls a DELETE endpoint and ignores its body.
func (w *Window) delete(path string) {
	request, err := http.NewRequest(http.MethodDelete, w.base+path, nil)
	if err != nil {
		return
	}
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return
	}
	response.Body.Close()
}

// upload sends the chosen files as one drop and returns its id. The body is
// streamed from disk rather than built in memory, so a large batch starts
// moving immediately and never doubles the RAM it needs.
func (w *Window) upload(paths []string) (string, error) {
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	go func() {
		writer.CloseWithError(writeParts(form, paths))
	}()

	request, err := http.NewRequest(http.MethodPost, w.base+"/api/drop", reader)
	if err != nil {
		reader.CloseWithError(err)
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	client := &http.Client{Timeout: 10 * time.Minute}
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
			reply.Error = "HandDrop could not take those photos."
		}
		return "", errors.New(reply.Error)
	}
	return reply.ID, nil
}
