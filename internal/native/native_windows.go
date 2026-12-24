//go:build windows

package native

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/brand"
	"github.com/PedroNascimento09/handdrop/internal/hotkey"
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
	"github.com/PedroNascimento09/handdrop/internal/qr"
	"github.com/PedroNascimento09/handdrop/internal/storage"
)

const (
	wmClose            = 0x0010
	wmDropFiles        = 0x0233
	wmDestroy          = 0x0002
	wmEraseBkgnd       = 0x0014
	wmHotkey           = 0x0312
	wmNCHitTest        = 0x0084
	wmLButtonUp        = 0x0202
	wmRButtonUp        = 0x0205
	wmLButtonDown      = 0x0201
	wmRButtonDown      = 0x0204
	wmPaint            = 0x000F
	wmKeyDown          = 0x0100
	wmTimer            = 0x0113
	wmCommand          = 0x0111
	wmApp              = 0x8000
	trayMessage        = wmApp + 1
	wmAppShowQR        = wmApp + 2
	wmAppHotkeys       = wmApp + 3
	wmAppHotkeysPaused = wmApp + 4

	// The tray also watches for photos sent through the stable /phone page,
	// so the PC asks about the clipboard exactly as it does for a QR code.
	phoneTimerID   = 2
	phonePollEvery = 3200

	vkEscape = 0x1B

	srccopy = 0x00CC0020
	psSolid = 0

	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000
	wsExLayered    = 0x00080000

	csDropShadow = 0x00020000

	htClient  = 1
	htCaption = 2

	// The QR card is a compact, printed slip: the code, a small count and a
	// close button. Keeping it small lets it sit beside the Explorer window
	// that asked for it instead of covering the files underneath.
	qrCardW    = 260
	qrCardH    = 310
	qrPad      = 14
	qrImage    = 192
	qrImageX   = (qrCardW - qrImage) / 2
	qrImageY   = 58
	closeSize  = 24
	closeLeft  = qrCardW - qrPad - closeSize
	closeTop   = 14
	qrAnimID   = 2
	qrAnimStep = 10
	qrAnimLift = 8

	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtEndEllipse = 0x00008000
	dtNoPrefix   = 0x00000800

	fwNormal       = 400
	fwSemiBold     = 600
	defaultCharSet = 1
	clearType      = 5

	hwndMessage = ^uintptr(2)
	cfDIB       = 8
	cfDIBV5     = 17
	cfHDrop     = 15
	cfUnicode   = 13

	// Clipboard writing and the PC's receive confirmation.
	gmemMoveable    = 0x0002
	mbYesNo         = 0x00000004
	mbIconQuestion  = 0x00000020
	mbTopmost       = 0x00040000
	mbSetForeground = 0x00010000
	idYes           = 6

	// maxHotkeyFile caps what the hotkey reads into memory. Bigger files go
	// through the window drop, which streams to disk instead.
	maxHotkeyFile  = 64 << 20
	maxHotkeyTotal = 256 << 20
	nimAdd         = 0
	nimDelete      = 2
	nimModify      = 1
	nifMessage     = 0x00000001
	nifIcon        = 0x00000002
	nifTip         = 0x00000004
	nifInfo        = 0x00000010
	modAlt         = 0x0001
	modControl     = 0x0002
	modShift       = 0x0004
	modWin         = 0x0008
	idiApplication = 32512
	tpmLeftAlign   = 0x0000
	tpmRightButton = 0x0002
	mfSeparator    = 0x00000800
	swShowNormal   = 1
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procGetMessageW                = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPostQuitMessage            = user32.NewProc("PostQuitMessage")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procRegisterHotKey             = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey           = user32.NewProc("UnregisterHotKey")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procLoadIconW                  = user32.NewProc("LoadIconW")
	procFillRect                   = user32.NewProc("FillRect")
	procFrameRect                  = user32.NewProc("FrameRect")
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procDestroyIcon                = user32.NewProc("DestroyIcon")
	procCreateIconIndirect         = user32.NewProc("CreateIconIndirect")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procSetCapture                 = user32.NewProc("SetCapture")
	procReleaseCapture             = user32.NewProc("ReleaseCapture")
	procSetFocus                   = user32.NewProc("SetFocus")
	procGetDpiForWindow            = user32.NewProc("GetDpiForWindow")
	procDrawIconEx                 = user32.NewProc("DrawIconEx")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procMonitorFromPoint           = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
	procIsFormatAvailable          = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procGetClassNameW              = user32.NewProc("GetClassNameW")
	procKeybdEvent                 = user32.NewProc("keybd_event")
	procBeginPaint                 = user32.NewProc("BeginPaint")
	procEndPaint                   = user32.NewProc("EndPaint")
	procSetTimer                   = user32.NewProc("SetTimer")
	procInvalidateRect             = user32.NewProc("InvalidateRect")
	procScreenToClient             = user32.NewProc("ScreenToClient")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procKillTimer                  = user32.NewProc("KillTimer")

	gdi32 = syscall.NewLazyDLL("gdi32.dll")

	procStretchDIBits          = gdi32.NewProc("StretchDIBits")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap           = gdi32.NewProc("CreateBitmap")
	procSetBitmapBits          = gdi32.NewProc("SetBitmapBits")
	procCreateRoundRectRgn     = gdi32.NewProc("CreateRoundRectRgn")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procEllipse                = gdi32.NewProc("Ellipse")
	// DrawTextW is exported by user32.dll, not gdi32.dll. Resolving it from the
	// wrong DLL panics on the first card paint and takes the tray down with it.
	procDrawTextW = user32.NewProc("DrawTextW")
	procMoveToEx  = gdi32.NewProc("MoveToEx")
	procLineTo    = gdi32.NewProc("LineTo")

	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragFinish      = shell32.NewProc("DragFinish")

	procShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW   = shell32.NewProc("ShellExecuteW")

	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	procGlobalFree      = kernel32.NewProc("GlobalFree")
	procGlobalLock      = kernel32.NewProc("GlobalLock")
	procGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	procGlobalSize      = kernel32.NewProc("GlobalSize")
	procRtlMoveMemory   = kernel32.NewProc("RtlMoveMemory")
)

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

type notifyIconData struct {
	size            uint32
	window          syscall.Handle
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            syscall.Handle
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            syscall.GUID
	balloonIcon     syscall.Handle
}

type point struct {
	x int32
	y int32
}

type rect struct {
	left   int32
	top    int32
	right  int32
	bottom int32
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

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	mask     syscall.Handle
	color    syscall.Handle
}

type msg struct {
	window  syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

// qrCard is everything the popup paints: the code, the photo count and the
// deadline. showQR builds it on the hotkey goroutine; only the pump thread
// draws it.
type qrCard struct {
	code    *qrFrame
	title   string
	expires time.Time
	kind    string
	id      string
	done    bool
	doneAt  time.Time
	count   int
}

// clipPhoto is one image from the clipboard or Explorer. Clipboard images
// keep their bytes; files copied in Explorer keep only a path and a small
// header, so a big selection is streamed from disk instead of read into RAM.
type clipPhoto struct {
	data []byte
	path string
	name string
}

// dropReply is the answer from POST /api/drop: one link per screenshot.
type dropReply struct {
	OK        bool      `json:"ok"`
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
	Count     int       `json:"count"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Type      string    `json:"type"`
}

// receiveReply is the answer from POST /api/receive: one disposable code
// that opens the gallery picker on the phone.
type receiveReply struct {
	OK        bool      `json:"ok"`
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type receiveStatus struct {
	OK    bool          `json:"ok"`
	State string        `json:"state"`
	Count int           `json:"count"`
	Files []receiveFile `json:"files"`
}

// receiveFile is the loopback-only view of one delivered photo. Path is
// never sent to the phone's page.
type receiveFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

var (
	stateMu sync.Mutex
	window  syscall.Handle
	appIcon syscall.Handle
	opts    Options
	ready   chan error
	done    chan struct{}

	// QR popup state. Only the tray (pump) thread touches qrWindow;
	// the hotkey goroutine hands the pixels over through qrCardState.
	qrMu              sync.Mutex
	qrCardState       *qrCard
	qrWindow          syscall.Handle
	qrWindowCard      *qrCard
	qrClassRegistered bool
	qrFontTitle       syscall.Handle
	qrFontSmall       syscall.Handle
	qrFontCheck       syscall.Handle

	// One receive card polls the server while it is open.
	receivePollMu   sync.Mutex
	receivePollStop chan struct{}

	receiveResultMu sync.Mutex
	receiveResult   receiveResultMessage

	// One inbox poll at a time, however slow the loopback answer is.
	phonePollMu sync.Mutex

	// Settings can change the two global shortcuts while the tray is running.
	// A request is handed to the window thread, which owns RegisterHotKey and
	// reports back once both bindings are in place (or the old pair is back).
	hotkeyMu      sync.Mutex
	hotkeyPending *hotkeyChange
	// hotkeysSuspended is true only while the desktop window is recording a
	// new shortcut. The bindings are then unregistered so Windows delivers the
	// key presses to the recorder rather than swallowing them as a global hotkey.
	hotkeysSuspended bool
	// The QR entrance is a short fade-and-lift, drawn by the pump thread.
	qrAnimX       int32
	qrAnimTargetY int32
	qrAnimFrame   int
)

type hotkeyChange struct {
	send    string
	receive string
	result  chan error
}

type receiveResultMessage struct {
	id    string
	count int
	files []string
	done  bool
}

func Available() bool {
	return true
}

func Start(options Options) error {
	if options.BaseURL == "" {
		options.BaseURL = "http://127.0.0.1:8778"
	}
	// The write routes are loopback-only by design: from the LAN address the
	// server sees a LAN RemoteAddr and answers 403, so the tray must talk
	// to loopback even though the window shows the LAN URL.
	options.loopback = loopbackOf(options.BaseURL)

	stateMu.Lock()
	opts = options
	ready = make(chan error, 1)
	done = make(chan struct{})
	stateMu.Unlock()

	go pump()

	select {
	case err := <-ready:
		return err
	case <-time.After(5 * time.Second):
		return errors.New("tray did not start in time")
	}
}

func Stop() {
	stateMu.Lock()
	handle := window
	finished := done
	stateMu.Unlock()

	if handle == 0 || finished == nil {
		return
	}

	procPostMessageW.Call(uintptr(handle), wmClose, 0, 0)

	select {
	case <-finished:
	case <-time.After(3 * time.Second):
	}
}

func pump() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := syscall.UTF16PtrFromString("HandDropTray")
	title, _ := syscall.UTF16PtrFromString("HandDrop")
	instance, _, _ := procGetModuleHandle.Call(0)

	class := wndClassEx{
		size:      uint32(unsafe.Sizeof(wndClassEx{})),
		wndProc:   syscall.NewCallback(windowProc),
		instance:  syscall.Handle(instance),
		className: className,
	}

	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		ready <- fmt.Errorf("register class: %v", err)
		return
	}

	handle, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0,
		// A hidden top-level window, not a message-only one: only the former
		// receives the shell's WM_DROPFILES when files are dropped on the tray
		// icon. It is never shown, so it stays out of the taskbar and Alt-Tab.
		0, 0,
		instance,
		0,
	)
	if handle == 0 {
		ready <- fmt.Errorf("create window: %v", err)
		return
	}

	stateMu.Lock()
	window = syscall.Handle(handle)
	current := opts
	stateMu.Unlock()

	addTrayIcon(window)
	procDragAcceptFiles.Call(uintptr(window), 1)
	procSetTimer.Call(uintptr(window), phoneTimerID, phonePollEvery, 0)

	// A restart can land while the previous instance is still letting go of
	// the shortcuts; without a retry the window would run hotkeyless until
	// the user touches a shortcut by hand. A few quick retries cover the
	// handover, and only a lasting conflict keeps the balloon.
	var hotkeyErr error
	for i := 0; i < 10; i++ {
		if hotkeyErr = applyHotkeys(handle, current); hotkeyErr == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if hotkeyErr != nil {
		notify("HandDrop", hotkeyErr.Error())
	}

	ready <- nil

	var message msg
	for {
		result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}

		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}

	close(done)
}

func windowProc(handle syscall.Handle, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmHotkey:
		switch wParam {
		case 1:
			go shareClipboard()
		case 2:
			go startReceive()
		}

	case wmCommand:
		// The menu is drawn by TrackPopupMenu, but a menu choice is also the
		// WM_COMMAND the system would send; handling it makes the commands
		// reachable by keyboard, by automation and by the probe.
		trayCommand(uintptr(uint16(wParam)))
		return 0

	case wmTimer:
		if wParam == phoneTimerID {
			go pollPhoneInbox()
		}
		return 0

	case trayMessage:
		switch uint32(lParam) & 0xffff {
		case wmLButtonUp:
			// The tray icon is the receive door: one click, one fresh code.
			startReceive()
		case wmRButtonUp:
			showMenu(handle)
		}

	case wmAppShowQR:
		showCardPopup()
		return 0

	case wmAppHotkeys:
		applyPendingHotkeys(handle)
		return 0

	case wmAppHotkeysPaused:
		setHotkeysPaused(handle, wParam != 0)
		return 0

	case wmDropFiles:
		if wParam != 0 {
			paths := droppedPaths(syscall.Handle(wParam))
			procDragFinish.Call(wParam)
			if drop := fileDropper; drop != nil && len(paths) > 0 {
				go drop(paths)
			}
		}
		return 0

	case wmClose:
		procKillTimer.Call(uintptr(handle), phoneTimerID)
		procUnregisterHotKey.Call(uintptr(handle), 1)
		procUnregisterHotKey.Call(uintptr(handle), 2)
		removeTrayIcon(handle)
		stateMu.Lock()
		icon := appIcon
		appIcon = 0
		stateMu.Unlock()
		if icon != 0 {
			procDestroyIcon.Call(uintptr(icon))
		}
		procDestroyWindow.Call(uintptr(handle))
		procPostQuitMessage.Call(0)
		return 0
	}

	result, _, _ := procDefWindowProcW.Call(uintptr(handle), uintptr(message), wParam, lParam)
	return result
}

func addTrayIcon(handle syscall.Handle) {
	icon := createTrayIcon()
	stateMu.Lock()
	appIcon = icon
	stateMu.Unlock()
	if icon == 0 {
		fallback, _, _ := procLoadIconW.Call(0, idiApplication)
		icon = syscall.Handle(fallback)
	}

	data := notifyIconData{
		window:          handle,
		id:              1,
		flags:           nifMessage | nifIcon | nifTip,
		callbackMessage: trayMessage,
		icon:            syscall.Handle(icon),
	}
	data.size = uint32(unsafe.Sizeof(data))
	copyTip(&data, trayTip())

	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&data)))
}

// createTrayIcon renders the transparent hand, not a tile, at the tray's size.
// It is the same embedded drawing as the executable, the taskbar and the web
// icon, so every place Explorer can show HandDrop looks like one product.
func createTrayIcon() syscall.Handle {
	const size = 32
	art := brand.Resize(brand.Icon(), size, size)
	if art == nil {
		return 0
	}

	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return 0
	}
	defer procReleaseDC.Call(0, screen)

	info := bitmapInfo{
		size:     40,
		width:    size,
		height:   -size,
		planes:   1,
		bitCount: 32,
	}
	var bits unsafe.Pointer
	bitmap, _, _ := procCreateDIBSection.Call(
		screen,
		uintptr(unsafe.Pointer(&info)),
		0,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bitmap == 0 || bits == nil {
		return 0
	}
	defer procDeleteObject.Call(bitmap)

	pixels := unsafe.Slice((*byte)(bits), size*size*4)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			i := art.PixOffset(x, y)
			p := (y*size + x) * 4
			pixels[p] = art.Pix[i+2]
			pixels[p+1] = art.Pix[i+1]
			pixels[p+2] = art.Pix[i]
			pixels[p+3] = art.Pix[i+3]
		}
	}

	// Keep the legacy mask in step with the alpha, so a tray host that does not
	// honour 32-bit icons still gets the silhouette instead of a dark square.
	stride := ((size + 15) / 16) * 2
	maskBits := make([]byte, stride*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if pixels[(y*size+x)*4+3] < 128 {
				maskBits[y*stride+x/8] |= 0x80 >> uint(x%8)
			}
		}
	}
	mask, _, _ := procCreateBitmap.Call(size, size, 1, 1, 0)
	if mask == 0 {
		return 0
	}
	if len(maskBits) > 0 {
		procSetBitmapBits.Call(mask, uintptr(len(maskBits)), uintptr(unsafe.Pointer(&maskBits[0])))
	}
	iconInfo := iconInfo{fIcon: 1, mask: syscall.Handle(mask), color: syscall.Handle(bitmap)}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&iconInfo)))
	procDeleteObject.Call(mask)
	return syscall.Handle(icon)
}

func removeTrayIcon(handle syscall.Handle) {
	data := notifyIconData{window: handle, id: 1}
	data.size = uint32(unsafe.Sizeof(data))
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

// Notify shows the same tray balloon the app uses for its own messages, so a
// finished transfer reaches the desktop notification centre instead of only
// the window.
func Notify(title, body string) { notify(title, body) }

func notify(title, body string) {
	stateMu.Lock()
	handle := window
	stateMu.Unlock()

	if handle == 0 {
		return
	}

	data := notifyIconData{
		window:    handle,
		id:        1,
		flags:     nifInfo,
		infoFlags: 1,
	}
	data.size = uint32(unsafe.Sizeof(data))
	copyTip(&data, "HandDrop")
	copyTo(data.infoTitle[:], title)
	copyTo(data.info[:], body)

	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

// showMenu is the tray's right-click surface. It is a HandDrop window, not a
// system menu: the system menu is white, uses the wrong type and cannot carry
// the hand mark, the live shortcuts and the app's hover language. The custom
// card is drawn by the tray thread and behaves like a menu (Escape, outside
// click, arrow keys), so it is a replacement rather than a popover.
func showMenu(handle syscall.Handle) {
	showTrayMenu(handle)
}

// trayCommand runs one item of the notification-area menu. Both the menu and
// WM_COMMAND land here, so there is a single implementation of each action.
func trayCommand(id uintptr) {
	switch id {
	case 1:
		// Raises the app window; the browser is only the last resort when the
		// window is not there at all.
		openWindow()
	case 2:
		go shareClipboard()
	case 3:
		go startReceive()
	case 4:
		go openReceivedFolder()
	case 5:
		// Quit is the app, not just the tray icon. The window owns the
		// process lifecycle; closing it lets main shut the server down too.
		if quitter != nil {
			quitter()
			return
		}
		stateMu.Lock()
		handle := window
		stateMu.Unlock()
		procPostMessageW.Call(uintptr(handle), wmClose, 0, 0)
	case 6:
		// Pausing belongs on the tray too: it is the one switch that changes
		// what the person on the phone sees, without opening the window.
		if pauseToggler != nil {
			// The flip is an HTTP round-trip plus a fetch; never hold the tray's
			// message loop while the window catches up.
			go pauseToggler()
		}
	}
}

// opener is set by main once the app window exists, so the tray's "Open
// HandDrop" raises that window instead of starting a browser.
var opener func() bool

func SetOpener(open func() bool) { opener = open }

// quitter closes the app window, not only the tray icon. It is set once the
// window exists; before that, Quit falls back to closing the tray.
var quitter func()

func SetQuitter(quit func()) { quitter = quit }

// pauseToggler flips the transfer switch through the window, so the tray and
// Settings share one code path and one toast.
var pauseToggler func()

func SetPauseToggler(toggle func()) { pauseToggler = toggle }

// transfersPaused is what the tray menu reads for its row label. The window
// writes it from every state response, so the menu cannot drift from Settings.
var transfersPaused atomic.Bool

// pauseBadge is stored as one pointer so a reader can never see the paused
// flag from one publish and the percentage from another.
type pauseBadge struct {
	paused, draining bool
	percent          int32
	drains           int32
}

var (
	pauseBadgeState atomic.Pointer[pauseBadge]
	// pauseStatusMu makes the compare-and-notify one step. Two publishers
	// racing with the same snapshot would otherwise both refresh the menu,
	// and the older one could win the pointer store.
	pauseStatusMu sync.Mutex
)

func SetTransfersPaused(paused bool) {
	SetPauseStatus(paused, false, 0, 0)
}

// SetPauseStatus carries the derived pause state to the tray: whether work is
// refused, whether hand-offs are still draining, and how far the set has got.
// The window publishes it after every state poll, so the menu cannot show a
// percentage after the last file has landed.
func SetPauseStatus(paused, draining bool, percent, drains int) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	if drains < 0 {
		drains = 0
	}
	next := &pauseBadge{paused: paused, draining: paused && draining, percent: int32(percent), drains: int32(drains)}
	pauseStatusMu.Lock()
	defer pauseStatusMu.Unlock()
	previous := pauseBadgeState.Load()
	changed := previous == nil || *previous != *next
	pauseBadgeState.Store(next)
	transfersPaused.Store(paused)
	if changed {
		notifyTrayMenu()
		updateTrayTip()
	}
}

func PauseStatus() (bool, bool, int, int) {
	badge := pauseBadgeState.Load()
	if badge == nil {
		return false, false, 0, 0
	}
	return badge.paused, badge.draining, int(badge.percent), int(badge.drains)
}

// TransfersPaused reports what the tray is painting, so tests can prove the
// window and the menu agree after either entry point toggles the switch.
func TransfersPaused() bool {
	return transfersPaused.Load()
}

// fileDropper carries files dropped on the tray icon into the app window,
// which owns expanding folders and starting the batch.
var fileDropper func([]string)

func SetFileDropper(drop func([]string)) { fileDropper = drop }

func openWindow() {
	if opener != nil && opener() {
		return
	}
	// The window must talk to loopback: its state, uploads and receive codes
	// are local-only by design. Opening the LAN address from the PC would
	// arrive with a LAN RemoteAddr and be refused.
	target, _ := syscall.UTF16PtrFromString(loopbackURL() + "/")
	verb, _ := syscall.UTF16PtrFromString("open")
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
}

func openReceivedFolder() {
	// The Settings drawer can change the destination at runtime. Let the
	// loopback handler resolve the current folder instead of keeping a stale
	// copy of the startup path in the tray.
	request, err := http.NewRequest(http.MethodPost, loopbackURL()+"/api/received/open", nil)
	if err != nil {
		return
	}
	client := localhttp.Client(5 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		notify("HandDrop", "Could not open the received folder.")
		return
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		notify("HandDrop", "Could not open the received folder.")
	}
}

func unregisterHotkeys(handle uintptr) {
	procUnregisterHotKey.Call(handle, 1)
	procUnregisterHotKey.Call(handle, 2)
}

// SetHotkeysPaused removes both global shortcuts while the window is recording
// a replacement, then puts the current pair back. It is asynchronous on
// purpose: the caller is the recorder, which must stay responsive.
func SetHotkeysPaused(paused bool) {
	stateMu.Lock()
	handle := window
	stateMu.Unlock()
	if handle == 0 {
		return
	}
	value := uintptr(0)
	if paused {
		value = 1
	}
	procPostMessageW.Call(uintptr(handle), wmAppHotkeysPaused, value, 0)
}

func setHotkeysPaused(handle syscall.Handle, paused bool) {
	if paused {
		unregisterHotkeys(uintptr(handle))
		stateMu.Lock()
		hotkeysSuspended = true
		stateMu.Unlock()
		return
	}

	stateMu.Lock()
	wasPaused := hotkeysSuspended
	hotkeysSuspended = false
	current := opts
	stateMu.Unlock()
	if !wasPaused {
		return
	}
	if err := registerHotkeys(uintptr(handle), current); err != nil {
		log.Printf("hotkeys: resume failed: %v", err)
	}
}

func applyHotkeys(handle uintptr, options Options) error {
	unregisterHotkeys(handle)
	if err := registerHotkeys(handle, options); err != nil {
		unregisterHotkeys(handle)
		return err
	}
	return nil
}

func registerHotkeys(handle uintptr, options Options) error {
	type binding struct {
		id    uintptr
		name  string
		value string
		mods  uint32
		key   uint32
	}
	bindings := []binding{
		{id: 1, name: "Send", value: options.Hotkey},
		{id: 2, name: "Receive", value: options.ReceiveHotkey},
	}

	active := make([]binding, 0, len(bindings))
	for _, binding := range bindings {
		if binding.value == "" {
			continue
		}
		mods, key, err := parseHotkey(binding.value)
		if err != nil {
			return fmt.Errorf("%s shortcut %q is not supported", binding.name, binding.value)
		}
		binding.mods = mods
		binding.key = key
		active = append(active, binding)
	}

	for _, binding := range active {
		if ok, _, _ := procRegisterHotKey.Call(handle, binding.id, uintptr(binding.mods), uintptr(binding.key)); ok == 0 {
			return fmt.Errorf("%s shortcut %s is already in use by another app", binding.name, binding.value)
		}
	}
	return nil
}

// SetHotkeys updates both global shortcuts in the running tray. The window
// thread performs the unregister/register pair, so WM_HOTKEY delivery stays on
// the same message queue; the call returns only after Windows accepted both.
func SetHotkeys(send, receive string) error {
	if _, err := hotkey.Normalize(send); err != nil {
		//lint:ignore ST1005 shown verbatim in the Settings drawer
		return errors.New("That Send shortcut is not supported")
	}
	if _, err := hotkey.Normalize(receive); err != nil {
		//lint:ignore ST1005 shown verbatim in the Settings drawer
		return errors.New("That Receive shortcut is not supported")
	}
	if send == receive {
		//lint:ignore ST1005 shown verbatim in the Settings drawer
		return errors.New("Send and Receive cannot use the same shortcut")
	}

	stateMu.Lock()
	handle := window
	stateMu.Unlock()
	if handle == 0 {
		return errors.New("the desktop tray is not running")
	}

	request := &hotkeyChange{send: send, receive: receive, result: make(chan error, 1)}
	hotkeyMu.Lock()
	if hotkeyPending != nil {
		hotkeyMu.Unlock()
		return errors.New("another shortcut change is already in progress")
	}
	hotkeyPending = request
	hotkeyMu.Unlock()

	procPostMessageW.Call(uintptr(handle), wmAppHotkeys, 0, 0)

	select {
	case err := <-request.result:
		return err
	case <-time.After(3 * time.Second):
		hotkeyMu.Lock()
		if hotkeyPending == request {
			hotkeyPending = nil
		}
		hotkeyMu.Unlock()
		return errors.New("the desktop tray did not answer")
	}
}

func applyPendingHotkeys(handle syscall.Handle) {
	hotkeyMu.Lock()
	request := hotkeyPending
	hotkeyPending = nil
	hotkeyMu.Unlock()
	if request == nil {
		return
	}

	stateMu.Lock()
	previous := opts
	stateMu.Unlock()

	next := previous
	next.Hotkey = request.send
	next.ReceiveHotkey = request.receive
	// The save arrives after the recorder has captured the key, so it is safe
	// (and necessary) to register here: a conflict must fail the request and
	// roll back, not be discovered later when the recorder closes.
	if err := applyHotkeys(uintptr(handle), next); err != nil {
		if rollbackErr := applyHotkeys(uintptr(handle), previous); rollbackErr != nil {
			log.Printf("hotkeys: rollback failed: %v", rollbackErr)
		}
		request.result <- err
		return
	}

	stateMu.Lock()
	opts.Hotkey = request.send
	opts.ReceiveHotkey = request.receive
	stateMu.Unlock()
	updateTrayTip()
	request.result <- nil
}

func trayTip() string {
	stateMu.Lock()
	current := opts
	stateMu.Unlock()
	paused, draining, percent, drains := PauseStatus()
	switch {
	case paused && draining && drains > 1:
		return fmt.Sprintf("HandDrop · paused · finishing %d hand-offs · %d%%", drains, percent)
	case paused && draining:
		return fmt.Sprintf("HandDrop · paused · finishing hand-off · %d%%", percent)
	case paused:
		return "HandDrop · transfers paused · click to resume"
	default:
		return fmt.Sprintf("HandDrop · click to receive · %s sends · %s receives", current.Hotkey, current.ReceiveHotkey)
	}
}

func updateTrayTip() {
	stateMu.Lock()
	handle := window
	stateMu.Unlock()
	if handle == 0 {
		return
	}

	data := notifyIconData{window: handle, id: 1, flags: nifTip}
	data.size = uint32(unsafe.Sizeof(data))
	copyTip(&data, trayTip())
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

func shareClipboard() {
	photos, err := clipboardPhotos()
	if err != nil && isExplorerForeground() {
		// The user clicked a file instead of copying it: fetch the
		// Explorer selection the way Explorer would, then read it back.
		pressCtrlC()
		time.Sleep(350 * time.Millisecond)
		photos, err = clipboardPhotos()
	}
	if err != nil {
		log.Printf("hotkey: nothing to send (%v)", err)
		notify("HandDrop", err.Error())
		return
	}

	info, err := createDrop(photos)
	if err != nil {
		log.Printf("hotkey: upload failed (%v)", err)
		notify("HandDrop", "Upload failed: "+err.Error())
		return
	}

	log.Printf("hotkey: shared %d photo(s) as drop %s", len(photos), info.ID)
	// No browser: one small card with this batch's own QR, right where the
	// user is working, not in a corner.
	if err := showQR(info); err != nil {
		log.Printf("hotkey: qr card failed (%v)", err)
		go discardDrop(info.ID)
		notify("HandDrop", "Could not show the QR card. Try again.")
	}
}

// loopbackOf rewrites a LAN base URL to its loopback equivalent,
// keeping the port. Unknown shapes pass through untouched.
func loopbackOf(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Port() == "" {
		return base
	}
	u.Host = "127.0.0.1:" + u.Port()
	return u.String()
}

func loopbackURL() string {
	stateMu.Lock()
	defer stateMu.Unlock()
	if opts.loopback != "" {
		return opts.loopback
	}
	return opts.BaseURL
}

// createDrop uploads the whole selection and gets back the one link that
// opens it. The QR is drawn from that URL, so no two batches share a code.
func createDrop(photos []clipPhoto) (dropReply, error) {
	if len(photos) == 0 {
		return dropReply{}, errors.New("no photos to send")
	}

	// Stream the multipart body while the server reads it. Copying a whole
	// selection into bytes.Buffer first doubled peak memory for Explorer files.
	pipeReader, pipeWriter := io.Pipe()
	writer := multipart.NewWriter(pipeWriter)
	writeDone := make(chan error, 1)
	go func() {
		var writeErr error
		for _, photo := range photos {
			part, err := writer.CreateFormFile("file", photo.name)
			if err != nil {
				writeErr = err
				break
			}
			if photo.path != "" {
				file, err := os.Open(photo.path)
				if err != nil {
					writeErr = err
					break
				}
				_, writeErr = io.Copy(part, file)
				file.Close()
			} else {
				_, writeErr = part.Write(photo.data)
			}
			if writeErr != nil {
				break
			}
		}
		if writeErr == nil {
			writeErr = writer.Close()
		}
		if writeErr != nil {
			pipeWriter.CloseWithError(writeErr)
		} else {
			pipeWriter.Close()
		}
		writeDone <- writeErr
	}()

	request, err := http.NewRequest(http.MethodPost, loopbackURL()+"/api/drop", pipeReader)
	if err != nil {
		pipeWriter.Close()
		return dropReply{}, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())

	client := localhttp.Client(60 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		pipeReader.Close()
		return dropReply{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		pipeReader.Close()
		<-writeDone
		return dropReply{}, fmt.Errorf("server answered %s", response.Status)
	}
	if writeErr := <-writeDone; writeErr != nil {
		return dropReply{}, writeErr
	}
	if response.StatusCode != http.StatusOK {
		return dropReply{}, fmt.Errorf("server answered %s", response.Status)
	}

	var reply dropReply
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return dropReply{}, err
	}
	if !reply.OK || reply.URL == "" || reply.ID == "" {
		return dropReply{}, errors.New("server did not return a link")
	}
	return reply, nil
}

// discardDrop spends the link as soon as its popup goes away.
func discardDrop(id string) {
	if id == "" {
		return
	}
	request, err := http.NewRequest(http.MethodDelete, loopbackURL()+"/api/drop/"+url.PathEscape(id), nil)
	if err != nil {
		return
	}
	client := localhttp.Client(5 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		return
	}
	response.Body.Close()
}

// clipboardPhotos accepts, in order: files copied in Explorer (the whole
// selection), raw PNG bytes (what the Snipping Tool and Office put on the
// clipboard), and a classic bitmap or its DIBV5 sibling (PrtScn, Paint,
// browsers). Files win when both are present, so a multi-selection is not
// reduced to its first preview.
func clipboardPhotos() ([]clipPhoto, error) {
	if opened, _, _ := procOpenClipboard.Call(0); opened == 0 {
		return nil, errors.New("clipboard is busy")
	}
	defer procCloseClipboard.Call()

	if available, _, _ := procIsFormatAvailable.Call(cfHDrop); available != 0 {
		return hdropPhotos()
	}

	if format := pngFormat(); format != 0 {
		if available, _, _ := procIsFormatAvailable.Call(format); available != 0 {
			if data, err := lockedBytes(format); err == nil && isPNG(data) {
				return []clipPhoto{{data: data, name: clipboardName(".png")}}, nil
			}
		}
	}

	for _, format := range []uintptr{cfDIB, cfDIBV5} {
		if available, _, _ := procIsFormatAvailable.Call(format); available == 0 {
			continue
		}
		raw, err := lockedBytes(format)
		if err != nil || len(raw) < 40 {
			continue
		}
		picture, err := decodeDIB(raw)
		if err != nil {
			continue
		}
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, picture); err != nil {
			return nil, err
		}
		return []clipPhoto{{data: encoded.Bytes(), name: clipboardName(".png")}}, nil
	}

	return nil, errors.New("copy an image or image file first")
}

// isExplorerForeground reports whether the focused window is an Explorer
// file view or the desktop itself, where Ctrl+C yields the selection.
func isExplorerForeground() bool {
	handle, _, _ := procGetForegroundWindow.Call()
	if handle == 0 {
		return false
	}
	var class [256]uint16
	n, _, _ := procGetClassNameW.Call(handle, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	if n == 0 {
		return false
	}
	return isExplorerClass(syscall.UTF16ToString(class[:n]))
}

func isExplorerClass(class string) bool {
	switch class {
	case "CabinetWClass", "ExploreWClass", "Progman", "WorkerW":
		return true
	}
	return false
}

// pressCtrlC copies the foreground Explorer selection to the clipboard.
func pressCtrlC() {
	const vkControl = 0x11
	const vkC = 0x43
	const keyUp = 0x0002
	procKeybdEvent.Call(vkControl, 0, 0, 0)
	procKeybdEvent.Call(vkC, 0, 0, 0)
	procKeybdEvent.Call(vkC, 0, keyUp, 0)
	procKeybdEvent.Call(vkControl, 0, keyUp, 0)
}

func clipboardName(ext string) string {
	return "clipboard-" + time.Now().Format("150405") + ext
}

// lockedBytes copies the bytes of an already-open clipboard format.
func lockedBytes(format uintptr) ([]byte, error) {
	handle, _, _ := procGetClipboardData.Call(format)
	if handle == 0 {
		return nil, errors.New("clipboard has no image")
	}

	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		return nil, errors.New("clipboard is locked")
	}
	defer procGlobalUnlock.Call(handle)

	size, _, _ := procGlobalSize.Call(handle)
	if size == 0 || size > maxHotkeyFile {
		return nil, errors.New("image is too big for the hotkey")
	}

	return clipboardBytes(pointer, int(size)), nil
}

func pngFormat() uintptr {
	name, _ := syscall.UTF16PtrFromString("PNG")
	format, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
	return format
}

func isPNG(data []byte) bool {
	return len(data) >= 8 &&
		data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4e && data[3] == 0x47 &&
		data[4] == 0x0d && data[5] == 0x0a && data[6] == 0x1a && data[7] == 0x0a
}

// droppedPaths reads the files out of an HDROP. The window that took the drop
// still owns the handle and has to DragFinish it.
func droppedPaths(handle syscall.Handle) []string {
	count, _, _ := procDragQueryFileW.Call(uintptr(handle), ^uintptr(0), 0, 0)
	paths := make([]string, 0, count)
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFileW.Call(uintptr(handle), index, 0, 0)
		if length == 0 || length > 32767 {
			continue
		}
		buf := make([]uint16, length+1)
		procDragQueryFileW.Call(uintptr(handle), index, uintptr(unsafe.Pointer(&buf[0])), uintptr(length+1))
		paths = append(paths, syscall.UTF16ToString(buf))
	}
	return paths
}

// hdropPhotos reads every file in an Explorer selection. The bytes go
// as-is; the extension is normalized when they match a known photo, so the
// phone still opens them inline.
func hdropPhotos() ([]clipPhoto, error) {
	handle, _, _ := procGetClipboardData.Call(cfHDrop)
	if handle == 0 {
		return nil, errors.New("copy an image or image file first")
	}
	// Do not DragFinish an HDROP owned by the clipboard: the clipboard
	// frees it. Finishing it here can pull the data out from under Explorer.
	count, _, _ := procDragQueryFileW.Call(handle, 0xffffffff, 0, 0)
	if count == 0 {
		return nil, errors.New("copy an image or image file first")
	}

	photos := make([]clipPhoto, 0, count)
	var total int64
	for index := uintptr(0); index < count; index++ {
		length, _, _ := procDragQueryFileW.Call(handle, index, 0, 0)
		if length == 0 || length > 32767 {
			continue
		}
		buf := make([]uint16, length+1)
		procDragQueryFileW.Call(handle, index, uintptr(unsafe.Pointer(&buf[0])), uintptr(length+1))
		path := syscall.UTF16ToString(buf)

		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Size() > maxHotkeyFile {
			return nil, errors.New("one of those files is too big for the hotkey - drop them in the window instead")
		}
		total += info.Size()
		if total > maxHotkeyTotal {
			return nil, errors.New("that selection is too big for the hotkey - drop it in the window instead")
		}
		header := make([]byte, 512)
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		n, _ := file.Read(header)
		file.Close()
		if n == 0 {
			continue
		}
		header = header[:n]
		photos = append(photos, clipPhoto{path: path, data: header, name: photoName(path, header)})
	}

	if len(photos) == 0 {
		return nil, errors.New("could not read those files")
	}
	return photos, nil
}

// photoName keeps the file's own name but fixes the extension when the
// bytes are a known photo, so the phone opens them inline.
func photoName(path string, data []byte) string {
	name := storage.SafeBase(filepath.Base(path))
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if stem == "" || stem == "file" {
		return clipboardName(imageExt(data, ""))
	}
	return stem + imageExt(data, filepath.Ext(name))
}

// imageExt maps detected bytes to a server-friendly extension, keeping the
// original one when the bytes are not a known photo.
func imageExt(data []byte, original string) string {
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return ".jpg"
	}
	if isPNG(data) {
		return ".png"
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return ".gif"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp"
	}
	ext := strings.ToLower(original)
	if ext == "" {
		return ".png"
	}
	return ext
}

// qrFrame is a pre-scaled square of BGRA pixels ready for StretchDIBits.
type qrFrame struct {
	pix  []byte
	size int
}

// showQR builds a card with only this batch's QR. The pump thread owns the
// actual window.
func showQR(info dropReply) error {
	// Render at the exact size the card paints: a QR resampled from a
	// different size can lose a module and stop scanning.
	encoded, err := qr.PNG(info.URL, qrImage)
	if err != nil {
		return err
	}
	picture, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		return err
	}

	count := info.Count
	if count < 1 {
		count = 1
	}
	card := &qrCard{
		code:    toBGRA(picture, qrImage),
		expires: info.ExpiresAt,
		kind:    "send",
		id:      info.ID,
		count:   count,
	}

	// The previous card dies the moment a new QR replaces it.
	retireCard(replaceCard(card))

	stateMu.Lock()
	handle := window
	stateMu.Unlock()
	if handle == 0 {
		return errors.New("tray is gone")
	}
	procPostMessageW.Call(uintptr(handle), wmAppShowQR, 0, 0)
	return nil
}

func receiveTitle(count int) string {
	switch {
	case count == 1:
		return "1 photo received"
	case count > 1:
		return fmt.Sprintf("%d photos received", count)
	default:
		return "Photo received"
	}
}

// startReceive is the tray door: one click opens a fresh, disposable code
// that takes the phone straight to its gallery picker.
func startReceive() {
	if hasOpenReceive() {
		stateMu.Lock()
		handle := window
		stateMu.Unlock()
		if handle != 0 {
			procPostMessageW.Call(uintptr(handle), wmAppShowQR, 0, 0)
		}
		return
	}

	go func() {
		info, err := createReceive()
		if err != nil {
			log.Printf("tray: receive code failed (%v)", err)
			notify("HandDrop", "Could not create a receive code.")
			return
		}
		if err := showReceive(info); err != nil {
			log.Printf("tray: receive card failed (%v)", err)
			go cancelReceive(info.ID)
			notify("HandDrop", "Could not show the receive code.")
		}
	}()
}

func hasOpenReceive() bool {
	qrMu.Lock()
	defer qrMu.Unlock()

	card := qrCardState
	return card != nil && card.kind == "receive" && !card.done && time.Now().Before(card.expires)
}

// pollPhoneInbox drains the photos sent through the stable /phone page.
// They are already saved; this is only the clipboard question.
func pollPhoneInbox() {
	if !phonePollMu.TryLock() {
		return
	}
	defer phonePollMu.Unlock()

	client := localhttp.Client(4 * time.Second)
	response, err := client.Get(loopbackURL() + "/api/phone/inbox")
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return
	}

	var reply struct {
		Count int           `json:"count"`
		Files []receiveFile `json:"files"`
	}
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return
	}

	paths := make([]string, 0, len(reply.Files))
	for _, file := range reply.Files {
		if file.Path != "" {
			paths = append(paths, file.Path)
		}
	}
	if len(paths) == 0 {
		return
	}

	log.Printf("phone: %d photos arrived through /phone", len(paths))
	notify("HandDrop", phoneArrivalTitle(len(paths)))
	go promptReceive(len(paths), paths)
}

func phoneArrivalTitle(count int) string {
	if count == 1 {
		return "1 photo received from your phone"
	}
	return fmt.Sprintf("%d photos received from your phone", count)
}

func createReceive() (receiveReply, error) {
	request, err := http.NewRequest(http.MethodPost, loopbackURL()+"/api/receive", nil)
	if err != nil {
		return receiveReply{}, err
	}

	client := localhttp.Client(10 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		return receiveReply{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return receiveReply{}, fmt.Errorf("server answered %s", response.Status)
	}

	var reply receiveReply
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		return receiveReply{}, err
	}
	if !reply.OK || reply.ID == "" || reply.URL == "" {
		return receiveReply{}, errors.New("server did not return a code")
	}
	return reply, nil
}

// showReceive builds the receive card: the phone's QR, the countdown and
// the same close button as a send card.
func showReceive(info receiveReply) error {
	encoded, err := qr.PNG(info.URL, qrImage)
	if err != nil {
		return err
	}
	picture, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		return err
	}

	card := &qrCard{
		code:    toBGRA(picture, qrImage),
		expires: info.ExpiresAt,
		kind:    "receive",
		id:      info.ID,
	}

	retireCard(replaceCard(card))

	stateMu.Lock()
	handle := window
	stateMu.Unlock()
	if handle == 0 {
		return errors.New("tray is gone")
	}
	procPostMessageW.Call(uintptr(handle), wmAppShowQR, 0, 0)
	return nil
}

// replaceCard swaps the card the popup paints and returns what was there,
// so its link can be spent or cancelled at the same moment.
func replaceCard(card *qrCard) (kind, id string, done bool) {
	qrMu.Lock()
	previous := qrCardState
	qrCardState = card
	if previous != nil {
		kind, id, done = previous.kind, previous.id, previous.done
	}
	qrMu.Unlock()
	return kind, id, done
}

func retireCard(kind, id string, done bool) {
	if id == "" {
		return
	}
	switch {
	case kind == "send":
		go discardDrop(id)
	case kind == "receive" && !done:
		go cancelReceive(id)
	}
}

func takeReceiveResult(id string) (int, []string, bool) {
	receiveResultMu.Lock()
	defer receiveResultMu.Unlock()

	if !receiveResult.done || receiveResult.id != id {
		return 0, nil, false
	}
	count := receiveResult.count
	files := receiveResult.files
	if len(files) > 0 {
		files = append([]string(nil), files...)
	}
	receiveResult = receiveResultMessage{}
	return count, files, true
}

func receiveArrived(files []string, count int) {
	qrMu.Lock()
	card := qrCardState
	if card != nil && card.kind == "receive" && !card.done {
		card.done = true
		card.doneAt = time.Now()
		card.count = count
		card.title = receiveTitle(count)
	}
	qrMu.Unlock()

	stopReceivePoll()
	if qrWindow != 0 {
		procInvalidateRect.Call(uintptr(qrWindow), 0, 0)
	}
	notify("HandDrop", receiveTitle(count))

	// The card already says the photos are on the PC. Ask before replacing
	// the clipboard; the files themselves stay in the destination folder.
	if len(files) > 0 {
		go promptReceive(count, files)
	}
}

func fetchReceive(id string) (receiveStatus, error) {
	client := localhttp.Client(4 * time.Second)
	response, err := client.Get(loopbackURL() + "/api/receive/" + url.PathEscape(id))
	if err != nil {
		return receiveStatus{}, err
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusGone {
		return receiveStatus{State: "expired"}, nil
	}
	if response.StatusCode != http.StatusOK {
		return receiveStatus{}, fmt.Errorf("server answered %s", response.Status)
	}

	var status receiveStatus
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		return receiveStatus{}, err
	}
	return status, nil
}

func beginReceivePoll(id string) {
	stopReceivePoll()

	stop := make(chan struct{})
	receivePollMu.Lock()
	receivePollStop = stop
	receivePollMu.Unlock()

	go func() {
		ticker := time.NewTicker(900 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
			}

			status, err := fetchReceive(id)
			if err != nil {
				continue
			}
			if status.State == "pending" {
				// The compact hotkey card has no room for folder/ZIP options.
				// It uses the saved PC preference so the hand-off still lands
				// somewhere predictable instead of staying staged forever.
				if err := saveReceive(id); err != nil {
					continue
				}
				continue
			}
			if status.State == "done" {
				paths := make([]string, 0, len(status.Files))
				for _, file := range status.Files {
					if file.Path != "" {
						paths = append(paths, file.Path)
					}
				}

				receiveResultMu.Lock()
				receiveResult = receiveResultMessage{id: id, count: status.Count, files: paths, done: true}
				receiveResultMu.Unlock()
				return
			}
		}
	}()
}

func stopReceivePoll() {
	receivePollMu.Lock()
	defer receivePollMu.Unlock()

	if receivePollStop != nil {
		close(receivePollStop)
		receivePollStop = nil
	}
}

func cancelReceive(id string) {
	if id == "" {
		return
	}
	request, err := http.NewRequest(http.MethodDelete, loopbackURL()+"/api/receive/"+url.PathEscape(id), nil)
	if err != nil {
		return
	}
	client := localhttp.Client(5 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		return
	}
	response.Body.Close()
}

func saveReceive(id string) error {
	if id == "" {
		return errors.New("missing receive id")
	}
	request, err := http.NewRequest(http.MethodPost, loopbackURL()+"/api/receive/"+url.PathEscape(id)+"/save", nil)
	if err != nil {
		return err
	}
	client := localhttp.Client(10 * time.Second)
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("save returned %s", response.Status)
	}
	return nil
}

// promptReceive is the PC's half of the hand-off: the photos are already in
// the destination folder, and Yes puts them on the Windows clipboard.
func promptReceive(count int, paths []string) {
	// Let the card paint its success state before the dialog covers it.
	time.Sleep(250 * time.Millisecond)

	text := "1 photo received from your phone.\n\nCopy it to the clipboard?"
	if count != 1 {
		text = fmt.Sprintf("%d photos received from your phone.\n\nCopy them to the clipboard?", count)
	}

	title, _ := syscall.UTF16PtrFromString("HandDrop")
	body, _ := syscall.UTF16PtrFromString(text)
	result, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(body)),
		uintptr(unsafe.Pointer(title)),
		uintptr(mbYesNo|mbIconQuestion|mbTopmost|mbSetForeground),
	)
	if result != idYes {
		return
	}

	if err := copyFilesToClipboard(paths); err != nil {
		log.Printf("receive: could not copy to the clipboard (%v)", err)
		notify("HandDrop", "Could not copy the photos.")
		return
	}
	if count == 1 {
		notify("HandDrop", "Photo copied to the clipboard.")
		return
	}
	notify("HandDrop", "Photos copied to the clipboard.")
}

// dropFileBytes builds the CF_HDROP payload: a DROPFILES header followed by
// the absolute paths as UTF-16, each NUL terminated and the list double NUL
// terminated.
func dropFileBytes(paths []string) ([]byte, error) {
	clean := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" {
			continue
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		clean = append(clean, abs)
	}
	if len(clean) == 0 {
		return nil, errors.New("no files to copy")
	}

	header := make([]byte, 20)
	binary.LittleEndian.PutUint32(header[0:4], 20)  // pFiles: where the list starts
	binary.LittleEndian.PutUint32(header[16:20], 1) // fWide: UTF-16 paths

	var buf bytes.Buffer
	buf.Write(header)
	for _, path := range clean {
		units, err := syscall.UTF16FromString(path)
		if err != nil {
			return nil, err
		}
		for _, unit := range units {
			if err := binary.Write(&buf, binary.LittleEndian, unit); err != nil {
				return nil, err
			}
		}
	}
	if err := binary.Write(&buf, binary.LittleEndian, uint16(0)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func openClipboardForWrite() bool {
	for attempt := 0; attempt < 5; attempt++ {
		if opened, _, _ := procOpenClipboard.Call(0); opened != 0 {
			return true
		}
		time.Sleep(40 * time.Millisecond)
	}
	return false
}

func setClipboardBytes(format uintptr, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty clipboard data")
	}

	handle, _, _ := procGlobalAlloc.Call(uintptr(gmemMoveable), uintptr(len(data)))
	if handle == 0 {
		return errors.New("clipboard allocation failed")
	}

	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		procGlobalFree.Call(handle)
		return errors.New("clipboard lock failed")
	}
	procRtlMoveMemory.Call(pointer, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	procGlobalUnlock.Call(handle)

	if ok, _, _ := procSetClipboardData.Call(format, handle); ok == 0 {
		procGlobalFree.Call(handle)
		return errors.New("clipboard rejected the data")
	}
	return nil
}

func pngForClipboard(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isPNG(data) {
		return data, nil
	}

	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func copyFilesToClipboard(paths []string) error {
	files, err := dropFileBytes(paths)
	if err != nil {
		return err
	}

	var preview []byte
	for _, path := range paths {
		if path == "" {
			continue
		}
		if data, err := pngForClipboard(path); err == nil {
			preview = data
		}
		break
	}

	if !openClipboardForWrite() {
		return errors.New("clipboard is busy")
	}
	defer procCloseClipboard.Call()

	if ok, _, _ := procEmptyClipboard.Call(); ok == 0 {
		return errors.New("could not clear the clipboard")
	}
	if err := setClipboardBytes(cfHDrop, files); err != nil {
		return err
	}

	// The file list is the reliable format; PNG is the convenience format
	// so a single photo also pastes into an image editor.
	if len(preview) > 0 {
		if format := pngFormat(); format != 0 {
			_ = setClipboardBytes(format, preview)
		}
	}
	return nil
}

func describePhoto(info dropReply) string {
	size := humanSize(info.Size)
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(info.Name)), ".")
	if ext == "" || len(ext) > 5 {
		return size
	}
	return size + " · " + ext
}

func humanSize(bytes int64) string {
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	}
}

// toBGRA scales any image to a size x size square of BGRA pixels.
func toBGRA(src image.Image, size int) *qrFrame {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 || size <= 0 {
		return &qrFrame{size: size}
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
	return &qrFrame{pix: pix, size: size}
}

// toSquareBGRA center-crops to a square before scaling, so the preview is
// not a stretched version of a wide screen grab.
func toSquareBGRA(src image.Image, size int) *qrFrame {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || size <= 0 {
		return &qrFrame{size: size}
	}

	side := w
	if h < side {
		side = h
	}
	ox := bounds.Min.X + (w-side)/2
	oy := bounds.Min.Y + (h-side)/2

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
	return &qrFrame{pix: pix, size: size}
}

// showCardPopup creates (or moves and refreshes) the QR card. It runs on
// the tray thread and puts the card beside the cursor, not in a far corner.
func showCardPopup() {
	qrMu.Lock()
	card := qrCardState
	qrMu.Unlock()
	if card == nil {
		return
	}

	stateMu.Lock()
	target := window
	stateMu.Unlock()
	if target == 0 {
		return
	}

	// A send card replaces a receive card; its poll must stop before the
	// window starts painting a different QR.
	if card.kind != "receive" {
		stopReceivePoll()
	}

	registerQRClass()

	x, y := popupPosition()
	if qrWindow != 0 {
		qrWindowCard = card
		startCardAnimation(qrWindow, x, y)
		resetQRTimer()
		if card.kind == "receive" && !card.done {
			beginReceivePoll(card.id)
		}
		return
	}

	className, _ := syscall.UTF16PtrFromString("HandDropQR")
	title, _ := syscall.UTF16PtrFromString("HandDrop QR")
	instance, _, _ := procGetModuleHandle.Call(0)
	handle, _, _ := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup|wsVisible,
		uintptr(x), uintptr(y), qrCardW, qrCardH,
		0, 0,
		instance,
		0,
	)
	if handle == 0 {
		log.Printf("hotkey: qr card creation failed (%v)", syscall.GetLastError())
		return
	}

	region, _, _ := procCreateRoundRectRgn.Call(0, 0, qrCardW+1, qrCardH+1, 20, 20)
	if region != 0 {
		procSetWindowRgn.Call(handle, region, 1)
	}

	qrWindow = syscall.Handle(handle)
	qrWindowCard = card
	resetQRTimer()
	if card.kind == "receive" && !card.done {
		beginReceivePoll(card.id)
	}
	// A short fade and lift makes the card feel placed rather than pasted over
	// the screen. The explicit alpha also keeps it visible when Windows
	// refuses a layered animation.
	startCardAnimation(syscall.Handle(handle), x, y)
	log.Printf("card shown at %d,%d", x, y)
}

// popupPosition puts the card beside the Explorer window whose files the user
// just selected. The shortcut is global, so the pointer can be on another
// monitor; following the focused file window keeps the code next to the files
// instead of on the screen the mouse happens to be resting on.
func popupPosition() (int32, int32) {
	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))

	if handle, _, _ := procGetForegroundWindow.Call(); handle != 0 {
		var class [256]uint16
		n, _, _ := procGetClassNameW.Call(handle, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		if n != 0 && isExplorerClass(syscall.UTF16ToString(class[:n])) {
			var frame rect
			if ok, _, _ := procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&frame))); ok != 0 &&
				frame.right > frame.left && frame.bottom > frame.top {
				// If the pointer is over the file view, the card belongs beside
				// the pointer: that is the file the user is looking at. If the
				// pointer is resting on another monitor, follow the Explorer
				// window instead of appearing on the wrong screen.
				if cursor.x >= frame.left && cursor.x <= frame.right &&
					cursor.y >= frame.top && cursor.y <= frame.bottom {
					return clampPopup(cursor.x+18, cursor.y+18, monitorWorkArea(cursor))
				}

				area := monitorWorkArea(point{
					x: (frame.left + frame.right) / 2,
					y: (frame.top + frame.bottom) / 2,
				})
				x := frame.right - qrCardW - 20
				if x < frame.left+20 {
					x = frame.left + 20
				}
				y := frame.top + 76
				return clampPopup(x, y, area)
			}
		}
	}

	area := monitorWorkArea(cursor)
	return clampPopup(cursor.x+18, cursor.y+18, area)
}

// clampPopup keeps a card inside the monitor's work area. It is the last word
// for both the Explorer-anchored and pointer-fallback placements.
func clampPopup(x, y int32, area rect) (int32, int32) {
	if x+qrCardW > area.right-8 {
		x = area.right - qrCardW - 8
	}
	if y+qrCardH > area.bottom-8 {
		y = area.bottom - qrCardH - 8
	}
	if x < area.left+8 {
		x = area.left + 8
	}
	if y < area.top+8 {
		y = area.top + 8
	}
	return x, y
}

// monitorWorkArea is the usable rectangle of the monitor holding a point.
type monitorInfo struct {
	size    uint32
	_       uint32
	monitor rect
	work    rect
	flags   uint32
}

func monitorWorkArea(at point) rect {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	packed := uintptr(uint32(at.x)) | uintptr(uint32(at.y))<<32
	// MONITOR_DEFAULTTONEAREST: never guess with a null monitor.
	monitor, _, _ := procMonitorFromPoint.Call(packed, 2)
	if monitor != 0 {
		if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
			if info.work.right > info.work.left && info.work.bottom > info.work.top {
				return info.work
			}
		}
	}
	return rect{0, 0, 1920, 1080}
}

func registerQRClass() {
	if qrClassRegistered {
		return
	}
	qrClassRegistered = true

	className, _ := syscall.UTF16PtrFromString("HandDropQR")
	white, _, _ := procGetStockObject.Call(0)
	instance, _, _ := procGetModuleHandle.Call(0)
	class := wndClassEx{
		size:       uint32(unsafe.Sizeof(wndClassEx{})),
		style:      csDropShadow,
		wndProc:    syscall.NewCallback(qrWndProc),
		instance:   syscall.Handle(instance),
		background: syscall.Handle(white),
		className:  className,
	}
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		log.Printf("hotkey: qr class registration failed (%v)", syscall.GetLastError())
	}
}

func resetQRTimer() {
	if qrWindow == 0 {
		return
	}
	procSetTimer.Call(uintptr(qrWindow), 1, 1000, 0)
}

// startCardAnimation places the card a few pixels low with a light alpha and
// lets the pump timer lift it into place. The motion is short and eased; it is
// enough to feel intentional without delaying the scan.
func startCardAnimation(handle syscall.Handle, x, y int32) {
	qrAnimX = x
	qrAnimTargetY = y
	qrAnimFrame = 0
	procSetLayeredWindowAttributes.Call(uintptr(handle), 0, 45, 0x2)
	procSetWindowPos.Call(uintptr(handle), 0,
		uintptr(x), uintptr(y+qrAnimLift), qrCardW, qrCardH, swpNoZOrder|swpNoActivate)
	procInvalidateRect.Call(uintptr(handle), 0, 0)
	procSetTimer.Call(uintptr(handle), qrAnimID, 16, 0)
}

func stepCardAnimation(handle syscall.Handle) {
	qrAnimFrame++
	progress := float64(qrAnimFrame) / float64(qrAnimStep)
	if progress > 1 {
		progress = 1
	}
	eased := 1 - math.Pow(1-progress, 3)
	alpha := uintptr(45 + math.Round(210*eased))
	y := qrAnimTargetY + int32(math.Round(float64(qrAnimLift)*(1-eased)))
	procSetLayeredWindowAttributes.Call(uintptr(handle), 0, alpha, 0x2)
	procSetWindowPos.Call(uintptr(handle), 0,
		uintptr(qrAnimX), uintptr(y), qrCardW, qrCardH, swpNoZOrder|swpNoActivate)
	procInvalidateRect.Call(uintptr(handle), 0, 0)
	if qrAnimFrame >= qrAnimStep {
		procKillTimer.Call(uintptr(handle), qrAnimID)
		procSetLayeredWindowAttributes.Call(uintptr(handle), 0, 255, 0x2)
		procSetWindowPos.Call(uintptr(handle), 0,
			uintptr(qrAnimX), uintptr(qrAnimTargetY), qrCardW, qrCardH, swpNoZOrder|swpNoActivate)
	}
}

func closeQRPopup(handle syscall.Handle) {
	procDestroyWindow.Call(uintptr(handle))
	if qrWindow == handle {
		qrWindow = 0
	}
}

func insideClose(pt point) bool {
	return pt.x >= closeLeft && pt.x <= closeLeft+closeSize &&
		pt.y >= closeTop && pt.y <= closeTop+closeSize
}

func qrWndProc(handle syscall.Handle, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		paintQR(handle)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmNCHitTest:
		var pt point
		pt.x = int32(int16(lParam & 0xffff))
		pt.y = int32(int16((lParam >> 16) & 0xffff))
		procScreenToClient.Call(uintptr(handle), uintptr(unsafe.Pointer(&pt)))
		if insideClose(pt) {
			return htClient
		}
		return htCaption
	case wmLButtonUp:
		var pt point
		pt.x = int32(int16(lParam & 0xffff))
		pt.y = int32(int16((lParam >> 16) & 0xffff))
		if insideClose(pt) {
			closeQRPopup(handle)
		}
		return 0
	case wmKeyDown:
		if wParam == vkEscape {
			closeQRPopup(handle)
			return 0
		}
	case wmTimer:
		if wParam == qrAnimID {
			stepCardAnimation(handle)
			return 0
		}
		if wParam != 1 {
			break
		}
		qrMu.Lock()
		card := qrCardState
		qrMu.Unlock()
		if card == nil {
			closeQRPopup(handle)
			return 0
		}
		if card.kind == "receive" && !card.done {
			if count, files, ok := takeReceiveResult(card.id); ok {
				receiveArrived(files, count)
			}
		}
		if card.done {
			if time.Since(card.doneAt) >= 1200*time.Millisecond {
				closeQRPopup(handle)
				return 0
			}
			procInvalidateRect.Call(uintptr(handle), 0, 0)
			return 0
		}
		if !time.Now().Before(card.expires) {
			log.Printf("card expired")
			closeQRPopup(handle)
			return 0
		}
		procInvalidateRect.Call(uintptr(handle), 0, 0)
		return 0
	case wmDestroy:
		procKillTimer.Call(uintptr(handle), 1)
		procKillTimer.Call(uintptr(handle), qrAnimID)
		stopReceivePoll()
		card := qrWindowCard
		qrWindowCard = nil
		if qrWindow == handle {
			qrWindow = 0
		}
		qrMu.Lock()
		if qrCardState == card {
			qrCardState = nil
		}
		qrMu.Unlock()
		log.Printf("card destroyed")
		if card != nil {
			if card.kind == "send" {
				go discardDrop(card.id)
			}
			if card.kind == "receive" && !card.done {
				go cancelReceive(card.id)
			}
		}
		return 0
	}

	result, _, _ := procDefWindowProcW.Call(uintptr(handle), uintptr(message), wParam, lParam)
	return result
}

func ensureQRFonts() {
	if qrFontTitle != 0 {
		return
	}
	qrFontTitle = createFont(16, fwNormal, "Georgia")
	qrFontSmall = createFont(10, fwNormal, "Georgia")
	qrFontCheck = createFont(58, fwNormal, "Segoe UI")
}

func createFont(pixels int32, weight uintptr, face string) syscall.Handle {
	name, _ := syscall.UTF16PtrFromString(face)
	handle, _, _ := procCreateFontW.Call(
		fontHeight(pixels), 0, 0, 0, weight, 0, 0, 0,
		defaultCharSet, 0, 0, clearType, 0,
		uintptr(unsafe.Pointer(name)),
	)
	return syscall.Handle(handle)
}

// fontHeight asks GDI for a character height, not a cell height.
func fontHeight(pixels int32) uintptr {
	return uintptr(-pixels)
}

func rgb(r, g, b byte) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

// The tray icon and the QR card are drawn with GDI, outside the browser, so
// they carry the same ink/ivory palette by hand.
var (
	brandAccent = rgb(47, 91, 74)    // #2f5b4a
	brandCard   = rgb(252, 250, 245) // #fcfaf5
	brandInk    = rgb(24, 33, 27)    // #18211b
	brandMuted  = rgb(62, 74, 65)    // #3e4a41
	brandWash   = rgb(228, 237, 230) // #e4ede6
)

func drawTextLine(hdc uintptr, text string, box rect, font syscall.Handle, color, flags uintptr) {
	if text == "" || font == 0 {
		return
	}
	value, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	previous, _, _ := procSelectObject.Call(hdc, uintptr(font))
	procSetBkMode.Call(hdc, 1)
	procSetTextColor.Call(hdc, color)
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(value)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), flags)
	procSelectObject.Call(hdc, previous)
}

func drawFrame(hdc uintptr, frame *qrFrame, x, y int32) {
	if frame == nil || len(frame.pix) != frame.size*frame.size*4 {
		return
	}
	bmi := bitmapInfo{
		size:     40,
		width:    int32(frame.size),
		height:   -int32(frame.size),
		planes:   1,
		bitCount: 32,
	}
	procStretchDIBits.Call(hdc,
		uintptr(x), uintptr(y), uintptr(frame.size), uintptr(frame.size),
		0, 0, uintptr(frame.size), uintptr(frame.size),
		uintptr(unsafe.Pointer(&frame.pix[0])),
		uintptr(unsafe.Pointer(&bmi)),
		0, srccopy)
}

func paintQR(handle syscall.Handle) {
	qrMu.Lock()
	card := qrCardState
	qrMu.Unlock()

	var paint paintStruct
	hdc, _, _ := procBeginPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))
	defer procEndPaint.Call(uintptr(handle), uintptr(unsafe.Pointer(&paint)))
	if card == nil {
		return
	}

	ensureQRFonts()

	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(hdc, qrCardW, qrCardH)
	previous, _, _ := procSelectObject.Call(mem, bitmap)
	defer func() {
		procSelectObject.Call(mem, previous)
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(mem)
	}()

	paper, _, _ := procCreateSolidBrush.Call(brandCard)
	full := rect{0, 0, qrCardW, qrCardH}
	procFillRect.Call(mem, uintptr(unsafe.Pointer(&full)), paper)
	procDeleteObject.Call(paper)

	topBar := rect{0, 0, qrCardW, 3}
	topBrush, _, _ := procCreateSolidBrush.Call(brandAccent)
	procFillRect.Call(mem, uintptr(unsafe.Pointer(&topBar)), topBrush)
	procDeleteObject.Call(topBrush)

	// The header is a quiet kicker and one fact, then the code. A count (or
	// Receive) replaces the fact when the card is not a plain send.
	label := "Scan to save"
	if card.kind == "receive" {
		label = "Receive"
	}
	if card.kind == "send" && !card.done {
		if card.count == 1 {
			label = "1 photo"
		} else if card.count > 1 {
			label = fmt.Sprintf("%d photos", card.count)
		}
	}
	if card.done && card.title != "" {
		label = card.title
	}
	drawTextLine(mem, "HANDDROP",
		rect{qrPad, 9, closeLeft - 8, 24}, qrFontSmall, brandAccent,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)
	drawTextLine(mem, label,
		rect{qrPad, 25, closeLeft - 8, 47}, qrFontTitle, brandInk,
		dtSingleLine|dtVCenter|dtEndEllipse|dtNoPrefix)

	pen, _, _ := procCreatePen.Call(psSolid, 1, brandMuted)
	previousPen, _, _ := procSelectObject.Call(mem, pen)
	procMoveToEx.Call(mem, uintptr(closeLeft+6), uintptr(closeTop+6), 0)
	procLineTo.Call(mem, uintptr(closeLeft+closeSize-6), uintptr(closeTop+closeSize-6))
	procMoveToEx.Call(mem, uintptr(closeLeft+closeSize-6), uintptr(closeTop+6), 0)
	procLineTo.Call(mem, uintptr(closeLeft+6), uintptr(closeTop+closeSize-6))
	procSelectObject.Call(mem, previousPen)
	procDeleteObject.Call(pen)

	frameRect := rect{qrImageX - 8, qrImageY - 8, qrImageX + qrImage + 8, qrImageY + qrImage + 8}
	white, _, _ := procCreateSolidBrush.Call(rgb(255, 255, 255))
	procFillRect.Call(mem, uintptr(unsafe.Pointer(&frameRect)), white)
	procDeleteObject.Call(white)
	ink, _, _ := procCreateSolidBrush.Call(brandInk)
	procFrameRect.Call(mem, uintptr(unsafe.Pointer(&frameRect)), ink)
	procDeleteObject.Call(ink)

	if card.done {
		wash, _, _ := procCreateSolidBrush.Call(brandWash)
		procFillRect.Call(mem, uintptr(unsafe.Pointer(&frameRect)), wash)
		procDeleteObject.Call(wash)
		drawTextLine(mem, "✓",
			rect{qrImageX, qrImageY, qrImageX + qrImage, qrImageY + qrImage}, qrFontCheck,
			brandAccent, dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	} else {
		drawFrame(mem, card.code, qrImageX, qrImageY)
	}

	bottom := rect{qrPad, qrImageY + qrImage + 14, qrCardW - qrPad, qrCardH - 8}
	switch {
	case card.done:
		drawTextLine(mem, "Saved to your PC", bottom, qrFontSmall, brandMuted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	case card.kind == "receive" || card.kind == "send":
		left := int((time.Until(card.expires) + time.Second - 1) / time.Second)
		if left < 0 {
			left = 0
		}
		deadline := fmt.Sprintf("%d:%02d left", left/60, left%60)
		drawTextLine(mem, deadline, bottom, qrFontSmall, brandMuted,
			dtSingleLine|dtVCenter|dtCenter|dtNoPrefix)
	}

	procBitBlt.Call(hdc, 0, 0, qrCardW, qrCardH, mem, 0, 0, srccopy)
}
func clipboardBytes(pointer uintptr, size int) []byte {
	out := make([]byte, size)
	if size == 0 {
		return out
	}
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&out[0])), pointer, uintptr(size))
	return out
}

func decodeDIB(raw []byte) (image.Image, error) {
	headerSize := int(binary.LittleEndian.Uint32(raw[0:4]))
	if headerSize < 40 || len(raw) < headerSize {
		return nil, errors.New("unsupported bitmap header")
	}

	width := int(int32(binary.LittleEndian.Uint32(raw[4:8])))
	height := int(int32(binary.LittleEndian.Uint32(raw[8:12])))
	depth := int(binary.LittleEndian.Uint16(raw[14:16]))
	compression := binary.LittleEndian.Uint32(raw[16:20])

	if width <= 0 || height == 0 || (depth != 24 && depth != 32) || compression != 0 {
		return nil, errors.New("unsupported bitmap format")
	}

	topDown := height < 0
	if topDown {
		height = -height
	}

	stride := ((width*depth + 31) / 32) * 4
	pixels := raw[headerSize:]
	if len(pixels) < stride*height {
		return nil, errors.New("bitmap is truncated")
	}

	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false

	for y := 0; y < height; y++ {
		source := y
		if !topDown {
			source = height - 1 - y
		}
		row := pixels[source*stride:]

		for x := 0; x < width; x++ {
			var red, green, blue, alpha byte

			if depth == 32 {
				blue = row[x*4]
				green = row[x*4+1]
				red = row[x*4+2]
				alpha = row[x*4+3]
				if alpha != 0 {
					hasAlpha = true
				}
			} else {
				blue = row[x*3]
				green = row[x*3+1]
				red = row[x*3+2]
				alpha = 255
			}

			offset := picture.PixOffset(x, y)
			picture.Pix[offset] = red
			picture.Pix[offset+1] = green
			picture.Pix[offset+2] = blue
			picture.Pix[offset+3] = alpha
		}
	}

	if depth == 32 && !hasAlpha {
		for i := 3; i < len(picture.Pix); i += 4 {
			picture.Pix[i] = 255
		}
	}

	return picture, nil
}

func parseHotkey(value string) (uint32, uint32, error) {
	shortcut, err := hotkey.Parse(value)
	if err != nil {
		return 0, 0, err
	}

	var mods uint32
	if shortcut.Ctrl {
		mods |= modControl
	}
	if shortcut.Alt {
		mods |= modAlt
	}
	if shortcut.Shift {
		mods |= modShift
	}
	if shortcut.Win {
		mods |= modWin
	}

	if len(shortcut.Key) == 1 {
		c := shortcut.Key[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return mods, uint32(c), nil
		}
	}
	if strings.HasPrefix(shortcut.Key, "F") {
		number, parseErr := strconv.Atoi(shortcut.Key[1:])
		if parseErr == nil && number >= 1 && number <= 12 {
			return mods, uint32(0x70 + number - 1), nil
		}
	}
	return 0, 0, errors.New("unsupported hotkey key")
}

func copyTip(data *notifyIconData, value string) {
	copyTo(data.tip[:], value)
}

func copyTo(target []uint16, value string) {
	encoded, err := syscall.UTF16FromString(value)
	if err != nil {
		return
	}
	if len(encoded) > len(target) {
		encoded = encoded[:len(target)]
	}
	copy(target[:], encoded)
}

// ClipboardText returns the clipboard's plain Unicode text, or "" when the
// clipboard holds something else. Appui uses it to paste a Beam invite.
func ClipboardText() (string, error) {
	if opened, _, _ := procOpenClipboard.Call(0); opened == 0 {
		return "", errors.New("clipboard is busy")
	}
	defer procCloseClipboard.Call()
	if available, _, _ := procIsFormatAvailable.Call(cfUnicode); available == 0 {
		return "", nil
	}
	handle, _, _ := procGetClipboardData.Call(cfUnicode)
	if handle == 0 {
		return "", nil
	}
	pointer, _, _ := procGlobalLock.Call(handle)
	if pointer == 0 {
		return "", errors.New("clipboard is busy")
	}
	defer procGlobalUnlock.Call(handle)
	size, _, _ := procGlobalSize.Call(handle)
	if size < 2 {
		return "", nil
	}
	raw := clipboardBytes(pointer, int(size))
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		unit := uint16(raw[i]) | uint16(raw[i+1])<<8
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	return syscall.UTF16ToString(units), nil
}

// SetClipboardText puts one plain Unicode string on the clipboard.
func SetClipboardText(text string) error {
	if text == "" {
		return errors.New("nothing to copy")
	}
	units, err := syscall.UTF16FromString(text)
	if err != nil {
		return errors.New("that text cannot be copied")
	}
	data := make([]byte, 0, len(units)*2)
	for _, unit := range units {
		data = append(data, byte(unit), byte(unit>>8))
	}
	if !openClipboardForWrite() {
		return errors.New("clipboard is busy")
	}
	defer procCloseClipboard.Call()
	if ok, _, _ := procEmptyClipboard.Call(); ok == 0 {
		return errors.New("could not clear the clipboard")
	}
	return setClipboardBytes(cfUnicode, data)
}
