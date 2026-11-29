//go:build windows

package appui

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// click runs whatever button is under the pointer. Painting records the
// rectangles, so the two can never disagree about where a button is.
func (w *Window) click(x, y int32) {
	w.mu.Lock()
	prompt := w.updatePrompt
	hotspotPrompt := w.hotspotPrompt
	confirming := w.confirm != nil
	w.mu.Unlock()
	id := w.hotspotAt(x, y)
	if prompt {
		// The update card is modal for the panes, but the caption's own
		// controls remain usable so the window never traps the user.
		if strings.HasPrefix(id, "update:") || strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if hotspotPrompt {
		if strings.HasPrefix(id, "hotspot:") || strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if confirming {
		if strings.HasPrefix(id, "confirm:") || strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if id != "" {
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
	if w.pane == paneSettings && w.pinEditing && w.confirm == nil {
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
		// The red clears the moment the field is whole again.
		if len(w.pin) == 6 {
			w.pinInvalid = false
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
	editing := w.pinEditing && w.confirm == nil
	w.mu.Unlock()
	if editing {
		w.savePin()
	}
}

// cancelled is Escape: it closes the PIN editor without saving.
func (w *Window) cancelled() {
	w.mu.Lock()
	prompt := w.updatePrompt
	hotspotPrompt := w.hotspotPrompt
	confirming := w.confirm != nil
	w.mu.Unlock()
	if prompt {
		w.dismissUpdate()
		return
	}
	if hotspotPrompt {
		w.mu.Lock()
		w.hotspotPrompt = false
		w.mu.Unlock()
		w.repaint()
		return
	}
	if confirming {
		w.cancelConfirm()
		return
	}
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
	case id == "confirm:yes":
		w.confirmYes()
	case id == "confirm:no":
		w.cancelConfirm()
	case id == "tab:send" || id == "tab:receive" || id == "tab:settings":
		wasRecording := false
		w.mu.Lock()
		if w.recording != "" {
			wasRecording = true
		}
		if id != "tab:settings" && w.pinEditing && len(w.pin) != 6 {
			// Half a PIN is not something to walk away from: the editor turns
			// red and the window stays on Settings until it is finished or
			// cancelled.
			w.pinInvalid = true
			w.mu.Unlock()
			if wasRecording {
				w.resumeHotkeys()
			}
			w.setError("Finish the six-digit PIN, or cancel it.")
			w.repaint()
			return
		}
		w.recording = ""
		w.hotspotPrompt = false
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
		w.pinInvalid = false
		w.notice = ""
		w.noticeBad = false
		w.mu.Unlock()
		if wasRecording {
			w.resumeHotkeys()
		}
		w.repaint()
	case id == "pair:new":
		w.pairNewPhone()
	case strings.HasPrefix(id, "pair:"):
		w.askForgetPair(strings.TrimPrefix(id, "pair:"))
	case id == "send:choose":
		w.choosePhotos()
	case id == "send:reset":
		w.askDiscardSend()
	case id == "receive:start":
		w.startReceive()
	case id == "receive:cancel":
		w.askCancelReceive()
	case id == "receive:save":
		w.finishReceive()
	case id == "receive:folder":
		w.chooseReceiveFolder()
	case id == "receive:receipt-close":
		w.dismissReceiveReceipt(0)
	case id == "receive:discard":
		w.askDiscardReceive()
	case id == "receive:zip":
		w.mu.Lock()
		if w.receive != nil && w.busy == "" {
			w.receive.zip = !w.receive.zip
		}
		w.mu.Unlock()
		w.repaint()
	case id == "received:open":
		w.mu.Lock()
		w.notice = ""
		w.noticeBad = false
		w.mu.Unlock()
		if _, err := w.post("/api/received/open", nil); err != nil {
			w.setError(err.Error())
		}
		w.repaint()
	case strings.HasPrefix(id, "received:select:"):
		w.selectReceived(strings.TrimPrefix(id, "received:select:"))
	case strings.HasPrefix(id, "received:open:"):
		w.receivedAction(strings.TrimPrefix(id, "received:open:"), false)
	case strings.HasPrefix(id, "received:reveal:"):
		w.receivedAction(strings.TrimPrefix(id, "received:reveal:"), true)
	case id == "received:clear":
		w.askClearReceived()
	case id == "settings:security":
		current := w.snapshot().SecurityMode
		if !current && !w.snapshot().PinSet {
			// A locked door needs a key: open the editor in its error state and
			// say what is missing instead of letting the server refuse.
			w.mu.Lock()
			w.pinEditing = true
			w.pin = ""
			w.pinInvalid = true
			w.mu.Unlock()
			w.setError("Set a six-digit PIN to turn Security mode on.")
			w.repaint()
			return
		}
		w.toggle("security_mode", current, "Security mode needs a PIN first.")
	case id == "settings:pin-edit":
		w.mu.Lock()
		w.pinEditing = !w.pinEditing
		w.pin = ""
		w.pinInvalid = false
		w.mu.Unlock()
		w.setNotice("")
		w.repaint()
	case id == "shortcut:send" || id == "shortcut:receive":
		w.beginShortcutRecording(strings.TrimPrefix(id, "shortcut:"))
	case id == "shortcut:cancel":
		w.cancelShortcutRecording()
	case id == "update:now":
		w.installUpdate()
	case id == "update:restart":
		w.restartUpdate()
	case id == "update:later":
		w.dismissUpdate()
	case id == "settings:pin-cancel":
		w.cancelled()
	case id == "settings:zip":
		w.toggle("receive_zip", w.snapshot().ReceiveZip, "")
	case id == "settings:pin":
		w.savePin()
	case id == "settings:folder":
		w.chooseFolder()
	case id == "settings:log":
		w.openLog()
	case id == "settings:update":
		w.checkForUpdates()
	case id == "hotspot:open":
		w.mu.Lock()
		w.hotspotPrompt = true
		w.mu.Unlock()
		w.setNotice("")
		w.repaint()
	case id == "hotspot:close":
		w.mu.Lock()
		w.hotspotPrompt = false
		w.mu.Unlock()
		w.repaint()
	case id == "hotspot:start":
		w.startHotspot()
	case id == "hotspot:stop":
		w.stopHotspot()
	case id == "win:min":
		if w.hwnd != 0 {
			procShowWindow.Call(uintptr(w.hwnd), swMinimize)
		}
	case id == "win:max":
		if w.hwnd != 0 {
			command := uintptr(swMaximize)
			if w.isMaximized() {
				command = swRestore
			}
			procShowWindow.Call(uintptr(w.hwnd), command)
		}
	case id == "win:close":
		w.Close()
	case id == "theme:toggle":
		go w.toggleTheme()
	}
}

// requestConfirm opens the one destructive-action dialog. The action that
// opened it has not run yet; confirmYes is the only path that changes data.
func (w *Window) requestConfirm(c confirmation) {
	if c.Kind == "" || c.Title == "" {
		return
	}
	w.mu.Lock()
	w.confirm = &c
	w.notice = ""
	w.noticeBad = false
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) cancelConfirm() {
	w.mu.Lock()
	had := w.confirm != nil
	w.confirm = nil
	w.mu.Unlock()
	if had {
		w.repaint()
	}
}

func (w *Window) confirmYes() {
	w.mu.Lock()
	c := w.confirm
	w.confirm = nil
	w.mu.Unlock()
	if c == nil {
		return
	}
	switch c.Kind {
	case "pair":
		w.forgetPhone(c.Target)
	case "send-reset":
		w.discardSend(c.Target)
	case "receive-discard":
		w.discardReceive(c.Target, "Photos discarded. Nothing was saved to this PC.")
	case "receive-cancel":
		w.discardReceive(c.Target, "Receive cancelled. Nothing was saved to this PC.")
	case "received-clear":
		w.clearArrivals()
	case "pin":
		w.savePinNow(c.Target)
	}
}

func (w *Window) askForgetPair(id string) {
	if id == "" {
		return
	}
	label := "this phone"
	for _, device := range w.snapshot().Pairs {
		if device.ID == id {
			if device.Label != "" {
				label = device.Label
			}
			break
		}
	}
	w.requestConfirm(confirmation{
		Kind: "pair", Target: id,
		Title:   "Forget " + label + "?",
		Body:    "It will need a new receive code before it can send to this PC again. Photos already saved here stay untouched.",
		Confirm: "Forget phone", Cancel: "Keep phone",
	})
}

func (w *Window) askDiscardSend() {
	w.mu.Lock()
	drop := w.send
	w.mu.Unlock()
	if drop == nil {
		return
	}
	w.requestConfirm(confirmation{
		Kind: "send-reset", Target: drop.id,
		Title:   "Discard this drop?",
		Body:    "The phone link stops working and HandDrop removes the staged copies. Your original files stay untouched.",
		Confirm: "Discard drop", Cancel: "Keep it",
	})
}

func (w *Window) askDiscardReceive() {
	if w.receiveBusy() {
		return
	}
	w.mu.Lock()
	request := w.receive
	w.mu.Unlock()
	if request == nil {
		return
	}
	w.requestConfirm(confirmation{
		Kind: "receive-discard", Target: request.id,
		Title:   "Discard these photos?",
		Body:    "They stay on your phone. Nothing has been written to this PC yet, so this only removes the staging copy.",
		Confirm: "Discard photos", Cancel: "Keep them",
	})
}

func (w *Window) askCancelReceive() {
	if w.receiveBusy() {
		return
	}
	w.mu.Lock()
	request := w.receive
	hasFiles := request != nil && len(request.files) > 0
	w.mu.Unlock()
	if request == nil {
		return
	}
	if !hasFiles {
		w.discardReceive(request.id, "Receive code cancelled.")
		return
	}
	w.requestConfirm(confirmation{
		Kind: "receive-cancel", Target: request.id,
		Title:   "Cancel this receive code?",
		Body:    "The photos already sent are removed from staging. Nothing is saved to this PC.",
		Confirm: "Cancel code", Cancel: "Keep waiting",
	})
}

func (w *Window) askClearReceived() {
	if len(w.snapshot().Received) == 0 {
		return
	}
	w.requestConfirm(confirmation{
		Kind:    "received-clear",
		Title:   "Clear arrivals?",
		Body:    "Only this list is cleared. Every file stays in its folder on this PC.",
		Confirm: "Clear list", Cancel: "Keep list",
	})
}

func (w *Window) forgetPhone(id string) {
	if err := w.deleteRequest("/api/pairs/" + url.PathEscape(id)); err != nil {
		w.setError("Could not forget this phone. Try again.")
	} else {
		w.flashNotice("Phone forgotten. Scan a new receive code to link it again.")
	}
	w.fetch()
	w.repaint()
}

func (w *Window) discardSend(id string) {
	w.mu.Lock()
	if w.send == nil || w.send.id != id {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	if err := w.deleteRequest("/api/drop/" + url.PathEscape(id)); err != nil {
		// Keep the card. A failed discard is not a discard; the person can
		// press the X again instead of being left with a dead screen.
		w.setError("Could not discard this drop. It is still open.")
		w.fetch()
		w.repaint()
		return
	}
	w.mu.Lock()
	if w.send != nil && w.send.id == id {
		w.send = nil
		w.qr = nil
		w.qrFor = ""
	}
	w.mu.Unlock()
	w.flashNotice("Drop discarded. Your originals are untouched.")
	w.fetch()
	w.repaint()
}

// discardReceive removes a receive code and its staging copy. It is used for
// both Cancel and Discard after the confirmation, so there is one cleanup path.
func (w *Window) discardReceive(id, message string) {
	w.mu.Lock()
	if w.receive == nil || w.receive.id != id {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	if err := w.deleteRequest("/api/receive/" + url.PathEscape(id)); err != nil {
		// The staged copy may still be there. Leave the ready card up so the
		// person can retry or save instead of silently losing the batch.
		w.setError("Could not cancel this receive. Try again.")
		w.fetch()
		w.repaint()
		return
	}
	w.mu.Lock()
	if w.receive != nil && w.receive.id == id {
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.receiveReceipt = nil
		w.receiveReceiptSeq++
	}
	w.mu.Unlock()
	w.flashNotice(message)
	w.fetch()
	w.repaint()
}

func (w *Window) clearArrivals() {
	w.mu.Lock()
	w.receivedThumbs = nil
	w.receivedPreview = nil
	w.receivedInflight = nil
	w.receivedIndex = nil
	w.receivedIndexLen = 0
	w.receivedPruneAt = 0
	w.receivedPruneFor = 0
	w.receivedScroll = 0
	w.receivedSel = ""
	w.mu.Unlock()
	if _, err := w.post("/api/received/clear", nil); err != nil {
		w.setError("Could not clear the arrivals list. Try again.")
	} else {
		w.flashNotice("Arrivals cleared. Files stay in your folder.")
	}
	w.fetch()
	w.repaint()
}

// receiveBusy reports whether a copy owns the current request. The ready card
// still paints its controls, so each one checks this before mutating the batch.
func (w *Window) receiveBusy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.busy != ""
}

// pairNewPhone is the missing door in Settings: it goes to Receive and creates
// the code, instead of making the person find the other tab and press Generate.
func (w *Window) pairNewPhone() {
	w.mu.Lock()
	w.pane = paneReceive
	active := w.receive != nil
	w.notice = ""
	w.noticeBad = false
	w.mu.Unlock()
	w.repaint()
	if !active {
		w.startReceive()
	}
}

func (w *Window) openLog() {
	if _, err := w.post("/api/logs/open", nil); err != nil {
		w.setError(err.Error())
	} else {
		w.flashNotice("Log opened.")
	}
	w.repaint()
}

// flashNotice is a short result receipt: it says what just happened and clears
// itself without the person having to dismiss a footer message. A newer notice
// gets a new sequence, so the old timer cannot erase it.
func (w *Window) flashNotice(message string) {
	w.flashNoticeFor(message, 4*time.Second)
}

func (w *Window) flashNoticeFor(message string, after time.Duration) {
	if message == "" {
		return
	}
	w.mu.Lock()
	w.noticeSeq++
	seq := w.noticeSeq
	w.notice = message
	w.noticeBad = false
	w.mu.Unlock()
	w.repaint()
	time.AfterFunc(after, func() {
		w.mu.Lock()
		if w.noticeSeq == seq && w.notice == message {
			w.notice = ""
		}
		w.mu.Unlock()
		w.repaint()
	})
}

// startHotspot creates the direct Wi-Fi network. It runs off the paint
// thread because Windows may take several seconds to bring the adapter up;
// the footer says what is happening instead of freezing the window.
func (w *Window) startHotspot() {
	w.setBusy("Creating the direct link…")
	go func() {
		_, err := w.postTimeout("/api/hotspot/start", nil, 70*time.Second)
		w.mu.Lock()
		w.busy = ""
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
			w.fetch()
			w.repaint()
			return
		}
		w.flashNotice("Direct link ready. Join it, then scan the HandDrop code.")
		w.fetch()
		w.repaint()
	}()
}

// stopHotspot is the inverse. The server restores the LAN URL only after
// Windows has actually stopped the network.
func (w *Window) stopHotspot() {
	w.setBusy("Stopping the direct link…")
	go func() {
		_, err := w.postTimeout("/api/hotspot/stop", nil, 45*time.Second)
		w.mu.Lock()
		w.busy = ""
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		} else {
			w.flashNotice("Direct link off. The normal Wi-Fi code still works.")
		}
		w.fetch()
		w.repaint()
	}()
}

// receivedAction opens or reveals one received photo without blocking the
// paint thread. The file ID is escaped as one path segment, so names with
// spaces, accents or punctuation never turn into extra route segments.
func (w *Window) receivedAction(id string, reveal bool) {
	if id == "" {
		return
	}
	action := "open"
	message := "Opened."
	if reveal {
		action = "reveal"
		message = "Revealed in its folder."
	}
	w.setNotice("")
	go func() {
		if _, err := w.post("/api/received/"+url.PathEscape(id)+"/"+action, nil); err != nil {
			w.setError(err.Error())
		} else {
			w.flashNotice(message)
		}
		w.repaint()
	}()
}

func (w *Window) snapshot() snapshot {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

func (w *Window) setNotice(message string) {
	w.mu.Lock()
	w.noticeSeq++
	w.notice = message
	w.noticeBad = false
	w.mu.Unlock()
}

// setError is a notice the footer paints in the error colour.
func (w *Window) setError(message string) {
	w.mu.Lock()
	w.noticeSeq++
	w.notice = message
	w.noticeBad = true
	w.mu.Unlock()
}

// checkForUpdates is the manual door for Settings. It forces the same cached
// check the background watcher uses, then lets the normal state poll open the
// card when the server found an actionable release.
func (w *Window) checkForUpdates() {
	w.mu.Lock()
	if w.busy != "" {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	w.setBusy("Checking for updates…")
	go func() {
		reply, err := w.postTimeout("/api/update/check", nil, 25*time.Second)
		if err != nil {
			w.mu.Lock()
			w.busy = ""
			w.mu.Unlock()
			w.setError("Could not check for updates.")
			w.repaint()
			return
		}
		available := false
		if raw, ok := reply["update"].(map[string]any); ok {
			available, _ = raw["available"].(bool)
		}
		w.mu.Lock()
		w.busy = ""
		if available {
			w.updateDismissed = ""
		}
		w.mu.Unlock()
		if available {
			w.flashNotice("A new build is ready to install.")
		} else {
			w.flashNotice("HandDrop is up to date.")
		}
		w.fetch()
		w.repaint()
	}()
}

// dismissUpdate closes the update card for this release. A later release
// version is a new prompt; the same version does not nag on every poll.
func (w *Window) dismissUpdate() {
	w.mu.Lock()
	active := w.updatePrompt
	if w.state.Update != nil {
		w.updateDismissed = w.state.Update.Version
	}
	w.updatePrompt = false
	w.mu.Unlock()
	if active {
		w.flashNotice("Update hidden. Settings → Check for updates reopens it.")
	}
	w.repaint()
}

// installUpdate downloads and verifies the installer, then leaves the card in
// a ready-to-restart state. It never closes the app on its own: the user wins
// the race with the installer.
func (w *Window) installUpdate() {
	w.mu.Lock()
	info := w.state.Update
	ready := w.updateState.Ready
	stage := w.updateState.Stage
	w.mu.Unlock()
	if ready {
		w.restartUpdate()
		return
	}
	if stage != "" && stage != "failed" {
		return
	}
	if info == nil || !info.Available || !info.CanInstall {
		w.setError("There is no installer ready for this update yet.")
		w.repaint()
		return
	}

	w.mu.Lock()
	w.updateState = downloadState{Stage: "starting"}
	w.updatePrompt = true
	w.busy = "Downloading update…"
	w.mu.Unlock()
	w.repaint()

	go w.downloadUpdate()
	go w.pollUpdateProgress()
}

// downloadUpdate runs the server-side download. The HTTP request stays open
// while it works; the poll goroutine mirrors its progress into the modal.
func (w *Window) downloadUpdate() {
	reply, err := w.postTimeout("/api/update/apply", nil, 10*time.Minute)
	w.mu.Lock()
	hidden := !w.updatePrompt
	if err != nil {
		w.updateState.Stage = "failed"
		w.updateState.Error = err.Error()
		w.updateState.Ready = false
		w.busy = ""
	} else {
		w.updateState.Stage = "ready"
		w.updateState.Ready = true
		w.updateState.Error = ""
		if total, ok := reply["total"].(float64); ok && total >= 0 {
			w.updateState.Total = int64(total)
			w.updateState.Downloaded = int64(total)
		} else if w.updateState.Total > 0 {
			w.updateState.Downloaded = w.updateState.Total
		}
		w.busy = ""
	}
	w.mu.Unlock()
	if hidden {
		if err != nil {
			w.flashNotice("Update failed. Settings → Check for updates retries it.")
		} else {
			w.flashNotice("Update ready. Settings → Check for updates restarts it.")
		}
	}
	w.repaint()
}

// pollUpdateProgress turns the server's byte counters into the bar in the
// modal. It stops as soon as the download is ready, failed, or the card is
// gone; there is no background polling afterwards.
func (w *Window) pollUpdateProgress() {
	for {
		w.mu.Lock()
		active := w.updatePrompt && w.updateState.Stage != "" &&
			w.updateState.Stage != "ready" && w.updateState.Stage != "failed" &&
			w.updateState.Stage != "restarting"
		w.mu.Unlock()
		if !active {
			return
		}
		if reply, err := w.getJSON("/api/update/progress", 2*time.Second); err == nil {
			w.applyUpdateProgress(reply)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (w *Window) applyUpdateProgress(reply map[string]any) {
	stage, _ := reply["stage"].(string)
	if stage == "" {
		return
	}
	downloaded, _ := reply["downloaded"].(float64)
	total, _ := reply["total"].(float64)
	message, _ := reply["error"].(string)
	ready, _ := reply["ready"].(bool)

	w.mu.Lock()
	w.updateState.Stage = stage
	w.updateState.Downloaded = int64(downloaded)
	w.updateState.Total = int64(total)
	if message != "" {
		w.updateState.Error = message
	}
	switch {
	case ready || stage == "ready":
		w.updateState.Stage = "ready"
		w.updateState.Ready = true
		w.updateState.Error = ""
		if w.updateState.Total > 0 {
			w.updateState.Downloaded = w.updateState.Total
		}
		w.busy = ""
	case stage == "failed":
		w.updateState.Ready = false
		w.busy = ""
	case stage == "restarting":
		w.updateState.Ready = true
	}
	w.mu.Unlock()
	w.repaint()
}

// restartUpdate starts the verified installer. The installer closes this
// window and relaunches the new build, so the app goes down only after the
// server confirms the process started.
func (w *Window) restartUpdate() {
	w.mu.Lock()
	ready := w.updateState.Ready
	w.mu.Unlock()
	if !ready {
		w.setError("The update is not downloaded yet.")
		w.repaint()
		return
	}
	w.setBusy("Restarting HandDrop…")
	go func() {
		if _, err := w.postTimeout("/api/update/restart", nil, 30*time.Second); err != nil {
			w.mu.Lock()
			w.updateState.Stage = "failed"
			w.updateState.Error = err.Error()
			w.updateState.Ready = false
			w.busy = ""
			w.mu.Unlock()
			w.repaint()
			return
		}
		// The installer has started; step out of its way before /RELAUNCH
		// opens the new build, so the new instance does not just activate this
		// old window and exit.
		time.AfterFunc(150*time.Millisecond, w.Close)
	}()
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
		w.setError(message)
	}
	w.fetch()
	w.repaint()
}

// savePin validates the six digits and, when a PIN or a remembered phone
// already exists, asks before the destructive part: a PIN change revokes every
// remembered phone. A first PIN with no phones is saved immediately.
func (w *Window) savePin() {
	w.mu.Lock()
	pin := w.pin
	w.mu.Unlock()

	if len(pin) != 6 {
		w.mu.Lock()
		w.pinInvalid = true
		w.mu.Unlock()
		w.setError("The Access PIN has six digits.")
		w.repaint()
		return
	}
	state := w.snapshot()
	if state.PinSet || len(state.Pairs) > 0 {
		w.requestConfirm(confirmation{
			Kind: "pin", Target: pin,
			Title:   "Change the Access PIN?",
			Body:    "Every remembered phone is unlinked and will need a new receive code. Photos already saved here stay untouched.",
			Confirm: "Change PIN", Cancel: "Keep current PIN",
		})
		return
	}
	w.savePinNow(pin)
}

func (w *Window) savePinNow(pin string) {
	if _, err := w.post("/api/settings", map[string]any{"pin": pin}); err != nil {
		w.setError(err.Error())
		w.repaint()
		return
	}
	w.mu.Lock()
	w.pin = ""
	w.pinEditing = false
	w.pinInvalid = false
	w.mu.Unlock()
	w.flashNotice("PIN saved. Remembered phones were unlinked.")
	w.fetch()
	w.repaint()
}

// beginShortcutRecording opens a row for one key combination. The global
// hotkeys are unregistered for the duration: otherwise Windows consumes a
// combination such as Ctrl+Shift+R before the recorder ever sees it.
func (w *Window) beginShortcutRecording(which string) {
	w.mu.Lock()
	w.recording = which
	w.recordSeq++
	seq := w.recordSeq
	w.mu.Unlock()
	w.setHotkeysPaused(true)
	w.setNotice("Press the keys for the new shortcut. Escape keeps the old one.")
	w.repaint()
	if w.hwnd != 0 {
		time.AfterFunc(30*time.Second, func() { w.expireShortcutRecording(which, seq) })
	}
}

func (w *Window) cancelShortcutRecording() {
	w.mu.Lock()
	w.recording = ""
	w.recordSeq++
	w.mu.Unlock()
	w.setHotkeysPaused(false)
	w.setNotice("")
	w.repaint()
}

func (w *Window) expireShortcutRecording(which string, seq uint64) {
	w.mu.Lock()
	expired := w.recording == which && w.recordSeq == seq
	if expired {
		w.recording = ""
		w.recordSeq++
	}
	w.mu.Unlock()
	if !expired {
		return
	}
	w.setHotkeysPaused(false)
	w.setError("Shortcut recording timed out. Press Change to try again.")
	w.repaint()
}

// setHotkeysPaused is a local, short call: the server only forwards it to the
// tray window. Keeping it synchronous avoids a resume overtaking a pause.
func (w *Window) setHotkeysPaused(paused bool) {
	if w.hwnd == 0 {
		return
	}
	path := "/api/hotkeys/resume"
	if paused {
		path = "/api/hotkeys/pause"
	}
	_, _ = w.postTimeout(path, nil, 2*time.Second)
}

func (w *Window) resumeHotkeys() {
	w.mu.Lock()
	w.recording = ""
	w.recordSeq++
	w.mu.Unlock()
	w.setHotkeysPaused(false)
}

func (w *Window) recordingKeys() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.recording != ""
}

// keyPressed routes a key to the shortcut recorder while it is listening.
func (w *Window) keyPressed(vk uint32) bool {
	w.mu.Lock()
	recording := w.recording != ""
	w.mu.Unlock()
	if !recording {
		return false
	}
	w.hotkeyKey(vk)
	return true
}

// hotkeyKey turns one key press into the shortcut string the server stores,
// reading the modifiers that are down right now.
func (w *Window) hotkeyKey(vk uint32) {
	ctrl, alt, shift, win := modifierKeys()
	w.hotkeyKeyWith(vk, ctrl, alt, shift, win)
}

// hotkeyKeyWith is hotkeyKey with the modifiers handed in, so the rule can be
// checked without a keyboard.
func (w *Window) hotkeyKeyWith(vk uint32, ctrl, alt, shift, win bool) {
	w.mu.Lock()
	which := w.recording
	w.mu.Unlock()
	if which == "" {
		return
	}
	if vk == vkEscape {
		w.cancelShortcutRecording()
		return
	}
	if isModifierKey(vk) {
		return
	}
	name := keyName(vk)
	if name == "" {
		w.setError("Use a letter, a number or F1 to F24.")
		w.repaint()
		return
	}
	spec := hotkeySpec(name, ctrl, alt, shift, win)
	if spec == "" {
		w.setError("Hold Ctrl, Alt, Shift or Win as well.")
		w.repaint()
		return
	}
	field, label := "hotkey", "Send"
	if which == "receive" {
		field, label = "receive_hotkey", "Receive"
	}
	w.mu.Lock()
	w.recording = ""
	w.recordSeq++
	w.mu.Unlock()
	_, err := w.post("/api/settings", map[string]any{field: spec})
	// The tray may have accepted the new pair while the hotkeys were paused;
	// register the current pair either way so a rejected combination does not
	// leave the app without shortcuts.
	w.setHotkeysPaused(false)
	if err != nil {
		w.setError(err.Error())
		w.repaint()
		return
	}
	w.flashNotice(label + " shortcut is now " + spec + ".")
	w.fetch()
	w.repaint()
}

// modifierKeys reads the modifiers that are down right now.
func modifierKeys() (ctrl, alt, shift, win bool) {
	down := func(vk uintptr) bool {
		state, _, _ := procGetKeyState.Call(vk)
		return int16(state) < 0
	}
	return down(vkControl) || down(vkRControl) || down(vkLControl),
		down(vkMenu) || down(vkLMenu) || down(vkRMenu),
		down(vkShift) || down(vkLShift) || down(vkRShift),
		down(vkLWin) || down(vkRWin)
}

func isModifierKey(vk uint32) bool {
	switch vk {
	case vkShift, vkControl, vkMenu, vkLShift, vkRShift, vkLControl, vkRControl, vkLMenu, vkRMenu, vkLWin, vkRWin:
		return true
	}
	return false
}

// keyName is the name a shortcut uses for a virtual key, or "" when the key
// is not one the shortcuts accept.
func keyName(vk uint32) string {
	switch {
	case vk >= 0x41 && vk <= 0x5A:
		return string(rune(vk))
	case vk >= 0x30 && vk <= 0x39:
		return string(rune(vk))
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x6F)
	}
	return ""
}

// hotkeySpec assembles "Ctrl+Alt+K". A shortcut without a modifier is refused:
// it would swallow a plain key everywhere on the PC.
func hotkeySpec(name string, ctrl, alt, shift, win bool) string {
	parts := make([]string, 0, 5)
	for _, item := range []struct {
		on   bool
		name string
	}{{ctrl, "Ctrl"}, {alt, "Alt"}, {shift, "Shift"}, {win, "Win"}} {
		if item.on {
			parts = append(parts, item.name)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// pickFolder asks the server for the native folder browser, which runs on
// this same PC, so the dialog appears on top of this window.
func (w *Window) pickFolder(initial string) (folder string, cancelled bool, err error) {
	reply, err := w.post("/api/folder", map[string]any{"initial": initial})
	if err != nil {
		return "", false, err
	}
	if value, _ := reply["cancelled"].(bool); value {
		return "", true, nil
	}
	folder, _ = reply["folder"].(string)
	if folder == "" {
		return "", true, nil
	}
	return folder, false, nil
}

// chooseFolder is the Settings destination button. The chosen folder is
// remembered by the server before the state refresh below.
func (w *Window) chooseFolder() {
	w.setBusy("Choosing a folder…")
	folder, cancelled, err := w.pickFolder(w.snapshot().ReceiveFolder)
	w.mu.Lock()
	w.busy = ""
	w.mu.Unlock()
	if err != nil {
		w.setError(err.Error())
		w.repaint()
		return
	}
	if cancelled {
		w.repaint()
		return
	}
	w.flashNotice("Saving to " + folder)
	w.fetch()
	w.repaint()
}

// startReceive asks the server for a receive code.
func (w *Window) startReceive() {
	w.mu.Lock()
	if w.receive != nil || w.busy != "" {
		w.mu.Unlock()
		return
	}
	w.busy = "Creating a code…"
	w.mu.Unlock()
	w.repaint()

	// Creating a code is local and quick, but it is still a request: keep the
	// paint thread free so a slow or wedged server cannot freeze the window.
	go func() {
		reply, err := w.post("/api/receive", nil)
		var id, folder string
		var zip bool
		if err == nil {
			id, _ = reply["id"].(string)
			if id == "" {
				err = errors.New("HandDrop could not create a code.")
			} else {
				folder, _ = reply["folder"].(string)
				zip, _ = reply["zip"].(bool)
			}
		}
		w.mu.Lock()
		w.busy = ""
		if err == nil {
			w.receive = &request{id: id, expires: time.Now().Add(5 * time.Minute), folder: folder, zip: zip}
			w.receiveReceipt = nil
			w.receiveReceiptSeq++
			w.recvQR = nil
			w.recvID = ""
			w.notice = ""
			w.noticeBad = false
		}
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		} else {
			w.fetch()
		}
		w.repaint()
	}()
}

// finishReceive saves what the phone sent. The ready card already shows the
// destination, and Change edits it there; Save therefore does not open a second
// folder dialog. The copy runs off the paint thread: a large batch must not
// freeze the window, and the footer can keep saying it is saving. A successful
// save replaces the card with a short receipt that returns to the menu alone.
func (w *Window) finishReceive() {
	w.mu.Lock()
	request := w.receive
	busy := w.busy
	w.mu.Unlock()
	if request == nil || busy != "" {
		return
	}

	folder := request.folder
	if folder == "" {
		folder = w.snapshot().ReceiveFolder
	}
	if folder == "" {
		folder = w.snapshot().Folder
	}
	if folder == "" {
		w.setBusy("Choosing a folder…")
		chosen, cancelled, err := w.pickFolder("")
		w.mu.Lock()
		w.busy = ""
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
			w.repaint()
			return
		}
		if cancelled {
			w.repaint()
			return
		}
		folder = chosen
	}

	w.mu.Lock()
	if w.receive == nil || w.receive.id != request.id || w.busy != "" {
		w.mu.Unlock()
		return
	}
	w.busy = "Saving…"
	w.mu.Unlock()
	w.repaint()

	go w.saveReceived(request, folder)
}

// saveReceived is the background half of Save. It keeps the ready card on a
// failure so the batch is not lost, and turns a success into the receipt that
// names the folder and the real saved/duplicate counts.
func (w *Window) saveReceived(request *request, folder string) {
	reply, err := w.postTimeout("/api/receive/"+url.PathEscape(request.id)+"/save",
		map[string]any{"folder": folder, "zip": request.zip}, 10*time.Minute)

	var receipt *receiveReceipt
	w.mu.Lock()
	w.busy = ""
	if err == nil {
		saved := intJSON(reply["saved"])
		duplicates := intJSON(reply["duplicates"])
		landed, _ := reply["folder"].(string)
		if landed == "" {
			landed = folder
		}
		if w.receive != nil && w.receive.id == request.id {
			w.receive = nil
			w.recvQR = nil
			w.recvID = ""
		}
		w.receiveReceiptSeq++
		w.receiveReceipt = &receiveReceipt{
			Folder: landed, Saved: saved, Count: intJSON(reply["count"]),
			Duplicates: duplicates, Zip: request.zip, Seq: w.receiveReceiptSeq,
		}
		receipt = w.receiveReceipt
		w.notice = ""
		w.noticeBad = false
	} else {
		w.notice = err.Error()
		w.noticeBad = true
	}
	w.mu.Unlock()
	if receipt != nil {
		w.armReceiveReceipt(receipt.Seq)
	}
	w.fetch()
	w.repaint()
}

// chooseReceiveFolder lets the ready card change the destination in place.
// The choice belongs to this hand-off; saving it also becomes the remembered
// Receive folder on the PC, which keeps the next batch one click away.
func (w *Window) chooseReceiveFolder() {
	if w.receiveBusy() {
		return
	}
	w.mu.Lock()
	request := w.receive
	w.mu.Unlock()
	if request == nil {
		return
	}
	start := request.folder
	if start == "" {
		start = w.snapshot().ReceiveFolder
	}
	w.setBusy("Choosing a folder…")
	folder, cancelled, err := w.pickFolder(start)
	w.mu.Lock()
	w.busy = ""
	if err != nil {
		w.notice = err.Error()
		w.noticeBad = true
	} else if !cancelled && w.receive != nil && w.receive.id == request.id {
		w.receive.folder = folder
		w.notice = ""
	}
	w.mu.Unlock()
	w.repaint()
}

func (w *Window) armReceiveReceipt(seq uint64) {
	time.AfterFunc(3*time.Second, func() {
		w.dismissReceiveReceipt(seq)
	})
}

func (w *Window) dismissReceiveReceipt(seq uint64) {
	w.mu.Lock()
	if w.receiveReceipt != nil && (seq == 0 || w.receiveReceipt.Seq == seq) {
		w.receiveReceipt = nil
	}
	w.mu.Unlock()
	w.repaint()
}

func intJSON(value any) int {
	if number, ok := value.(float64); ok {
		return int(number)
	}
	return 0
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
	if w.busy != "" {
		w.mu.Unlock()
		return
	}
	if w.send != nil {
		w.mu.Unlock()
		// Replacing a live drop would strand its phone link with no card and
		// no way to discard it. Make the old batch a deliberate choice.
		w.setError("Finish or discard this drop before starting another one.")
		w.repaint()
		return
	}
	w.pane = paneSend
	w.busy = fmt.Sprintf("Sending %d %s…", len(paths), plural(len(paths), "photo", "photos"))
	w.mu.Unlock()
	w.repaint()

	// A 2 GB batch must not hold the paint thread while it streams. The footer
	// says what is happening and the card appears when the server has the drop.
	go func() {
		id, err := w.upload(paths)
		w.mu.Lock()
		w.busy = ""
		if err != nil {
			w.notice = err.Error()
			w.noticeBad = true
		} else {
			w.send = &drop{
				id:      id,
				expires: time.Now().Add(5 * time.Minute),
				count:   len(paths),
			}
			w.qrFor = ""
			w.notice = ""
			w.noticeBad = false
		}
		w.mu.Unlock()
		w.fetch()
		w.repaint()
	}()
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
