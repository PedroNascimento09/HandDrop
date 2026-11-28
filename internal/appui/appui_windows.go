//go:build windows

package appui

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The window paints itself with GDI: no WebView2, no Chromium, no renderer
// process. Everything it shows comes from the same loopback endpoints the
// browser UI uses.

const (
	windowW = 980
	windowH = 660

	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmPaint      = 0x000F
	wmEraseBkgnd = 0x0014
	wmApp        = 0x8000

	wmAppRefresh = wmApp + 1

	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	cwUseDefault       = 0x80000000

	swRestore = 9

	idcArrow = 32512

	defaultCharSet = 1
	clearType      = 5
	fwNormal       = 400
	fwSemibold     = 600

	dtCenter      = 0x00000001
	dtVCenter     = 0x00000004
	dtSingleLine  = 0x00000020
	dtEndEllipse  = 0x00008000
	dtNoPrefix    = 0x00080000
	srccopy       = 0x00CC0020
	qrSize        = 232
	contentMargin = 32
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procBeginPaint          = user32.NewProc("BeginPaint")
	procEndPaint            = user32.NewProc("EndPaint")
	procInvalidateRect      = user32.NewProc("InvalidateRect")
	procGetClientRect       = user32.NewProc("GetClientRect")
	procDrawTextW           = user32.NewProc("DrawTextW")
	procFillRect            = user32.NewProc("FillRect")
	procFrameRect           = user32.NewProc("FrameRect")
	procLoadCursorW         = user32.NewProc("LoadCursorW")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procGetConsoleWindow    = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcList  = kernel32.NewProc("GetConsoleProcessList")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procStretchDIBits          = gdi32.NewProc("StretchDIBits")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
)

type rect struct {
	left, top, right, bottom int32
}

type paintStruct struct {
	hdc       syscall.Handle
	erase     int32
	rect      rect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type bitmapInfo struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   syscall.Handle
	icon       syscall.Handle
	cursor     syscall.Handle
	background syscall.Handle
	menuName   *uint16
	className  *uint16
	iconSmall  syscall.Handle
}

type msg struct {
	window  syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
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
	mu     sync.Mutex
	state  snapshot
	qr     *frame
	qrSeen string
	base   string

	hwnd  syscall.Handle
	once  sync.Once
	done  chan struct{}
	stop  chan struct{}
	fonts windowFonts
}

// snapshot is the part of /api/state the window shows.
type snapshot struct {
	PC            string    `json:"pc"`
	Version       string    `json:"version"`
	PinSet        bool      `json:"pin_set"`
	Address       string    `json:"address"`
	URL           string    `json:"url"`
	Folder        string    `json:"folder"`
	Hotkey        string    `json:"hotkey"`
	ReceiveHotkey string    `json:"receive_hotkey"`
	Shared        []file    `json:"shared"`
	Received      []file    `json:"received"`
	Pairs         []pair    `json:"pairs"`
	Err           string    `json:"-"`
	At            time.Time `json:"-"`
}

type file struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   string `json:"at"`
}

type pair struct {
	Label    string `json:"label"`
	LastSeen string `json:"lastSeen"`
}

// frame is a square of BGRA pixels ready for StretchDIBits.
type frame struct {
	pix  []byte
	size int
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
		// WebView2 is gone, but Win32 still wants one thread per message loop.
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
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			w.fetch()
			if w.hwnd != 0 {
				procPostMessageW.Call(uintptr(w.hwnd), wmAppRefresh, 0, 0)
			}
		}
	}
}

// fetch reads /api/state and, when the share link changed, the QR image.
func (w *Window) fetch() {
	client := &http.Client{Timeout: 900 * time.Millisecond}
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
	changed := next.URL != "" && next.URL != w.qrSeen
	w.mu.Unlock()

	if changed {
		if code := w.fetchQR(client, next.URL); code != nil {
			w.mu.Lock()
			w.qr = code
			w.qrSeen = next.URL
			w.mu.Unlock()
		}
	}

	w.mu.Lock()
	w.state = next
	w.mu.Unlock()
}

func (w *Window) fetchQR(client *http.Client, link string) *frame {
	response, err := client.Get(w.base + "/qr.png")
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
