//go:build !windows

// Package appwindow shows HandDrop as a real desktop window. Windows embeds
// the WebView2 runtime; on the systems this project does not ship a window
// for, the caller keeps printing the local address instead.
package appwindow

import "errors"

// ErrUnsupported is returned on systems without a native window backend.
var ErrUnsupported = errors.New("a native window is not available on this system")

// Options describe the window to open.
type Options struct {
	Title  string
	URL    string
	Width  int
	Height int
}

// Window is one open desktop window showing the app.
type Window struct{}

// Open reports that this system has no native window.
func Open(Options) (*Window, error) {
	return nil, ErrUnsupported
}

// Closed never fires: there is no window to close.
func (w *Window) Closed() <-chan struct{} {
	return nil
}

// Close does nothing.
func (w *Window) Close() {}

// OwnsConsole is always false: there is no Windows console here.
func OwnsConsole() bool { return false }

// HideConsoleIfOwned does nothing: there is no Windows console to hide.
func HideConsoleIfOwned() {}
