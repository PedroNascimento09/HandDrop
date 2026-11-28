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
	windowW = 1000
	windowH = 680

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

	dtLeft        = 0x00000000
	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
	dtSingleLine  = 0x00000020
	dtRight       = 0x00000002
	dtWordBreak   = 0x00000010
	dtEndEllipse  = 0x00008000
	dtNoPrefix    = 0x00080000
	srccopy       = 0x00CC0020
	qrSize        = 240
	contentMargin = 32
	nullBrush     = 5
	vkBack        = 0x08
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

	base   string
	pane   pane
	pin    string
	notice string
	busy   string

	hwnd  syscall.Handle
	once  sync.Once
	done  chan struct{}
	stop  chan struct{}
	fonts windowFonts
	hits  []hotspot
	hover string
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
		base: strings.TrimRight(opts.BaseURL, "/"),
		done: make(chan struct{}),
		stop: make(chan struct{}),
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
		handle, _, lastErr := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(class)),
			uintptr(unsafe.Pointer(title)),
			wsOverlappedWindow|wsVisible,
			uintptr(cwUseDefault), uintptr(cwUseDefault),
			uintptr(opts.Width), uintptr(opts.Height),
			0, 0, instance, 0,
		)
		if handle == 0 {
			ready <- lastErr
			return
		}
		w.hwnd = syscall.Handle(handle)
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
	case wmKeyDown:
		if wParam == vkBack {
			if w := current(); w != nil {
				w.typed(0)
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
		}
		activeMu.Unlock()
		procPostQuitMessage.Call(0)
		return 0
	}
	value, _, _ := procDefWindowProcW.Call(uintptr(handle), uintptr(message), wParam, lParam)
	return value
}

// poll refreshes the window from the server. One request a second on loopback
// costs less than a frame of Chromium.
func (w *Window) poll() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	since := time.Now()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			w.fetch()
			if time.Since(since) > 45*time.Second {
				since = time.Now()
				// The desktop session expires unless the UI asks it not to,
				// exactly as the browser tab does while it is visible.
				go w.post("/api/keepalive", nil)
			}
			if w.hwnd != 0 {
				procPostMessageW.Call(uintptr(w.hwnd), wmAppRefresh, 0, 0)
			}
		}
	}
}

// fetch reads /api/state plus the status of whatever code is on screen.
func (w *Window) fetch() {
	client := &http.Client{Timeout: 1200 * time.Millisecond}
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
		}
	}
	if receiveQR {
		if picture := w.image(client, "/api/receive/"+receiveID+"/qr.png"); picture != nil {
			w.mu.Lock()
			w.recvQR = picture
			w.recvID = receiveID
			w.mu.Unlock()
		}
	}

	w.mu.Lock()
	w.state = next
	w.mu.Unlock()
}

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

// upload sends the chosen files as one drop and returns its id.
func (w *Window) upload(paths []string) (string, error) {
	buffer := new(bytes.Buffer)
	form := multipart.NewWriter(buffer)
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		part, err := form.CreateFormFile("file", filepath.Base(path))
		if err != nil {
			file.Close()
			return "", err
		}
		if _, err := io.Copy(part, file); err != nil {
			file.Close()
			return "", err
		}
		file.Close()
	}
	if err := form.Close(); err != nil {
		return "", err
	}

	request, err := http.NewRequest(http.MethodPost, w.base+"/api/drop", buffer)
	if err != nil {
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
