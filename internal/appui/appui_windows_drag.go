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
	procDragQueryPoint  = shell32.NewProc("DragQueryPoint")
	procSetCursor       = user32.NewProc("SetCursor")
)

// dropPoint receives the client point of the drop in physical pixels.
type dropPoint struct {
	X, Y int32
}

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
	if w.langMenuOpen {
		// The language list hangs over the pane: its rows are the last hits
		// painted, so they must win the pointer over what sits behind them.
		over = topmostID(w.hits, x, y)
	}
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

// topmostID is the last hotspot under a point, which is the one painted on
// top. The language menu uses it while open because it sits over the pane.
func topmostID(hits []hotspot, x, y int32) string {
	for i := len(hits) - 1; i >= 0; i-- {
		if inside(hits[i].box, x, y) {
			return hits[i].id
		}
	}
	return ""
}

// dropped takes the files Explorer handed over and sends them as one drop.
// When the pointer let go over a nearby PC chip in Send, the batch goes
// straight to that PC instead of waiting for a second click.
func (w *Window) dropped(drop syscall.Handle) {
	var point dropPoint
	procDragQueryPoint.Call(uintptr(drop), uintptr(unsafe.Pointer(&point)))
	zoom := w.clientZoom()
	peerID := w.beamPeerAt(designPixels(point.X, zoom), designPixels(point.Y, zoom))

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
	w.acceptFilesFor(paths, peerID)
}

// acceptFiles is the one entrance for files that arrive without a dialog:
// Explorer's drop on the window and a drop on the tray icon land here.
func (w *Window) acceptFiles(paths []string) {
	w.acceptFilesFor(paths, "")
}

// acceptFilesFor is acceptFiles with an optional nearby PC already chosen:
// a drop on that PC's chip addresses the new batch to it, so the files are
// on their way as soon as the upload finishes.
func (w *Window) acceptFilesFor(paths []string, peerID string) {
	// Explorer gives us folders as readily as files; expandItems is what makes
	// a dropped folder a batch instead of an upload error, and keeps its tree.
	items := expandItems(paths)
	if len(items) == 0 {
		w.setNotice("Nothing to send in that drop.")
		w.repaint()
		return
	}
	if peerID != "" {
		w.mu.Lock()
		for _, peer := range w.state.Beam.Peers {
			if peer.ID == peerID {
				w.beamTargets = []peerInfo{peer}
				break
			}
		}
		w.mu.Unlock()
		go w.deliver(items)
		return
	}
	// A drop anywhere on the PC page is meant for a PC, never for the phone:
	// one PC takes it at once, several PCs open the chooser with these files,
	// and none leaves the page saying why. Folders, ZIP files and loose files
	// all take this road.
	w.mu.Lock()
	onPCPage := w.pane == panePC
	var targets []peerInfo
	if onPCPage {
		targets = append(targets, w.state.Beam.Peers...)
	}
	if onPCPage && len(targets) > 1 {
		w.beamDrop = items
		w.beamPicker = true
		w.beamPick = make(map[string]bool)
		w.beamPickPage = 0
	}
	if onPCPage && len(targets) == 1 {
		w.beamTargets = targets
	}
	w.mu.Unlock()
	if !onPCPage {
		go w.deliver(items)
		return
	}
	switch len(targets) {
	case 0:
		w.setError("No HandDrop PC nearby yet.")
		w.repaint()
	case 1:
		go w.deliver(items)
	default:
		w.repaint()
	}
}

// AcceptFiles hands a drop from another surface of the app, such as the tray
// icon, to the window that owns the batch flow.
func AcceptFiles(paths []string) {
	if w := current(); w != nil {
		w.acceptFiles(paths)
	}
}
