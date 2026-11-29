//go:build windows

package appui

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// click runs whatever button is under the pointer. Painting records the
// rectangles, so the two can never disagree about where a button is.
func (w *Window) click(x, y int32) {
	if id := w.hotspotAt(x, y); id != "" {
		w.run(id)
	}
}

// hotspotAt maps a point in client pixels back into design units and returns
// the topmost hotspot under it. Painting recorded those rectangles, so a click
// can only ever land where something is drawn.
func (w *Window) hotspotAt(x, y int32) string {
	zoom := w.clientZoom()
	x, y = designPixels(x, zoom), designPixels(y, zoom)

	w.mu.Lock()
	hits := append([]hotspot(nil), w.hits...)
	w.mu.Unlock()

	for i := len(hits) - 1; i >= 0; i-- {
		if inside(hits[i].box, x, y) {
			return hits[i].id
		}
	}
	return ""
}

func inside(box rect, x, y int32) bool {
	return x >= box.left && x < box.right && y >= box.top && y < box.bottom
}

// typed collects the six PIN digits the Settings editor asks for. The window
// itself has no child controls, so this is the only text field in the app and
// it only takes keys while the editor is open.
func (w *Window) typed(value rune) {
	w.mu.Lock()
	changed := false
	if w.pane == paneSettings && w.pinEditing {
		switch {
		case value == 0:
			if len(w.pin) > 0 {
				w.pin = w.pin[:len(w.pin)-1]
				changed = true
			}
		case value >= '0' && value <= '9' && len(w.pin) < 6:
			w.pin += string(value)
			changed = true
		}
	}
	w.mu.Unlock()
	if changed {
		w.repaint()
	}
}

// pressed is Enter: it saves the PIN while the editor is open.
func (w *Window) pressed() {
	w.mu.Lock()
	editing := w.pinEditing
	w.mu.Unlock()
	if editing {
		w.savePin()
	}
}

// cancelled is Escape: it closes the PIN editor without saving.
func (w *Window) cancelled() {
	w.mu.Lock()
	editing := w.pinEditing
	w.pinEditing = false
	w.pin = ""
	w.mu.Unlock()
	if editing {
		w.setNotice("")
		w.repaint()
	}
}

// run performs the action behind a button.
func (w *Window) run(id string) {
	switch {
	case id == "tab:send" || id == "tab:receive" || id == "tab:settings":
		w.mu.Lock()
		switch id {
		case "tab:receive":
			w.pane = paneReceive
		case "tab:settings":
			w.pane = paneSettings
		default:
			w.pane = paneSend
		}
		// Leaving the pane, or entering it again, closes the PIN editor: a
		// half-typed PIN has no business outliving the tab.
		w.pinEditing = false
		w.pin = ""
		w.notice = ""
		w.mu.Unlock()
		w.repaint()
	case strings.HasPrefix(id, "pair:"):
		w.delete("/api/pairs/" + strings.TrimPrefix(id, "pair:"))
		w.fetch()
		w.repaint()
	case id == "send:choose":
		w.choosePhotos()
	case id == "send:reset":
		w.mu.Lock()
		drop := w.send
		w.send = nil
		w.mu.Unlock()
		if drop != nil {
			w.delete("/api/drop/" + drop.id)
		}
		w.fetch()
		w.repaint()
	case id == "receive:start":
		w.startReceive()
	case id == "receive:cancel":
		w.mu.Lock()
		request := w.receive
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.mu.Unlock()
		if request != nil {
			w.delete("/api/receive/" + request.id)
		}
		w.repaint()
	case id == "receive:save":
		w.finishReceive("/save", "Saved to your PC.")
	case id == "receive:discard":
		w.finishReceive("/discard", "Those photos were discarded.")
	case id == "received:open":
		w.notice = ""
		if _, err := w.post("/api/received/open", nil); err != nil {
			w.setNotice(err.Error())
		}
		w.repaint()
	case id == "received:clear":
		if _, err := w.post("/api/received/clear", nil); err != nil {
			w.setNotice(err.Error())
		}
		w.fetch()
		w.repaint()
	case id == "settings:security":
		current := w.snapshot().SecurityMode
		if !current && !w.snapshot().PinSet {
			// A locked door needs a key: open the editor and say what is
			// missing instead of letting the server refuse the switch.
			w.mu.Lock()
			w.pinEditing = true
			w.pin = ""
			w.mu.Unlock()
			w.setNotice("Set a six-digit PIN, then switch Security mode on.")
			w.repaint()
			return
		}
		w.toggle("security_mode", current, "Security mode needs a PIN first.")
	case id == "settings:pin-edit":
		w.mu.Lock()
		w.pinEditing = !w.pinEditing
		w.pin = ""
		w.mu.Unlock()
		w.setNotice("")
		w.repaint()
	case id == "settings:pin-cancel":
		w.cancelled()
	case id == "settings:zip":
		w.toggle("receive_zip", w.snapshot().ReceiveZip, "")
	case id == "settings:pin":
		w.savePin()
	case id == "settings:folder":
		w.chooseFolder()
	case id == "settings:log":
		w.notice = ""
		if _, err := w.post("/api/logs/open", nil); err != nil {
			w.setNotice(err.Error())
		}
		w.repaint()
	}
}

func (w *Window) snapshot() snapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

func (w *Window) setNotice(message string) {
	w.mu.Lock()
	w.notice = message
	w.mu.Unlock()
}

func (w *Window) repaint() {
	if w.hwnd != 0 {
		procInvalidateRect.Call(uintptr(w.hwnd), 0, 0)
	}
}

// busy marks an action in progress so the pane can say so.
func (w *Window) setBusy(what string) {
	w.mu.Lock()
	w.busy = what
	w.mu.Unlock()
	w.repaint()
}

// toggle flips one switch in /api/settings.
func (w *Window) toggle(field string, current bool, hint string) {
	w.notice = ""
	payload := map[string]any{field: !current}
	if _, err := w.post("/api/settings", payload); err != nil {
		message := err.Error()
		if hint != "" {
			message = hint
		}
		w.setNotice(message)
	}
	w.fetch()
	w.repaint()
}

// savePin stores the six digits typed into the Settings pane.
func (w *Window) savePin() {
	w.mu.Lock()
	pin := w.pin
	w.mu.Unlock()

	if len(pin) != 6 {
		w.setNotice("The Access PIN has six digits.")
		w.repaint()
		return
	}
	if _, err := w.post("/api/settings", map[string]any{"pin": pin}); err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	w.mu.Lock()
	w.pin = ""
	w.pinEditing = false
	w.notice = "PIN saved. Phones that were remembered are unlinked."
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

// chooseFolder asks the server for the native folder browser, which runs on
// this same PC, so the dialog appears on top of this window.
func (w *Window) chooseFolder() {
	w.setBusy("Choosing a folder…")
	reply, err := w.post("/api/folder", map[string]any{})
	w.mu.Lock()
	w.busy = ""
	w.mu.Unlock()
	if err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	if cancelled, _ := reply["cancelled"].(bool); cancelled {
		w.repaint()
		return
	}
	if folder, _ := reply["folder"].(string); folder != "" {
		w.setNotice("Saving to " + folder)
	}
	w.fetch()
	w.repaint()
}

// startReceive asks the server for a receive code.
func (w *Window) startReceive() {
	w.setBusy("Creating a code…")
	reply, err := w.post("/api/receive", nil)
	w.mu.Lock()
	w.busy = ""
	w.mu.Unlock()
	if err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	id, _ := reply["id"].(string)
	if id == "" {
		w.setNotice("HandDrop could not create a code.")
		w.repaint()
		return
	}
	w.mu.Lock()
	w.receive = &request{id: id, expires: time.Now().Add(5 * time.Minute)}
	w.recvQR = nil
	w.recvID = ""
	w.notice = ""
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

// finishReceive saves or discards what the phone sent.
func (w *Window) finishReceive(what, done string) {
	w.mu.Lock()
	request := w.receive
	w.mu.Unlock()
	if request == nil {
		return
	}

	w.setBusy("Finishing…")
	_, err := w.post("/api/receive/"+request.id+what, nil)
	w.mu.Lock()
	w.busy = ""
	if err == nil {
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.notice = done
	} else {
		w.notice = err.Error()
	}
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

// choosePhotos opens the Windows file dialog and sends what is chosen as one
// drop, the same thing the browser drop zone does.
func (w *Window) choosePhotos() {
	paths, err := pickFiles()
	if err != nil || len(paths) == 0 {
		return
	}
	w.deliver(paths)
}

// deliver makes one drop out of the given files, whether they came from the
// dialog or from Explorer by drag and drop.
func (w *Window) deliver(paths []string) {
	w.mu.Lock()
	w.pane = paneSend
	w.mu.Unlock()

	w.setBusy(fmt.Sprintf("Sending %d %s…", len(paths), plural(len(paths), "photo", "photos")))
	id, err := w.upload(paths)
	w.mu.Lock()
	w.busy = ""
	if err != nil {
		w.notice = err.Error()
	} else {
		w.send = &drop{
			id:      id,
			expires: time.Now().Add(5 * time.Minute),
			count:   len(paths),
		}
		w.qrFor = ""
		w.notice = ""
	}
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

type openFileName struct {
	size         uint32
	owner        syscall.Handle
	instance     syscall.Handle
	filter       *uint16
	customFilter *uint16
	maxCustom    uint32
	filterIndex  uint32
	file         *uint16
	maxFile      uint32
	fileTitle    *uint16
	maxFileTitle uint32
	initialDir   *uint16
	title        *uint16
	flags        uint32
	fileOffset   uint16
	fileExt      uint16
	defaultExt   *uint16
	customData   uintptr
	hook         uintptr
	template     *uint16
	reserved     unsafe.Pointer
	reservedLen  uint32
	flagsEx      uint32
}

const (
	ofnAllowMultiSelect = 0x00000200
	ofnExplorer         = 0x00080000
	ofnFileMustExist    = 0x00001000
	ofnPathMustExist    = 0x00000800
	ofnHideReadOnly     = 0x00000004
)

// pickFiles shows the native "open" dialog and returns the chosen paths.
func pickFiles() ([]string, error) {
	if err := procGetOpenFileNameW.Find(); err != nil {
		return nil, err
	}
	filter := strings.Join([]string{
		"Photos and videos", "*.jpg;*.jpeg;*.png;*.gif;*.webp;*.heic;*.heif;*.mp4;*.mov",
		"All files", "*.*",
	}, "\x00") + "\x00\x00"

	buffer := make([]uint16, 64*1024)
	filterPtr, _ := syscall.UTF16PtrFromString(filter)
	title, _ := syscall.UTF16PtrFromString("Choose photos to send")

	dialog := openFileName{
		filter:      filterPtr,
		filterIndex: 1,
		file:        &buffer[0],
		maxFile:     uint32(len(buffer)),
		title:       title,
		flags:       ofnAllowMultiSelect | ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnHideReadOnly,
	}
	dialog.size = uint32(unsafe.Sizeof(dialog))

	ok, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&dialog)))
	if ok == 0 {
		return nil, nil
	}
	return splitPaths(buffer), nil
}

// splitPaths decodes the dialog's multi-select result: a folder followed by
// names, or a single full path.
func splitPaths(buffer []uint16) []string {
	parts := make([]string, 0, 8)
	start := 0
	for i, value := range buffer {
		if value != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buffer[start:i]))
		start = i + 1
	}
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return parts
	}
	out := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		out = append(out, filepath.Join(parts[0], name))
	}
	return out
}
