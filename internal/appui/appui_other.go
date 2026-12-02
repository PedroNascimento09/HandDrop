//go:build !windows

package appui

import "errors"

// ErrUnsupported is returned on systems without a native window: there the
// app opens its address in the browser instead.
var ErrUnsupported = errors.New("a native window is not available on this system")

// Options describe the window to open.
type Options struct {
	Title   string
	BaseURL string
	// Theme is used by the Windows window. It stays in the shared shape so
	// callers can be built on every platform, even where the window is absent.
	Theme  string
	Width  int
	Height int
	// SavedWidth and SavedHeight are the physical pixels the window was left
	// at, so a restart opens at the size the person chose.
	SavedWidth  int
	SavedHeight int
	SavedX      int
	SavedY      int
}

// Window is a window on systems that have one.
type Window struct{}

// Open reports that this system has no native window.
func Open(Options) (*Window, error) { return nil, ErrUnsupported }

// Closed never fires: there is no window to close.
func (w *Window) Closed() <-chan struct{} { return nil }

// Close does nothing.
func (w *Window) Close() {}

// TogglePause does nothing where there is no window or server to pause.
func TogglePause() {}

// AcceptFiles does nothing where there is no window.
func AcceptFiles([]string) {}

// Activate reports that there is no window to bring forward.
func Activate() bool { return false }

// OwnsConsole is always false outside Windows.
func OwnsConsole() bool { return false }

// HideConsoleIfOwned does nothing outside Windows.
func HideConsoleIfOwned() {}
