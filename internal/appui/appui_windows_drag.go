//go:build windows

package appui

import (
	"syscall"
	"unsafe"
)

// Dropping files from Explorer is the fastest way in: no dialog, no clicks.
var (
	procDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	procDragFinish      = shell32.NewProc("DragFinish")
	procSetCursor       = user32.NewProc("SetCursor")
)

// point tracks which button the pointer is over, so the window can show a
// hand cursor and a lighter button, like every other desktop app.
func (w *Window) point(x, y int32) {
	// The pointer arrives in physical pixels; the hotspots are in design units.
	zoom := w.clientZoom()
	x, y = designPixels(x, zoom), designPixels(y, zoom)

	// Scan under the lock instead of copying the hotspot slice first: the
	// pointer moves dozens of times a second, and the copy allocated on every
	// single event.
	w.mu.Lock()
	over := hoveredID(w.hits, x, y)
	changed := w.hover != over
	w.hover = over
	w.mu.Unlock()

	cursor := idcArrow
	if over != "" {
		cursor = idcHand
	}
	procSetCursor.Call(uintptr(cursor))
	if changed {
		w.repaint()
	}
}

// hoveredID is the first hotspot under a point. Hotspots are appended in
// paint order, so the first match is the one the person sees on top.
func hoveredID(hits []hotspot, x, y int32) string {
	for _, hit := range hits {
		if inside(hit.box, x, y) {
			return hit.id
		}
	}
	return ""
}

// dropped takes the files Explorer handed over and sends them as one drop.
func (w *Window) dropped(drop syscall.Handle) {
	count, _, _ := procDragQueryFileW.Call(uintptr(drop), ^uintptr(0), 0, 0)
	paths := make([]string, 0, count)
	for i := uintptr(0); i < count; i++ {
		size, _, _ := procDragQueryFileW.Call(uintptr(drop), i, 0, 0)
		if size == 0 {
			continue
		}
		buffer := make([]uint16, size+1)
		procDragQueryFileW.Call(uintptr(drop), i, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
		paths = append(paths, syscall.UTF16ToString(buffer))
	}
	procDragFinish.Call(uintptr(drop))
	w.acceptFiles(paths)
}

// acceptFiles is the one entrance for files that arrive without a dialog:
// Explorer's drop on the window and a drop on the tray icon land here.
func (w *Window) acceptFiles(paths []string) {
	// Explorer gives us folders as readily as files; expandItems is what makes
	// a dropped folder a batch instead of an upload error, and keeps its tree.
	items := expandItems(paths)
	if len(items) == 0 {
		w.setNotice("Nothing to send in that drop.")
		w.repaint()
		return
	}
	go w.deliver(items)
}

// AcceptFiles hands a drop from another surface of the app, such as the tray
// icon, to the window that owns the batch flow.
func AcceptFiles(paths []string) {
	if w := current(); w != nil {
		w.acceptFiles(paths)
	}
}
