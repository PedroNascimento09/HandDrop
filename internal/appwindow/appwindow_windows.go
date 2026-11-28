//go:build windows

// Package appwindow shows HandDrop as a real desktop window instead of a
// browser tab. It embeds the WebView2 runtime that ships with Windows 10 and
// 11, so the app looks and behaves like any other window on the PC: its own
// title bar and taskbar button, closing it quits, and there is no address bar.
package appwindow

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

// Options describe the window to open.
type Options struct {
	Title  string
	URL    string
	Width  int
	Height int
}

var (
	// ErrUnsupported is returned on systems without a native window backend.
	ErrUnsupported = errors.New("a native window is not available on this system")
	// ErrNoRuntime means the Edge WebView2 runtime is missing.
	ErrNoRuntime = errors.New("the Edge WebView2 runtime is not installed")
)

// Window is one open desktop window showing the app.
type Window struct {
	mu   sync.Mutex
	wv   webview2.WebView
	done chan struct{}
	once sync.Once
}

// Open creates the window and starts its message loop on its own OS thread.
// It returns once the window is on screen, so the caller can decide what to do
// when the owner closes it.
func Open(opts Options) (*Window, error) {
	if !runtimeInstalled() {
		return nil, ErrNoRuntime
	}
	if opts.Width <= 0 {
		opts.Width = 1140
	}
	if opts.Height <= 0 {
		opts.Height = 900
	}
	if opts.Title == "" {
		opts.Title = "HandDrop"
	}

	win := &Window{done: make(chan struct{})}
	ready := make(chan error, 1)

	go func() {
		// WebView2 delivers its messages to the thread that created the
		// window, so this goroutine has to stay on one OS thread for its
		// whole life.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		wv := webview2.NewWithOptions(webview2.WebViewOptions{
			DataPath:  dataPath(),
			AutoFocus: true,
			WindowOptions: webview2.WindowOptions{
				Title:  opts.Title,
				Width:  uint(opts.Width),
				Height: uint(opts.Height),
				Center: true,
			},
		})
		if wv == nil {
			ready <- ErrNoRuntime
			return
		}

		win.mu.Lock()
		win.wv = wv
		win.mu.Unlock()

		wv.Navigate(opts.URL)
		ready <- nil

		wv.Run()
		wv.Destroy()
		close(win.done)
	}()

	if err := <-ready; err != nil {
		return nil, err
	}
	return win, nil
}

// Closed fires when the owner closes the window.
func (w *Window) Closed() <-chan struct{} {
	if w == nil {
		return nil
	}
	return w.done
}

// Close asks the window to close. It is safe to call more than once and from
// any goroutine: it posts the same WM_CLOSE the title bar button posts, and
// the window's own message loop ends after the window is destroyed.
func (w *Window) Close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		w.mu.Lock()
		wv := w.wv
		w.mu.Unlock()
		if wv != nil {
			wv.Destroy()
		}
	})
}

const swHide = 0

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procShowWindow            = user32.NewProc("ShowWindow")
)

// OwnsConsole reports whether this process created its own console window,
// which is what happens when the app is started from Explorer or a shortcut.
// Started from cmd, PowerShell or a terminal it shares that console with the
// shell, and hiding it would take the user's window away with it.
func OwnsConsole() bool {
	var list [8]uint32
	count, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&list[0])), uintptr(len(list)))
	return count <= 1
}

// HideConsoleIfOwned hides the console window this process created. Call it
// before writing anything: otherwise the terminal is already on screen with
// the startup text in it by the time it disappears.
func HideConsoleIfOwned() {
	if !OwnsConsole() {
		return
	}
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, swHide)
}

// dataPath keeps the WebView2 profile beside the app's own cache instead of
// leaving it in a temp folder that can be swept.
func dataPath() string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "HandDrop", "webview")
}

// runtimeInstalled reports whether the Evergreen WebView2 runtime is present.
// Creating a window without it fails inside the library, so check first and
// let the caller fall back to the browser with a clear message.
func runtimeInstalled() bool {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if root == "" {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(root, "Microsoft", "EdgeWebView", "Application", "*", "msedgewebview2.exe"))
		if err == nil && len(matches) > 0 {
			return true
		}
	}
	return false
}
