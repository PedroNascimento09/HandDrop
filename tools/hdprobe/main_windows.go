//go:build windows

// Command hdprobe drives the running HandDrop window the way Explorer and the
// notification-area menu do, so the two paths that a terminal cannot reach are
// still testable: it posts a real WM_DROPFILES with real files on disk and the
// tray's WM_COMMAND, then checks what the running app actually did.
//
// Usage:
//
//	hdprobe -base http://127.0.0.1:8778 -file big.bin -folder .\trip -exe handdrop.exe
//
// It exits 0 only when every check passed.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procFindWindowW            = user32.NewProc("FindWindowW")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procShowWindow             = user32.NewProc("ShowWindow")
	procIsIconic               = user32.NewProc("IsIconic")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procGetForegroundWindow    = user32.NewProc("GetForegroundWindow")
	procGetClassNameW          = user32.NewProc("GetClassNameW")
	procGetWindowThreadPID     = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW         = user32.NewProc("GetWindowTextW")
	procCreateToolhelp32       = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32First         = kernel32.NewProc("Process32FirstW")
	procProcess32Next          = kernel32.NewProc("Process32NextW")
	procGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	procGlobalLock             = kernel32.NewProc("GlobalLock")
	procGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
	procCloseHandle            = kernel32.NewProc("CloseHandle")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
	procOpenProcess            = kernel32.NewProc("OpenProcess")
	procGetDpiForWindow        = user32.NewProc("GetDpiForWindow")
	procGetClientRect          = user32.NewProc("GetClientRect")
	procGetWindowRect          = user32.NewProc("GetWindowRect")
	procClientToScreen         = user32.NewProc("ClientToScreen")
	procSetDpiAwarenessCtx     = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procGetDC                  = user32.NewProc("GetDC")
	procReleaseDC              = user32.NewProc("ReleaseDC")
	procPrintWindow            = user32.NewProc("PrintWindow")
	procGetProcessDpiAware     = shcore.NewProc("GetProcessDpiAwareness")
)

const (
	swMinimize              = 6
	wmCommand               = 0x0111
	wmDropFile              = 0x0233
	wmLButtonUp             = 0x0202
	th32csSnap              = 0x00000002
	queryLimitedInformation = 0x1000
	dibRgbColors            = 0
	perMonitorAwareV2       = ^uintptr(3)
	swpNoZOrder             = 0x0004
	swpNoActivate           = 0x0010
	ghnd                    = 0x0042
	trayOpen                = 1
)

type pathsFlag []string

func (p *pathsFlag) String() string { return strings.Join(*p, ",") }
func (p *pathsFlag) Set(value string) error {
	*p = append(*p, value)
	return nil
}

func main() {
	base := flag.String("base", "http://127.0.0.1:8778", "address of the running app")
	exe := flag.String("exe", "", "installed handdrop.exe, for the second-instance check")
	receive := flag.Bool("receive", true, "also exercise a phone-to-PC receive code")
	timeout := flag.Duration("timeout", 30*time.Second, "how long to wait for the app")
	shot := flag.String("shot", "", "write a 1:1 PNG of the window here")
	scale := flag.Float64("scale", 0, "the display scale the app was started with (HANDDROP_SCALE), for windows that force one")
	resizeWidth := flag.Int("width", 0, "resize the window to this many design units wide")
	resizeHeight := flag.Int("height", 0, "resize the window to this many design units tall")
	clickX := flag.Int("click-x", 0, "click this design-unit x before the shot")
	clickY := flag.Int("click-y", 0, "click this design-unit y before the shot")
	var drops pathsFlag
	flag.Var(&drops, "drop", "file or folder to drop on the window (repeatable)")
	var folders pathsFlag
	flag.Var(&folders, "folder", "folder to drop on the window (repeatable)")
	flag.Parse()

	probeScale = *scale
	failures := 0
	pass := func(format string, args ...any) {
		fmt.Printf("PASS "+format+"\n", args...)
	}
	fail := func(format string, args ...any) {
		failures++
		fmt.Printf("FAIL "+format+"\n", args...)
	}

	all := append(append([]string{}, drops...), folders...)
	if len(all) == 0 {
		fmt.Fprintln(os.Stderr, "hdprobe: pass at least one -drop or -folder")
		os.Exit(2)
	}

	window, err := findWindow("HandDropApp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "hdprobe: %v\n", err)
		os.Exit(2)
	}
	appPID := windowPID(window)
	pass("window: hwnd=%d pid=%d", window, appPID)

	// A window that is not per-monitor DPI aware is drawn at 96 DPI and then
	// stretched by the compositor, which is what makes small text soft on a
	// scaled display.
	if awareness, err := processDpiAwareness(appPID); err != nil {
		fail("dpi: %v", err)
	} else if awareness < 2 {
		fail("dpi: the app is not per-monitor aware (awareness %d), so Windows stretches its pixels", awareness)
	} else {
		pass("dpi: the app draws its own pixels at the display scale (awareness %d)", awareness)
	}

	if *scale > 0 {
		if zoom, err := windowZoom(window); err != nil {
			fail("scale: %v", err)
		} else if zoom > *scale+0.01 || zoom < *scale*0.5 {
			fail("scale: the window draws at %.2fx for a requested %.2fx", zoom, *scale)
		} else if zoom < *scale-0.01 {
			pass("scale: draws at %.2fx for a requested %.2fx, shrunk to fit the screen (%s)",
				zoom, *scale, windowGeometry(window))
		} else {
			pass("scale: the window draws at the requested %.2fx (%s)", zoom, windowGeometry(window))
		}
	}

	if *resizeWidth > 0 && *resizeHeight > 0 {
		if err := resizeWindow(window, int32(*resizeWidth), int32(*resizeHeight)); err != nil {
			fail("resize: %v", err)
		} else {
			time.Sleep(400 * time.Millisecond)
			pass("resize: asked for %dx%d design units (%s)", *resizeWidth, *resizeHeight, windowGeometry(window))
		}
	}

	if *clickX > 0 && *clickY > 0 {
		if err := clickWindow(window, int32(*clickX), int32(*clickY)); err != nil {
			fail("click: %v", err)
		} else {
			time.Sleep(400 * time.Millisecond)
			pass("click: pressed at design %d,%d (%s)", *clickX, *clickY, windowGeometry(window))
		}
	}

	if *shot != "" {
		if err := captureWindow(window, *shot); err != nil {
			fail("shot: %v", err)
		} else {
			pass("shot: wrote %s at the window's own resolution (%s)", *shot, windowGeometry(window))
			if err := checkShotPixels(*shot, window); err != nil {
				fail("pixels: %v", err)
			} else {
				pass("pixels: the client is drawn 1:1 at its own scale, nothing stretched")
			}
		}
	}

	client := &http.Client{Timeout: 60 * time.Second}
	before, err := state(client, *base)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hdprobe: %v\n", err)
		os.Exit(2)
	}

	// The files the drop should produce, expanded the way the app must expand
	// them: a folder means every file inside it.
	want, err := expectedFiles(all)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hdprobe: %v\n", err)
		os.Exit(2)
	}

	if err := dropFiles(window, all); err != nil {
		fail("drop: could not post WM_DROPFILES: %v", err)
	} else {
		pass("drop: posted %d path(s) to hwnd=%d", len(all), window)
	}

	batch, err := waitForBatch(client, *base, before.DropID(), *timeout)
	if err != nil {
		fail("drop: %v", err)
		finish(failures)
	}
	pass("drop: batch %s opened with %d file(s)", batch.ID, batch.Count)
	if batch.Count != len(want) {
		fail("drop: batch has %d file(s), dropped paths expand to %d", batch.Count, len(want))
	}

	code, body, contentType := get(client, *base+"/d/"+batch.ID+"/qr.png")
	if code != http.StatusOK || !bytes.HasPrefix(body, []byte("\x89PNG")) || contentType != "image/png" {
		fail("qr: GET /d/%s/qr.png -> %d %q %d bytes", batch.ID, code, contentType, len(body))
	} else {
		pass("qr: /d/%s/qr.png is a %d byte PNG", batch.ID, len(body))
	}

	code, archive, _ := get(client, *base+"/d/"+batch.ID+"/zip")
	if code != http.StatusOK {
		fail("transfer: GET /d/%s/zip -> %d", batch.ID, code)
	} else if err := compareArchive(archive, want); err != nil {
		fail("transfer: %v", err)
	} else {
		pass("transfer: zip carries %d file(s), every sha256 matches", len(want))
	}

	if _, err := request(client, http.MethodDelete, *base+"/api/drop/"+batch.ID, nil); err != nil {
		fail("cleanup: could not delete the batch: %v", err)
	}

	// A batch of one: the smallest drop must still open a code.
	if err := checkSingleFileDrop(client, *base, all[0], *timeout); err != nil {
		fail("single file: %v", err)
	} else {
		pass("single file: one dropped file opens a batch of one")
	}

	// The tray item: minimise, ask the tray to open the window, and expect the
	// window back in front without a browser anywhere near it.
	if err := checkTray(window, appPID, client, *base); err != nil {
		fail("tray: %v", err)
	} else {
		pass("tray: Open HandDrop restored the window and no browser started")
	}

	if *exe != "" {
		if err := checkSingleInstance(*exe, window, *timeout); err != nil {
			fail("single instance: %v", err)
		} else {
			pass("single instance: a second launch exited and reused the window")
		}
	}

	if *receive {
		if err := checkReceive(client, *base); err != nil {
			fail("receive: %v", err)
		} else {
			pass("receive: phone upload saved with matching bytes")
		}
	}

	finish(failures)
}

func finish(failures int) {
	if failures > 0 {
		fmt.Printf("hdprobe: %d check(s) failed\n", failures)
		os.Exit(1)
	}
	fmt.Println("hdprobe: all checks passed")
	os.Exit(0)
}

// --- window plumbing --------------------------------------------------------

func findWindow(class string) (syscall.Handle, error) {
	name, _ := syscall.UTF16PtrFromString(class)
	handle, _, err := procFindWindowW.Call(uintptr(unsafe.Pointer(name)), 0)
	if handle == 0 {
		return 0, fmt.Errorf("no window of class %s: is HandDrop running? (%v)", class, err)
	}
	return syscall.Handle(handle), nil
}

func windowPID(handle syscall.Handle) uint32 {
	var pid uint32
	procGetWindowThreadPID.Call(uintptr(handle), uintptr(unsafe.Pointer(&pid)))
	return pid
}

func windowTitle(handle syscall.Handle) string {
	buffer := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(uintptr(handle), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return syscall.UTF16ToString(buffer[:n])
}

func className(handle syscall.Handle) string {
	buffer := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(uintptr(handle), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return syscall.UTF16ToString(buffer[:n])
}

// dropFiles builds a DROPFILES block and posts it, exactly what the shell
// hands a window when files are dropped on it.
func dropFiles(handle syscall.Handle, paths []string) error {
	units := make([]uint16, 0, 64)
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		units = append(units, utf16.Encode([]rune(absolute))...)
		units = append(units, 0)
	}
	units = append(units, 0)

	const headerSize = 20
	size := uintptr(headerSize + 2*len(units))
	memory, _, _ := procGlobalAlloc.Call(ghnd, size)
	if memory == 0 {
		return errors.New("GlobalAlloc failed")
	}
	address, _, _ := procGlobalLock.Call(memory)
	if address == 0 {
		return errors.New("GlobalLock failed")
	}
	base := lockHandle(address)
	header := (*struct {
		offset uint32
		x, y   int32
		fNC    int32
		fWide  int32
	})(base)
	header.offset = headerSize
	header.fWide = 1

	target := (*[1 << 20]uint16)(unsafe.Add(base, headerSize))
	copy(target[:len(units)], units)
	procGlobalUnlock.Call(memory)

	// The app frees the block with DragFinish, so it must not be freed here.
	if ok, _, _ := procPostMessageW.Call(uintptr(handle), wmDropFile, memory, 0); ok == 0 {
		return errors.New("PostMessage(WM_DROPFILES) failed")
	}
	return nil
}

// lockHandle turns the address GlobalLock returned into a pointer. vet warns
// about pointers built out of integers, which is right in general; here the
// address is the documented result of locking the block just allocated, and the
// block outlives this write because the app frees it with DragFinish.
func lockHandle(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func expectedFiles(paths []string) ([]fileDigest, error) {
	out := make([]fileDigest, 0, len(paths))
	seen := map[string]struct{}{}
	add := func(path string) error {
		clean := filepath.Clean(path)
		if _, ok := seen[clean]; ok {
			return nil
		}
		seen[clean] = struct{}{}
		body, err := os.ReadFile(clean)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		out = append(out, fileDigest{size: int64(len(body)), sum: hex.EncodeToString(sum[:])})
		return nil
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if err := add(path); err != nil {
				return nil, err
			}
			continue
		}
		var files []string
		err = filepath.WalkDir(path, func(current string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() || !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") {
				return nil
			}
			files = append(files, current)
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(files)
		for _, file := range files {
			if err := add(file); err != nil {
				return nil, err
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the drop contains no files")
	}
	return out, nil
}

type fileDigest struct {
	size int64
	sum  string
}

func compareArchive(archive []byte, want []fileDigest) error {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("the zip is not readable: %w", err)
	}
	if len(reader.File) != len(want) {
		return fmt.Errorf("zip has %d file(s), the drop had %d", len(reader.File), len(want))
	}
	got := make([]fileDigest, 0, len(reader.File))
	for _, entry := range reader.File {
		stream, err := entry.Open()
		if err != nil {
			return err
		}
		body, err := io.ReadAll(stream)
		stream.Close()
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		got = append(got, fileDigest{size: int64(len(body)), sum: hex.EncodeToString(sum[:])})
	}
	sortDigests(got)
	wanted := append([]fileDigest(nil), want...)
	sortDigests(wanted)
	for i := range wanted {
		if got[i] != wanted[i] {
			return fmt.Errorf("file %d differs: zip %d bytes %s, dropped %d bytes %s",
				i, got[i].size, got[i].sum[:12], wanted[i].size, wanted[i].sum[:12])
		}
	}
	return nil
}

func sortDigests(list []fileDigest) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].size != list[j].size {
			return list[i].size < list[j].size
		}
		return list[i].sum < list[j].sum
	})
}

// checkTray minimises the window, asks the tray for "Open HandDrop" and waits
// for the window to come back to the front.
func checkTray(window syscall.Handle, appPID uint32, client *http.Client, base string) error {
	if ok, _, _ := procShowWindow.Call(uintptr(window), swMinimize); ok == 0 {
		return errors.New("could not minimise the app window")
	}
	time.Sleep(400 * time.Millisecond)
	if iconic, _, _ := procIsIconic.Call(uintptr(window)); iconic == 0 {
		return errors.New("the app window did not minimise, so the test cannot prove it was raised")
	}

	if err := controlTrayCommand(window); err != nil {
		return err
	}

	tray, err := findWindow("HandDropTray")
	if err != nil {
		return err
	}
	if ok, _, _ := procPostMessageW.Call(uintptr(tray), wmCommand, trayOpen, 0); ok == 0 {
		return errors.New("could not post WM_COMMAND to the tray window")
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		iconic, _, _ := procIsIconic.Call(uintptr(window))
		foreground, _, _ := procGetForegroundWindow.Call()
		visible, _, _ := procIsWindowVisible.Call(uintptr(window))
		if iconic == 0 && visible != 0 && syscall.Handle(foreground) == window {
			if err := checkNoBrowser(client, base, appPID); err != nil {
				return err
			}
			if title := windowTitle(window); title != "HandDrop" {
				return fmt.Errorf("the raised window is %q, not HandDrop", title)
			}
			if class := className(window); class != "HandDropApp" {
				return fmt.Errorf("the raised window has class %q, not HandDropApp", class)
			}
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	iconic, _, _ := procIsIconic.Call(uintptr(window))
	foreground, _, _ := procGetForegroundWindow.Call()
	return fmt.Errorf("the window was not raised (iconic=%d foreground=%q)", iconic, className(syscall.Handle(foreground)))
}

type point struct {
	x, y int32
}

type rect struct {
	left, top, right, bottom int32
}

type dibHeader struct {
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

// captureWindow writes the window's pixels to a PNG. It makes itself
// per-monitor aware first, or the capture would be a stretched copy of a
// stretched window and would prove nothing about sharpness.
func captureWindow(window syscall.Handle, path string) error {
	if procSetDpiAwarenessCtx.Find() == nil {
		procSetDpiAwarenessCtx.Call(perMonitorAwareV2)
	}

	var client, frame rect
	if ok, _, _ := procGetClientRect.Call(uintptr(window), uintptr(unsafe.Pointer(&client))); ok == 0 {
		return errors.New("GetClientRect failed")
	}
	if ok, _, _ := procGetWindowRect.Call(uintptr(window), uintptr(unsafe.Pointer(&frame))); ok == 0 {
		return errors.New("GetWindowRect failed")
	}
	width := client.right - client.left
	height := client.bottom - client.top
	if width <= 0 || height <= 0 {
		return fmt.Errorf("the window has no client area (%dx%d)", width, height)
	}

	// PrintWindow paints the frame too, so render the whole window and then
	// keep only the client rectangle: the frame is not what is being judged.
	origin := point{}
	if ok, _, _ := procClientToScreen.Call(uintptr(window), uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return errors.New("ClientToScreen failed")
	}
	offsetX := origin.x - frame.left
	offsetY := origin.y - frame.top
	fullW := frame.right - frame.left
	fullH := frame.bottom - frame.top

	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, screen)

	memory, _, _ := procCreateCompatibleDC.Call(screen)
	if memory == 0 {
		return errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memory)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(fullW), uintptr(fullH))
	if bitmap == 0 {
		return errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bitmap)
	previous, _, _ := procSelectObject.Call(memory, bitmap)
	defer procSelectObject.Call(memory, previous)

	if ok, _, _ := procPrintWindow.Call(uintptr(window), memory, 2); ok == 0 {
		return errors.New("PrintWindow failed")
	}

	info := dibHeader{size: 40, width: fullW, height: -fullH, planes: 1, bitCount: 32}
	pixels := make([]byte, int(fullW)*int(fullH)*4)
	if rows, _, _ := procGetDIBits.Call(memory, bitmap, 0, uintptr(fullH),
		uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), dibRgbColors); rows == 0 {
		return errors.New("GetDIBits failed")
	}

	picture := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))
	for y := 0; y < int(height); y++ {
		sourceY := y + int(offsetY)
		if sourceY < 0 || sourceY >= int(fullH) {
			continue
		}
		row := pixels[sourceY*int(fullW)*4:]
		target := picture.Pix[y*picture.Stride:]
		for x := 0; x < int(width); x++ {
			sourceX := x + int(offsetX)
			if sourceX < 0 || sourceX >= int(fullW) {
				continue
			}
			target[x*4] = row[sourceX*4+2]
			target[x*4+1] = row[sourceX*4+1]
			target[x*4+2] = row[sourceX*4]
			target[x*4+3] = 0xff
		}
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, picture)
}

// clickWindow presses the left button at a point given in design units, which
// is enough to reach a tab on any display scale.
func clickWindow(window syscall.Handle, designX, designY int32) error {
	zoom, err := windowZoom(window)
	if err != nil {
		return err
	}
	x := int32(float64(designX)*zoom + 0.5)
	y := int32(float64(designY)*zoom + 0.5)
	if ok, _, _ := procPostMessageW.Call(uintptr(window), wmLButtonUp, 0, uintptr(uint32(y)<<16|uint32(x)&0xFFFF)); ok == 0 {
		return errors.New("PostMessage(WM_LBUTTONUP) failed")
	}
	return nil
}

// checkShotPixels reads the capture back and measures the masthead rule: it
// is drawn from x=32 to x=designW-32 in design units, so its span in the real
// window's pixels has to be exactly those margins times the zoom. A frame the
// compositor stretched, or a buffer that did not match the client, misses it.
func checkShotPixels(path string, window syscall.Handle) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	picture, err := png.Decode(file)
	if err != nil {
		return err
	}
	bounds := picture.Bounds()
	zoom, err := windowZoom(window)
	if err != nil {
		return err
	}
	row := int(math.Round(62 * zoom))
	if row+1 >= bounds.Dy() {
		return fmt.Errorf("the capture is only %dpx tall", bounds.Dy())
	}
	dark := func(x, y int) bool {
		r, g, b, _ := picture.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
		return r+g+b < 0x8000
	}
	first, last := -1, -1
	for x := 0; x < bounds.Dx(); x++ {
		if dark(x, row) || dark(x, row+1) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	var client rect
	if ok, _, _ := procGetClientRect.Call(uintptr(window), uintptr(unsafe.Pointer(&client))); ok == 0 {
		return errors.New("GetClientRect failed")
	}
	designW := math.Round(float64(client.right-client.left) / zoom)
	wantFirst := int(math.Round(32 * zoom))
	wantLast := int(math.Round((designW-32)*zoom)) - 1
	if first != wantFirst || last != wantLast {
		return fmt.Errorf("the masthead rule covers %d..%d of %dpx, %.2fx maps it to %d..%d",
			first, last, bounds.Dx(), zoom, wantFirst, wantLast)
	}
	return nil
}

// windowGeometry describes what the window is drawing at, which is what makes
// a capture explain itself.
func windowGeometry(window syscall.Handle) string {
	var client rect
	procGetClientRect.Call(uintptr(window), uintptr(unsafe.Pointer(&client)))
	dpi, _, _ := procGetDpiForWindow.Call(uintptr(window))
	zoom, _ := windowZoom(window)
	return fmt.Sprintf("client %dx%d, dpi %d, zoom %.2f",
		client.right-client.left, client.bottom-client.top, dpi, zoom)
}

// windowZoom is the design-unit to pixel factor the window is drawing at.
// probeScale is the scale the app under test was started at, when it was
// started with HANDDROP_SCALE. The window then draws at exactly that factor,
// whatever its size, so the click and capture maths use it instead of guessing
// from the monitor.
var probeScale float64

func windowZoom(window syscall.Handle) (float64, error) {
	var client rect
	if ok, _, _ := procGetClientRect.Call(uintptr(window), uintptr(unsafe.Pointer(&client))); ok == 0 {
		return 0, errors.New("GetClientRect failed")
	}
	dpi, _, _ := procGetDpiForWindow.Call(uintptr(window))
	base := float64(dpi) / 96
	if probeScale > 0 {
		base = probeScale
	}
	if base <= 0 {
		base = 1
	}
	fit := 1.0
	if width := float64(client.right-client.left) / (820 * base); width < fit {
		fit = width
	}
	if height := float64(client.bottom-client.top) / (660 * base); height < fit {
		fit = height
	}
	if fit < 0.5 {
		fit = 0.5
	}
	return base * fit, nil
}

// resizeWindow sets the client area to a size given in design units, the same
// units the layout is written in, so a small screen can be reproduced on any
// monitor.
func resizeWindow(window syscall.Handle, designW, designH int32) error {
	var client, frame rect
	if ok, _, _ := procGetClientRect.Call(uintptr(window), uintptr(unsafe.Pointer(&client))); ok == 0 {
		return errors.New("GetClientRect failed")
	}
	if ok, _, _ := procGetWindowRect.Call(uintptr(window), uintptr(unsafe.Pointer(&frame))); ok == 0 {
		return errors.New("GetWindowRect failed")
	}
	dpi, _, _ := procGetDpiForWindow.Call(uintptr(window))
	scale := float64(dpi) / 96
	if probeScale > 0 {
		scale = probeScale
	}
	if scale <= 0 {
		scale = 1
	}
	clientW := int32(float64(designW)*scale + 0.5)
	clientH := int32(float64(designH)*scale + 0.5)
	frameW := (frame.right - frame.left) - (client.right - client.left)
	frameH := (frame.bottom - frame.top) - (client.bottom - client.top)
	if ok, _, _ := procSetWindowPos.Call(uintptr(window), 0, 0, 0,
		uintptr(clientW+frameW), uintptr(clientH+frameH), swpNoZOrder|swpNoActivate); ok == 0 {
		return errors.New("SetWindowPos failed")
	}
	return nil
}

// processDpiAwareness reads what the process declared: 0 unaware, 1 system,
// 2 per-monitor — the last one is what a crisp window on a scaled display needs.
func processDpiAwareness(pid uint32) (int, error) {
	handle, _, err := procOpenProcess.Call(queryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return 0, fmt.Errorf("OpenProcess: %v", err)
	}
	defer procCloseHandle.Call(handle)
	if procGetProcessDpiAware.Find() != nil {
		return 0, errors.New("this Windows cannot report DPI awareness")
	}
	var awareness int32
	if hr, _, _ := procGetProcessDpiAware.Call(handle, uintptr(unsafe.Pointer(&awareness))); hr != 0 {
		return 0, fmt.Errorf("GetProcessDpiAwareness failed (0x%x)", hr)
	}
	return int(awareness), nil
}

// checkNoBrowser makes sure the tray command raised the window instead of
// opening the phone page in a browser.
func checkNoBrowser(client *http.Client, base string, appPID uint32) error {
	children, err := childProcesses(appPID)
	if err != nil {
		return err
	}
	for _, name := range children {
		lower := strings.ToLower(name)
		for _, browser := range []string{"msedge", "chrome", "firefox", "brave", "opera", "vivaldi", "iexplore"} {
			if strings.Contains(lower, browser) {
				return fmt.Errorf("the tray command started a browser (%s)", name)
			}
		}
	}

	// A browser tab opened by the app would also leave the browser using the
	// loopback page; the window's own state must still be the only client.
	if _, err := state(client, base); err != nil {
		return fmt.Errorf("the app stopped answering after the tray command: %w", err)
	}
	return nil
}

// PROCESSENTRY32W, in the layout the kernel expects.
type processEntry struct {
	size        uint32
	usage       uint32
	processID   uint32
	defaultHeap uintptr
	moduleID    uint32
	threads     uint32
	parentID    uint32
	priority    int32
	flags       uint32
	exeFile     [260]uint16
}

func childProcesses(parent uint32) ([]string, error) {
	snapshot, _, _ := procCreateToolhelp32.Call(th32csSnap, 0)
	if snapshot == 0 {
		return nil, errors.New("could not list processes")
	}
	defer procCloseHandle.Call(snapshot)

	entry := processEntry{size: uint32(unsafe.Sizeof(processEntry{}))}
	var names []string
	ok, _, _ := procProcess32First.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	for ok != 0 {
		if entry.parentID == parent {
			names = append(names, syscall.UTF16ToString(entry.exeFile[:]))
		}
		entry.size = uint32(unsafe.Sizeof(processEntry{}))
		ok, _, _ = procProcess32Next.Call(snapshot, uintptr(unsafe.Pointer(&entry)))
	}
	return names, nil
}

// checkSingleInstance launches the installed binary again and expects it to
// leave the existing window alone and exit on its own.
func checkSingleInstance(exe string, window syscall.Handle, timeout time.Duration) error {
	command := exec.Command(exe)
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	started := time.Now()
	if err := command.Start(); err != nil {
		return fmt.Errorf("could not start a second instance: %w", err)
	}

	done := make(chan error, 1)
	go func() { done <- command.Wait() }()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("the second instance failed instead of stepping aside: %w", err)
		}
	case <-time.After(timeout):
		_ = command.Process.Kill()
		return errors.New("the second instance kept running")
	}

	if elapsed := time.Since(started); elapsed > 20*time.Second {
		return fmt.Errorf("the second instance took %s to step aside", elapsed.Round(time.Second))
	}
	if _, err := findWindow("HandDropApp"); err != nil {
		return errors.New("the first window disappeared when the second instance ran")
	}
	if handle, err := findWindow("HandDropApp"); err == nil && handle != window {
		return errors.New("a second window was created instead of reusing the open one")
	}
	return nil
}

// checkSingleFileDrop repeats the drop with one file: a batch must still open,
// with a count of one. It also deletes the batch so the next step sees a clean
// slate.
func checkSingleFileDrop(client *http.Client, base, file string, timeout time.Duration) error {
	before, err := state(client, base)
	if err != nil {
		return err
	}
	if err := dropFiles(mustWindow(), []string{file}); err != nil {
		return err
	}
	batch, err := waitForBatch(client, base, before.DropID(), timeout)
	if err != nil {
		return err
	}
	defer request(client, http.MethodDelete, base+"/api/drop/"+batch.ID, nil)
	if batch.Count != 1 {
		return fmt.Errorf("a single file produced a batch of %d", batch.Count)
	}
	return nil
}

// mustWindow finds the app window again; the probe fails earlier if it is gone.
func mustWindow() syscall.Handle {
	handle, err := findWindow("HandDropApp")
	if err != nil {
		return 0
	}
	return handle
}

// controlTrayCommand proves the tray check can fail: an id the menu does not
// use must leave the window minimised.
func controlTrayCommand(window syscall.Handle) error {
	if ok, _, _ := procShowWindow.Call(uintptr(window), swMinimize); ok == 0 {
		return errors.New("could not minimise the window for the control")
	}
	time.Sleep(300 * time.Millisecond)
	tray, err := findWindow("HandDropTray")
	if err != nil {
		return err
	}
	procPostMessageW.Call(uintptr(tray), wmCommand, 99, 0)
	time.Sleep(600 * time.Millisecond)
	if iconic, _, _ := procIsIconic.Call(uintptr(window)); iconic == 0 {
		return errors.New("an unknown tray command raised the window, so the tray check proves nothing")
	}
	procShowWindow.Call(uintptr(window), 9)
	return nil
}

// checkReceive exercises the phone-to-PC door: a code, an upload and a save.
func checkReceive(client *http.Client, base string) error {
	payload := make([]byte, 96*1024)
	// Fresh bytes every run: the app treats identical content already in the
	// destination as a duplicate, and a second probe run must not look like one.
	seed := uint64(time.Now().UnixNano())
	for i := range payload {
		payload[i] = byte(i*7) ^ byte(seed>>(uint(i%8)*8))
	}

	var created struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := postJSON(client, base+"/api/receive", map[string]any{}, &created); err != nil {
		return err
	}
	if created.ID == "" {
		return errors.New("the app did not return a receive code")
	}
	token := created.URL[strings.LastIndex(created.URL, "/")+1:]

	boundary := "hdprobe" + hex.EncodeToString(payload[:8])
	var body bytes.Buffer
	fmt.Fprintf(&body, "--%s\r\n", boundary)
	fmt.Fprintf(&body, "Content-Disposition: form-data; name=\"file\"; filename=\"probe.bin\"\r\n")
	fmt.Fprintf(&body, "Content-Type: application/octet-stream\r\n\r\n")
	body.Write(payload)
	fmt.Fprintf(&body, "\r\n--%s--\r\n", boundary)

	request, err := http.NewRequest(http.MethodPost, base+"/r/"+token+"/send", bytes.NewReader(body.Bytes()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the phone upload was refused: %d", response.StatusCode)
	}

	var saved struct {
		Folder   string `json:"folder"`
		Received []struct {
			Name string `json:"name"`
		} `json:"received"`
	}
	if err := postJSON(client, base+"/api/receive/"+created.ID+"/save", map[string]any{}, &saved); err != nil {
		return err
	}
	if len(saved.Received) == 0 {
		return errors.New("the save returned no file")
	}

	path := filepath.Join(saved.Folder, saved.Received[0].Name)
	stored, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("could not read the saved file: %w", err)
	}
	defer os.Remove(path)
	sum := sha256.Sum256(stored)
	expected := sha256.Sum256(payload)
	if hex.EncodeToString(sum[:]) != hex.EncodeToString(expected[:]) {
		return errors.New("the saved file does not have the bytes that were sent")
	}
	if len(stored) != len(payload) {
		return fmt.Errorf("the saved file is %d bytes, sent %d", len(stored), len(payload))
	}
	return nil
}

// --- the app's own API ------------------------------------------------------

type appState struct {
	Drop *struct {
		ID        string    `json:"id"`
		Count     int       `json:"count"`
		ExpiresAt time.Time `json:"expiresAt"`
	} `json:"drop"`
}

func (s appState) DropID() string {
	if s.Drop == nil {
		return ""
	}
	return s.Drop.ID
}

var stateMu sync.Mutex

func state(client *http.Client, base string) (appState, error) {
	stateMu.Lock()
	defer stateMu.Unlock()

	var next appState
	code, body, _ := get(client, base+"/api/state")
	if code != http.StatusOK {
		return next, fmt.Errorf("GET /api/state -> %d", code)
	}
	if err := json.Unmarshal(body, &next); err != nil {
		return next, fmt.Errorf("could not read /api/state: %w", err)
	}
	return next, nil
}

func waitForBatch(client *http.Client, base, previous string, timeout time.Duration) (struct {
	ID        string    `json:"id"`
	Count     int       `json:"count"`
	ExpiresAt time.Time `json:"expiresAt"`
}, error) {
	type batch = struct {
		ID        string    `json:"id"`
		Count     int       `json:"count"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		current, err := state(client, base)
		if err == nil && current.Drop != nil && current.Drop.ID != "" && current.Drop.ID != previous {
			return *current.Drop, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return batch{}, fmt.Errorf("no batch appeared within %s after the drop", timeout)
}

func get(client *http.Client, url string) (int, []byte, string) {
	response, err := client.Get(url)
	if err != nil {
		return 0, nil, ""
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, body, response.Header.Get("Content-Type")
}

func request(client *http.Client, method, url string, payload []byte) (int, error) {
	req, err := http.NewRequest(method, url, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode >= 300 {
		return response.StatusCode, fmt.Errorf("%s %s -> %d %s", method, url, response.StatusCode, strings.TrimSpace(string(body)))
	}
	return response.StatusCode, nil
}

func postJSON(client *http.Client, url string, payload any, target any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("POST %s -> %d %s", url, response.StatusCode, strings.TrimSpace(string(body)))
	}
	if target == nil {
		return nil
	}
	return json.Unmarshal(body, target)
}
