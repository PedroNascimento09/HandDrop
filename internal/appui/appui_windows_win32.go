//go:build windows

package appui

import "syscall"

// The Win32 surface this window needs: one window class, one message loop and
// the handful of GDI calls that paint it. Everything is declared here so the
// rest of the package reads like layout instead of syscalls.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	procRegisterClassExW           = user32.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procGetMessageW                = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procPostQuitMessage            = user32.NewProc("PostQuitMessage")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procSendMessageW               = user32.NewProc("SendMessageW")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procBeginPaint                 = user32.NewProc("BeginPaint")
	procEndPaint                   = user32.NewProc("EndPaint")
	procInvalidateRect             = user32.NewProc("InvalidateRect")
	procUpdateWindow               = user32.NewProc("UpdateWindow")
	procSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procGetClientRect              = user32.NewProc("GetClientRect")
	procDrawTextW                  = user32.NewProc("DrawTextW")
	procFillRect                   = user32.NewProc("FillRect")
	procFrameRect                  = user32.NewProc("FrameRect")
	procLoadCursorW                = user32.NewProc("LoadCursorW")
	procFindWindowW                = user32.NewProc("FindWindowW")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	procSwitchToThisWindow         = user32.NewProc("SwitchToThisWindow")
	procIsIconic                   = user32.NewProc("IsIconic")
	procIsWindowVisible            = user32.NewProc("IsWindowVisible")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procSetTimer                   = user32.NewProc("SetTimer")
	procKillTimer                  = user32.NewProc("KillTimer")
	procGetWindowLongPtrW          = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procScreenToClient             = user32.NewProc("ScreenToClient")
	procIsZoomed                   = user32.NewProc("IsZoomed")
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procCreateIconIndirect         = user32.NewProc("CreateIconIndirect")

	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procGetDC                 = user32.NewProc("GetDC")
	procReleaseDC             = user32.NewProc("ReleaseDC")
	procSetProcessDPIAware    = user32.NewProc("SetProcessDPIAware")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem       = user32.NewProc("GetDpiForSystem")

	// Per-monitor v2 only exists on Windows 10 1703 and later; it is looked up
	// by name so an older system still starts, just without the v2 behaviours.
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")

	procGetConsoleWindow   = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcList = kernel32.NewProc("GetConsoleProcessList")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")

	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateBitmap           = gdi32.NewProc("CreateBitmap")
	procCreateRoundRectRgn     = gdi32.NewProc("CreateRoundRectRgn")
	procSetBitmapBits          = gdi32.NewProc("SetBitmapBits")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procStretchDIBits          = gdi32.NewProc("StretchDIBits")
	procGetPixel               = gdi32.NewProc("GetPixel")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procSetCharExtra           = gdi32.NewProc("SetTextCharacterExtra")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procCreateFontW            = gdi32.NewProc("CreateFontW")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procEllipse                = gdi32.NewProc("Ellipse")
	procMoveToEx               = gdi32.NewProc("MoveToEx")
	procGetKeyState            = user32.NewProc("GetKeyState")
	procLineTo                 = gdi32.NewProc("LineTo")
	procGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	procGetTextMetricsW        = gdi32.NewProc("GetTextMetricsW")
	procGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	procSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	procSetBrushOrgEx          = gdi32.NewProc("SetBrushOrgEx")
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

type point struct {
	x, y int32
}

// minMaxInfo is what WM_GETMINMAXINFO points at; only minTrack is used, but the
// whole struct has to be laid out or Windows writes past the end.
type minMaxInfo struct {
	reserved    [2]int32
	maxSize     point
	maxPosition point
	minTrack    point
	maxTrack    point
}

// textMetric is TEXTMETRICW: the audit reads its height to prove a string
// fits the rectangle it was given.
type textMetric struct {
	height           int32
	ascent           int32
	descent          int32
	internalLeading  int32
	externalLeading  int32
	averageCharWidth int32
	maxCharWidth     int32
	weight           int32
	italic           byte
	underlined       byte
	strikeOut        byte
	pitchAndFamily   byte
	charSet          byte
	faceName         [32]uint16
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  syscall.Handle
	hbmColor syscall.Handle
}

type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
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
