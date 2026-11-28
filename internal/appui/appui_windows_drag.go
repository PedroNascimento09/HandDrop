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
	w.mu.Lock()
	hits := append([]hotspot(nil), w.hits...)
	w.mu.Unlock()

	over := ""
	for _, hit := range hits {
		if inside(hit.box, x, y) {
			over = hit.id
			break
		}
	}

	w.mu.Lock()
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

	if len(paths) == 0 {
		return
	}
	go w.deliver(paths)
}
