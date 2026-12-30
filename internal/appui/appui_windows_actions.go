//go:build windows

package appui

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/PedroNascimento09/handdrop/internal/config"
)

// click runs whatever button is under the pointer. Painting records the
// rectangles, so the two can never disagree about where a button is.
func (w *Window) click(x, y int32) {
	w.mu.Lock()
	prompt := w.updatePrompt
	hotspotPrompt := w.hotspotPrompt
	tutorialOpen := w.tutorialOpen
	pinDialog := w.pinEditing && w.pane == paneSettings
	noteDialog := w.noteOpen && w.pane == paneSend
	qrFull := w.qrFull
	langMenu := w.langMenuOpen
	qrPresent := (w.pane == paneSend && w.qr != nil) || (w.pane == paneReceive && w.recvQR != nil)
	w.mu.Unlock()
	id := w.hotspotAt(x, y)
	// A pointer click takes the focus back from the keyboard; the next Tab
	// starts again from the first visible control.
	w.mu.Lock()
	focusWas := w.settingsFocus
	w.settingsFocus = ""
	w.mu.Unlock()
	if focusWas != "" {
		w.repaint()
	}
	if langMenu {
		// The list is closed by a click on a row or anywhere else; nothing
		// behind it runs for that click.
		if strings.HasPrefix(id, "lang:") {
			w.run(id)
			return
		}
		w.mu.Lock()
		w.langMenuOpen = false
		w.langFocus = -1
		w.mu.Unlock()
		w.repaint()
		return
	}
	if qrFull {
		// The full-window code is modal over everything else: only its close
		// cross works, and a code that vanished closes the view instead of
		// trapping the window.
		if !qrPresent {
			w.mu.Lock()
			w.qrFull = false
			w.mu.Unlock()
			w.repaint()
			return
		}
		if id == "qr:close" {
			w.run(id)
		}
		return
	}
	if tutorialOpen {
		// The guide is modal for the pane, but the caption stays usable so
		// the window never traps the person.
		if id == "tutorial:close" || strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if noteDialog {
		// The text card is modal for the Send pane, but the tabs keep working
		// so the window never traps the person on it.
		if strings.HasPrefix(id, "note:") || strings.HasPrefix(id, "win:") ||
			strings.HasPrefix(id, "theme:") || strings.HasPrefix(id, "tab:") {
			w.run(id)
		}
		return
	}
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
	if pinDialog {
		// The PIN card is modal for everything under it, but the window's own
		// controls and the tabs stay reachable.
		if strings.HasPrefix(id, "settings:pin") || strings.HasPrefix(id, "win:") ||
			strings.HasPrefix(id, "theme:") || strings.HasPrefix(id, "tab:") {
			w.run(id)
		}
		return
	}
	if offer := w.pendingBeamOffer(); offer != nil {
		// An incoming PC batch is one Accept/Refuse question over the pane.
		if strings.HasPrefix(id, "beam:accept:") || strings.HasPrefix(id, "beam:refuse:") ||
			strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if w.beamLinkOpen() {
		// The Beam link card is modal for the pane until Close or Escape.
		if strings.HasPrefix(id, "beam:link:") || id == "hotspot:stop" ||
			strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
			w.run(id)
		}
		return
	}
	if w.beamPickerOpen() {
		// The PC chooser is modal for the pane until Send or Cancel.
		if strings.HasPrefix(id, "beam:toggle:") || id == "beam:pickall" || id == "beam:prev" ||
			id == "beam:next" || id == "beam:cancel" || id == "beam:send" || id == "beam:link:open" ||
			strings.HasPrefix(id, "win:") || strings.HasPrefix(id, "theme:") {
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

// typed collects the keys the two Settings editors ask for: six PIN digits,
// or a PC name of up to 32 printable characters. The window has no child
// controls, so the field only takes keys while its editor is open.
func (w *Window) typed(value rune) {
	w.mu.Lock()
	changed := false
	if w.pane == paneSend && w.noteOpen {
		if w.noteSending {
			w.mu.Unlock()
			return
		}
		runes := []rune(w.noteInput)
		limit := false
		switch {
		case value == 0:
			if len(runes) > 0 {
				w.noteInput = string(runes[:len(runes)-1])
				changed = true
			}
		case value == '\n' || (value >= 0x20 && value != 0x7f && !(value >= 0xD800 && value <= 0xDFFF)):
			if len(runes) < maxNoteRunes {
				w.noteInput += string(value)
				changed = true
			} else {
				w.noteInvalid = true
				w.noteError = "The note is too long."
				changed = true
				limit = true
			}
		}
		if changed && !limit {
			w.noteInvalid = false
			w.noteError = ""
		}
	} else if w.pane == paneSettings && w.nameEditing {
		runes := []rune(w.nameInput)
		switch {
		case value == 0:
			if len(runes) > 0 {
				w.nameInput = string(runes[:len(runes)-1])
				changed = true
			}
		case value >= 0x20 && value != 0x7f && !(value >= 0xD800 && value <= 0xDFFF) && len(runes) < 32:
			w.nameInput += string(value)
			changed = true
		}
		if changed {
			w.nameInvalid = false
		}
	} else if w.pane == paneSettings && w.pinEditing {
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

// pressed is Enter: it saves the open editor.
func (w *Window) pressed() {
	w.mu.Lock()
	editingName := w.nameEditing
	editing := w.pinEditing
	noteOpen := w.noteOpen && w.pane == paneSend
	w.mu.Unlock()
	if noteOpen {
		w.sendNote()
		return
	}
	if editingName {
		w.saveName()
		return
	}
	if editing {
		w.savePin()
	}
}

// cancelled is Escape: it closes the PIN editor without saving.
func (w *Window) cancelled() {
	w.mu.Lock()
	prompt := w.updatePrompt
	hotspotPrompt := w.hotspotPrompt
	tutorialOpen := w.tutorialOpen
	qrFull := w.qrFull
	langMenu := w.langMenuOpen
	w.mu.Unlock()
	if langMenu {
		w.mu.Lock()
		w.langMenuOpen = false
		w.langFocus = -1
		w.mu.Unlock()
		w.repaint()
		return
	}
	if qrFull {
		w.mu.Lock()
		w.qrFull = false
		w.mu.Unlock()
		w.repaint()
		return
	}
	if tutorialOpen {
		w.mu.Lock()
		w.tutorialOpen = false
		w.mu.Unlock()
		w.repaint()
		return
	}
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
	if w.beamLinkOpen() {
		w.closeBeamLink()
		return
	}
	if w.beamPickerOpen() {
		w.closeBeamPicker()
		return
	}
	w.mu.Lock()
	noteOpen := w.noteOpen && w.pane == paneSend
	w.mu.Unlock()
	if noteOpen {
		w.closeNote()
		return
	}
	w.mu.Lock()
	editingName := w.nameEditing
	editing := w.pinEditing
	w.pinEditing = false
	w.pin = ""
	w.nameEditing = false
	w.nameInput = ""
	w.nameInvalid = false
	hadFocus := w.homeFocus != 0
	w.homeFocus = 0
	w.mu.Unlock()
	if editing || editingName {
		w.setNotice("")
		w.repaint()
	} else if hadFocus {
		w.repaint()
	}
}

// run performs the action behind a button.
func (w *Window) run(id string) {
	// A click on another Settings control, or anywhere outside the name row,
	// puts the name editor away without saving the half-typed text.
	w.mu.Lock()
	cancelName := w.nameEditing && !strings.HasPrefix(id, "settings:name") &&
		!strings.HasPrefix(id, "win:") && !strings.HasPrefix(id, "theme:")
	if cancelName {
		w.nameEditing = false
		w.nameInput = ""
		w.nameInvalid = false
	}
	w.mu.Unlock()
	switch {
	case id == "lang:menu":
		w.mu.Lock()
		w.langMenuOpen = !w.langMenuOpen
		w.langFocus = -1
		w.mu.Unlock()
		w.repaint()
		return
	case strings.HasPrefix(id, "lang:"):
		w.mu.Lock()
		w.langFocus = -1
		w.mu.Unlock()
		w.chooseLanguage(strings.TrimPrefix(id, "lang:"))
		return
	case id == "toast:close":
		w.dismissToast()
		return
	case id == "tab:home" || id == "tab:send" || id == "tab:receive" || id == "tab:settings" ||
		id == "tab:pc" || id == "tab:direct":
		// Tab clicks, the Home cards and the keyboard shortcuts share this
		// path, so a switch also slides, remembers the tool tab and closes a
		// half-typed PIN or name.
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
		w.tutorialOpen = false
		w.langMenuOpen = false
		w.langFocus = -1
		switch id {
		case "tab:receive":
			w.pane = paneReceive
		case "tab:pc":
			w.pane = panePC
		case "tab:direct":
			w.pane = paneDirect
		case "tab:settings":
			w.pane = paneSettings
		case "tab:home":
			w.pane = paneHome
		default:
			w.pane = paneSend
		}
		pane := "send"
		switch w.pane {
		case paneReceive:
			pane = "receive"
		case paneSettings:
			pane = "settings"
		case paneHome, panePC, paneDirect:
			pane = ""
		}
		w.slideIn()
		// Leaving the pane, or entering it again, closes the editors: a
		// half-typed PIN or name has no business outliving the tab.
		w.pinEditing = false
		w.pin = ""
		w.pinInvalid = false
		w.nameEditing = false
		w.nameInput = ""
		w.nameInvalid = false
		w.beamTargets = nil
		w.noteOpen = false
		w.noteInput = ""
		w.noteInvalid = false
		w.noteError = ""
		w.noteSending = false
		w.notice = ""
		w.noticeBad = false
		w.homeFocus = 0
		w.qrFull = false
		w.settingsScroll = 0
		w.settingsFocus = ""
		w.mu.Unlock()
		if wasRecording {
			w.resumeHotkeys()
		}
		// Remember the tool tab for the next launch. Home and the two extra
		// pages are not saved tabs: the window always opens on the cards.
		if pane != "" {
			_, _ = w.post("/api/settings", map[string]any{"last_pane": pane})
		}
		w.repaint()
	case strings.HasPrefix(id, "settings-nav:"):
		key := strings.TrimPrefix(id, "settings-nav:")
		w.mu.Lock()
		offset, ok := w.settingsNav[key]
		if ok {
			w.settingsScroll = offset
			w.settingsFocus = ""
		}
		w.mu.Unlock()
		if ok {
			w.repaint()
		}
	case id == "settings:phones-more":
		w.phonesOpen = true
		w.repaint()
		return
	case id == "settings:phones-less":
		w.phonesOpen = false
		w.repaint()
		return
	case strings.HasPrefix(id, "pair:"):
		w.delete("/api/pairs/" + strings.TrimPrefix(id, "pair:"))
		w.fetch()
		w.repaint()
	case strings.HasPrefix(id, "pair-folder:"):
		w.choosePhoneFolder(strings.TrimPrefix(id, "pair-folder:"))
	case strings.HasPrefix(id, "pair-default:"):
		w.savePhoneFolder(strings.TrimPrefix(id, "pair-default:"), "")
	case id == "send:choose":
		w.chooseFiles()
	case id == "send:note":
		w.mu.Lock()
		w.noteOpen = true
		w.noteInput = ""
		w.noteInvalid = false
		w.noteError = ""
		w.noteSending = false
		w.notice = ""
		w.noticeBad = false
		w.mu.Unlock()
		w.repaint()
	case id == "note:cancel":
		w.closeNote()
	case id == "note:paste":
		w.pasteNote()
	case id == "note:send":
		w.sendNote()
	case id == "beam:choose":
		w.openBeamPicker()
	case id == "beam:zip":
		w.toggleBeamZip()
	case id == "beam:add":
		w.addBeamPeer()
	case id == "beam:link:open":
		w.openBeamLink()
	case id == "beam:link:close":
		w.closeBeamLink()
	case id == "beam:link:create":
		w.startHotspot()
	case id == "beam:link:copy":
		w.copyBeamInvite()
	case id == "beam:link:join":
		w.joinBeamLink()
	case id == "beam:link:leave":
		w.leaveBeamLink()
	case id == "beam:pickall":
		w.toggleBeamPickAll()
	case id == "beam:prev":
		w.stepBeamPickPage(-1)
	case id == "beam:next":
		w.stepBeamPickPage(1)
	case id == "beam:cancel":
		w.closeBeamPicker()
	case id == "beam:send":
		w.confirmBeamPick()
	case strings.HasPrefix(id, "beam:toggle:"):
		w.toggleBeamPick(strings.TrimPrefix(id, "beam:toggle:"))
	case strings.HasPrefix(id, "beam:forget:"):
		w.forgetBeamPeer(strings.TrimPrefix(id, "beam:forget:"))
	case strings.HasPrefix(id, "beam:peer:"):
		w.startBeamToPeer(strings.TrimPrefix(id, "beam:peer:"))
	case strings.HasPrefix(id, "beam:accept:"):
		w.decideBeamOffer(strings.TrimPrefix(id, "beam:accept:"), true)
	case strings.HasPrefix(id, "beam:refuse:"):
		w.decideBeamOffer(strings.TrimPrefix(id, "beam:refuse:"), false)
	case id == "activity:cancel":
		w.cancelActivity()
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
	case id == "qr:minus":
		w.adjustQRZoom(-1)
	case id == "qr:plus":
		w.adjustQRZoom(1)
	case id == "qr:full":
		w.mu.Lock()
		if (w.pane == paneSend && w.qr != nil) || (w.pane == paneReceive && w.recvQR != nil) {
			w.qrFull = true
		}
		w.mu.Unlock()
		w.repaint()
	case id == "qr:close":
		w.mu.Lock()
		w.qrFull = false
		w.mu.Unlock()
		w.repaint()
	case id == "home:phone":
		w.run("tab:send")
	case id == "home:pc":
		w.run("tab:pc")
	case id == "home:link":
		w.run("tab:pc")
		w.openBeamLink()
	case id == "home:direct":
		w.run("tab:direct")
	case id == "home:receive":
		w.openReceiveFromHome()
	case id == "direct:send":
		w.run("tab:send")
	case id == "direct:receive":
		w.openReceiveFromHome()
	case id == "tutorial:show" || id == "tutorial:help":
		w.showTutorial()
	case id == "tutorial:not-now":
		w.dismissTutorialPrompt()
	case id == "tutorial:close":
		w.mu.Lock()
		w.tutorialOpen = false
		w.mu.Unlock()
		w.repaint()
	case id == "receive:start":
		w.startReceive()
	case id == "receive:cancel":
		w.mu.Lock()
		request := w.receive
		w.receive = nil
		w.recvQR = nil
		w.recvID = ""
		w.tutorialOpen = false
		w.mu.Unlock()
		if request != nil {
			w.delete("/api/receive/" + request.id)
		}
		w.repaint()
	case id == "receive:save", id == "receive:confirm":
		w.confirmReceive()
	case id == "receive:change":
		w.chooseReceiveFolder()
	case id == "receive:discard":
		w.discardReceive()
	case id == "receive:zip":
		w.mu.Lock()
		if w.receive != nil {
			w.receive.zip = !w.receive.zip
		}
		w.mu.Unlock()
		w.repaint()
	case id == "received:open":
		w.notice = ""
		if _, err := w.post("/api/received/open", nil); err != nil {
			w.setNotice(err.Error())
		}
		w.repaint()
	case strings.HasPrefix(id, "received:select:"):
		w.selectReceived(strings.TrimPrefix(id, "received:select:"))
	case strings.HasPrefix(id, "received:open:"):
		w.receivedAction(strings.TrimPrefix(id, "received:open:"), false)
	case strings.HasPrefix(id, "received:reveal:"):
		w.receivedAction(strings.TrimPrefix(id, "received:reveal:"), true)
	case strings.HasPrefix(id, "received:preview:"):
		w.openVideoViewer(strings.TrimPrefix(id, "received:preview:"))
	case id == "received:history":
		w.openHistory()
	case id == "received:clear":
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
			w.setNotice(err.Error())
		}
		w.fetch()
		w.repaint()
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
	case id == "settings:name-edit":
		w.mu.Lock()
		w.nameEditing = true
		w.nameInput = w.state.PC
		w.nameInvalid = false
		w.notice = ""
		w.noticeBad = false
		w.mu.Unlock()
		w.repaint()
	case id == "settings:name-cancel":
		w.mu.Lock()
		w.nameEditing = false
		w.nameInput = ""
		w.nameInvalid = false
		w.mu.Unlock()
		w.setNotice("")
		w.repaint()
	case id == "settings:name-save":
		w.saveName()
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
	case id == "settings:autosave":
		w.toggle("auto_save", w.snapshot().AutoSave, "")
	case id == "settings:https":
		w.toggle("https", w.snapshot().HTTPS, "")
	case id == "settings:updates":
		w.toggle("check_updates", w.snapshot().CheckUpdates, "")
	case id == "settings:startup":
		w.toggle("start_with_windows", w.snapshot().StartWithWindows, "")
	case id == "settings:tray":
		w.toggle("close_to_tray", w.snapshot().CloseToTray, "")
	case id == "settings:menu":
		w.toggle("context_menu", w.snapshot().ContextMenu, "")
	case id == "settings:diagnostics":
		w.copyDiagnostics()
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
	case id == "settings:update":
		w.checkForUpdates()
	case id == "hotspot:open":
		w.mu.Lock()
		w.hotspotPrompt = true
		w.mu.Unlock()
		w.setNotice("")
		w.repaint()
	case id == "settings:pause":
		TogglePause()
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
		linkOpen := w.beamLinkOpen()
		if linkOpen {
			w.setNotice("Beam link ready. Copy the invite to the other PC.")
		} else {
			w.setNotice("Direct link ready. Join it, then scan the HandDrop code.")
		}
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
		} else if w.beamLinkOpen() {
			w.setNotice("Beam link stopped.")
		} else {
			w.setNotice("Direct link off. The normal Wi-Fi code still works.")
		}
		w.fetch()
		w.repaint()
	}()
}

// receivedAction opens or reveals one received photo without blocking the
// paint thread. The file ID is escaped as one path segment, so names with
// spaces, accents or punctuation never turn into extra route segments.
// applyLanguage switches the window's locale and closes the list in one step.
// It reports whether anything changed, so picking the current language is a
// quiet no-op instead of a save.
func (w *Window) applyLanguage(code string) bool {
	if code == "" || !config.ValidLanguage(code) {
		return false
	}
	w.mu.Lock()
	was := w.state.Language
	w.state.Language = code
	w.langMenuOpen = false
	w.langFocus = -1
	w.mu.Unlock()
	switched := setUILanguage(code)
	w.repaint()
	return switched || was != code
}

// chooseLanguage switches the window at once and saves the choice for the next
// scanned phone. The frame repaints in the click that picked it; the loopback
// save follows, and a failed save resyncs the window with the server.
func (w *Window) chooseLanguage(code string) {
	if code == "" || !config.ValidLanguage(code) {
		return
	}
	if !w.applyLanguage(code) {
		return
	}
	go func() {
		if _, err := w.post("/api/language", map[string]string{"language": code}); err != nil {
			w.setError(err.Error())
			w.fetch()
			w.repaint()
		}
	}()
}

// langKey drives the open language list from the keyboard: Up and Down move
// the highlight, Enter or Space picks the highlighted language, and every
// other key is swallowed so nothing behind the list reacts while it is open.
// Escape falls through to cancelled, which closes the list.
func (w *Window) langKey(vk uint32) bool {
	w.mu.Lock()
	open := w.langMenuOpen
	focus := w.langFocus
	w.mu.Unlock()
	if !open {
		return false
	}
	codes := config.LanguageCodes
	last := len(codes) - 1
	switch vk {
	case vkDown:
		if focus < 0 || focus >= last {
			focus = 0
		} else {
			focus++
		}
	case vkUp:
		if focus <= 0 || focus > last {
			focus = last
		} else {
			focus--
		}
	case vkReturn, vkSpace:
		if focus >= 0 && focus < len(codes) {
			code := codes[focus]
			w.mu.Lock()
			w.langFocus = -1
			w.mu.Unlock()
			w.chooseLanguage(code)
		}
		return true
	case vkEscape:
		return false
	case vkTab:
		// Keep focus in the list while it is open.
		return true
	default:
		return true
	}
	if focus < 0 || focus > last {
		focus = 0
	}
	w.mu.Lock()
	w.langFocus = focus
	w.mu.Unlock()
	w.repaint()
	return true
}

// openHistory opens the loopback page that lists what arrived and carries the
// language selector. It is the one place the PC chooses the language a phone
// receives, so the window must be able to reach it without typing a URL.
func (w *Window) openHistory() {
	target := w.base + "/history"
	go func() {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start(); err != nil {
			w.setNotice(err.Error())
			w.repaint()
		}
	}()
}

// openVideoViewer opens HandDrop's own loopback video card: real scrubbing,
// the original bytes and a rail that walks every received video in one place.
func (w *Window) openVideoViewer(id string) {
	if id == "" {
		return
	}
	target := w.base + "/view?id=" + url.QueryEscape(id)
	go func() {
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start(); err != nil {
			w.setNotice(err.Error())
			w.repaint()
		}
	}()
}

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
			w.setNotice(err.Error())
		} else {
			w.setNotice(message)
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
	w.notice = message
	w.noticeBad = false
	w.mu.Unlock()
}

// setError is a notice the footer paints in the error colour.
func (w *Window) setError(message string) {
	w.mu.Lock()
	w.notice = message
	w.noticeBad = true
	w.mu.Unlock()
}

// checkForUpdates is the manual door for Settings. It forces the same cached
// check the background watcher uses, then lets the normal state poll open the
// card when the server found an actionable release.
func (w *Window) checkForUpdates() {
	w.mu.Lock()
	local := w.state.LocalBuild
	w.mu.Unlock()
	if local {
		w.setNotice("Local build — updates are off.")
		w.repaint()
		return
	}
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
			w.setNotice("A new build is ready to install.")
		} else {
			w.setNotice("HandDrop is up to date.")
		}
		w.fetch()
		w.repaint()
	}()
}

// dismissUpdate closes the update card for this release. A later release
// version is a new prompt; the same version does not nag on every poll.
func (w *Window) dismissUpdate() {
	w.mu.Lock()
	if w.state.Update != nil {
		w.updateDismissed = w.state.Update.Version
	}
	w.updatePrompt = false
	w.mu.Unlock()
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
	w.repaint()
}

// pollUpdateProgress turns the server's byte counters into the bar in the
// modal. It stops as soon as the download is ready, failed, or the card is
// gone; there is no background polling afterwards.
func (w *Window) pollUpdateProgress() {
	w.mu.Lock()
	if w.updatePolling {
		w.mu.Unlock()
		return
	}
	w.updatePolling = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.updatePolling = false
		w.mu.Unlock()
	}()
	for {
		w.mu.Lock()
		active := w.updatePrompt && w.updateState.Stage != "ready" &&
			w.updateState.Stage != "failed" && w.updateState.Stage != "restarting"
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

// showToast puts one short message over the page and takes it away again on
// its own. The timer is keyed to this exact deadline, so a second toast that
// happens to share the same words is not cleared by the first one's clock.
func (w *Window) showToast(text string, ttl time.Duration) {
	until := time.Now().Add(ttl)
	w.mu.Lock()
	w.toast = text
	w.toastTill = until
	w.mu.Unlock()
	w.repaint()
	time.AfterFunc(ttl, func() {
		w.mu.Lock()
		if w.toastTill.Equal(until) {
			w.toast = ""
		}
		w.mu.Unlock()
		w.repaint()
	})
}

// TogglePause flips the transfer switch from the tray or the window. Both
// surfaces go through here, so the toast and the state agree.
func TogglePause() {
	w := current()
	if w == nil {
		return
	}
	paused := !w.snapshot().Paused
	w.toggle("paused", !paused, "")
	// toggle fetches, and the fetch republishes the authoritative pause and
	// drain to the tray; a failed POST therefore restores the real label.
	if paused {
		w.showToast(pausedToast, 3*time.Second)
	} else {
		w.showToast("Transfers resumed.", 2*time.Second)
	}
}

// markOnboarded records the first run without putting a notice over the page.
func (w *Window) markOnboarded() {
	_, _ = w.post("/api/settings", map[string]any{"onboarded": true})
}

func (w *Window) dismissToast() {
	w.mu.Lock()
	w.toast = ""
	w.mu.Unlock()
	w.repaint()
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

// saveName stores the PC name typed in Settings. The server validates it
// again, updates the session immediately and never advertises it over mDNS.
func (w *Window) saveName() {
	w.mu.Lock()
	input := w.nameInput
	w.mu.Unlock()
	cleaned, ok := config.CleanDeviceName(input)
	if !ok {
		w.mu.Lock()
		w.nameInvalid = true
		w.mu.Unlock()
		w.setError("Choose a PC name from 1 to 32 characters.")
		w.repaint()
		return
	}
	if _, err := w.post("/api/settings", map[string]any{"device_name": cleaned}); err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	w.mu.Lock()
	w.nameEditing = false
	w.nameInput = ""
	w.nameInvalid = false
	w.state.PC = cleaned
	w.notice = "PC name saved."
	w.noticeBad = false
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

// savePin stores the six digits typed into the Settings pane.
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
	if _, err := w.post("/api/settings", map[string]any{"pin": pin}); err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	w.mu.Lock()
	w.pin = ""
	w.pinEditing = false
	w.pinInvalid = false
	w.notice = "PIN saved. Phones that were remembered are unlinked."
	w.noticeBad = false
	w.mu.Unlock()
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
	noteOpen := w.pane == paneSend && w.noteOpen && !w.noteSending
	w.mu.Unlock()
	if recording {
		w.hotkeyKey(vk)
		return true
	}
	// Ctrl+V in the note field pastes the clipboard. The window has no child
	// edit control, so the paste shortcut is handled here by hand.
	if noteOpen && vk == 'V' && ctrlDown() {
		w.pasteNote()
		return true
	}
	return false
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
	w.setNotice(label + " shortcut is now " + spec + ".")
	w.fetch()
	w.repaint()
}

// modifierKeys reads the modifiers that are down right now.
// ctrlDown is the modifier check for the pane shortcuts, without asking for
// the other three keys.
func ctrlDown() bool {
	ctrl, _, _, _ := modifierKeys()
	return ctrl
}

// tabShortcut maps Ctrl+1..3 to the three panes. Keeping the mapping apart
// from the message loop makes the keys checkable without a keyboard.
func tabShortcut(vk uint32, ctrl bool) string {
	if !ctrl {
		return ""
	}
	switch vk {
	case '1':
		return "tab:send"
	case '2':
		return "tab:receive"
	case '3':
		return "tab:settings"
	}
	return ""
}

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
	return w.pickFolderIn(initial, 30*time.Second)
}

// pickFolderIn is pickFolder with an explicit budget. The native dialog stays
// open as long as the person browses, so a caller that can afford to wait for
// an answer says how long instead of inheriting the short default.
func (w *Window) pickFolderIn(initial string, timeout time.Duration) (folder string, cancelled bool, err error) {
	return w.pickFolderWith(map[string]any{"initial": initial}, timeout)
}

// pickFolderOnly opens the native folder browser without changing the default
// receive folder. Picking a folder for one phone must not move every phone.
func (w *Window) pickFolderOnly(initial string, timeout time.Duration) (folder string, cancelled bool, err error) {
	return w.pickFolderWith(map[string]any{"initial": initial, "save": false}, timeout)
}

func (w *Window) pickFolderWith(payload map[string]any, timeout time.Duration) (folder string, cancelled bool, err error) {
	reply, err := w.postTimeout("/api/folder", payload, timeout)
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

// choosePhoneFolder asks for the folder one linked phone saves into, then
// stores the choice. Cancel keeps the old folder and the default is untouched.
func (w *Window) choosePhoneFolder(deviceID string) {
	if deviceID == "" {
		return
	}
	current := w.snapshot()
	initial := current.PhoneFolders[deviceID]
	if initial == "" {
		initial = current.ReceiveFolder
	}
	w.setBusy("Choosing a folder…")
	folder, cancelled, err := w.pickFolderOnly(initial, 30*time.Second)
	w.mu.Lock()
	w.busy = ""
	w.mu.Unlock()
	if err != nil {
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	if cancelled {
		w.repaint()
		return
	}
	w.savePhoneFolder(deviceID, folder)
}

// savePhoneFolder stores one phone's own folder, or clears it when folder is
// empty so the phone saves to the same folder as this PC again.
func (w *Window) savePhoneFolder(deviceID, folder string) {
	w.notice = ""
	if _, err := w.post("/api/settings", map[string]any{"phone_id": deviceID, "phone_folder": folder}); err != nil {
		w.setNotice(err.Error())
	} else if folder != "" {
		w.setNotice("Saving to " + folder)
	}
	w.fetch()
	w.repaint()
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
		w.setNotice(err.Error())
		w.repaint()
		return
	}
	if cancelled {
		w.repaint()
		return
	}
	w.setNotice("Saving to " + folder)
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
	folder, _ := reply["folder"].(string)
	zip, _ := reply["zip"].(bool)
	w.mu.Lock()
	w.receive = &request{id: id, expires: time.Now().Add(5 * time.Minute), folder: folder, zip: zip}
	w.recvQR = nil
	w.recvID = ""
	w.notice = ""
	w.mu.Unlock()
	w.fetch()
	w.repaint()
}

// chooseReceiveFolder opens the native folder picker for the destination card.
// The work runs off the window thread: the dialog is modal to the app by
// design, but the window keeps painting, so browsing for a folder never looks
// like a frozen app.
func (w *Window) chooseReceiveFolder() {
	w.mu.Lock()
	request := w.receive
	if request == nil || request.choosing {
		w.mu.Unlock()
		return
	}
	start := request.chosen
	if start == "" {
		start = receiveStartFolder(request, w.state)
	}
	request.choosing = true
	w.mu.Unlock()
	w.repaint()

	go func() {
		folder, cancelled, err := w.pickFolderIn(start, 15*time.Minute)
		w.mu.Lock()
		if w.receive != nil {
			w.receive.choosing = false
			if err == nil && !cancelled && folder != "" {
				w.receive.chosen = folder
			}
		}
		w.mu.Unlock()
		if err != nil {
			w.setError(err.Error())
		}
		w.repaint()
	}()
}

// confirmReceive copies the staged batch into the folder the card shows. A
// large batch can take a while on a slow or network folder, so the request
// runs off the window thread and the footer keeps saying the save is working.
func (w *Window) confirmReceive() {
	w.mu.Lock()
	request := w.receive
	if request == nil || len(request.files) == 0 {
		w.mu.Unlock()
		return
	}
	folder := request.chosen
	if folder == "" {
		folder = receiveStartFolder(request, w.state)
	}
	id, zip := request.id, request.zip
	w.busy = "Saving…"
	w.mu.Unlock()
	w.repaint()

	go func() {
		_, err := w.postTimeout("/api/receive/"+id+"/save", map[string]any{"folder": folder, "zip": zip}, 10*time.Minute)
		w.mu.Lock()
		w.busy = ""
		if err == nil {
			w.receive = nil
			w.recvQR = nil
			w.recvID = ""
			w.noticeBad = false
			w.notice = "Saved to your PC."
			if trail := folderTrail(folder, homeFolder()); trail != "" {
				w.notice = "Saved to " + trail + "."
			}
		} else {
			w.notice = err.Error()
			w.noticeBad = true
		}
		w.mu.Unlock()
		w.fetch()
		w.repaint()
	}()
}

// discardReceive drops the staged batch. The code is spent either way; this
// only decides whether the bytes ever reach the PC's folders.
func (w *Window) discardReceive() {
	w.mu.Lock()
	request := w.receive
	if request == nil {
		w.mu.Unlock()
		return
	}
	id := request.id
	w.busy = "Discarding…"
	w.mu.Unlock()
	w.repaint()

	go func() {
		w.delete("/api/receive/" + id)
		w.mu.Lock()
		w.busy = ""
		if w.receive != nil && w.receive.id == id {
			w.receive = nil
			w.recvQR = nil
			w.recvID = ""
			w.noticeBad = false
			w.notice = "Those files were discarded."
		}
		w.mu.Unlock()
		w.fetch()
		w.repaint()
	}()
}

// chooseFiles opens the Windows file dialog and sends what is chosen as one
// drop, the same thing the browser drop zone does.
func (w *Window) chooseFiles() {
	paths, err := pickFiles()
	if err != nil || len(paths) == 0 {
		w.mu.Lock()
		w.beamTargets = nil
		w.mu.Unlock()
		return
	}
	items := expandItems(paths)
	if len(items) == 0 {
		w.mu.Lock()
		w.beamTargets = nil
		w.mu.Unlock()
		return
	}
	w.deliver(items)
}

// deliver makes one drop out of the given files, whether they came from the
// dialog or from Explorer by drag and drop. If a nearby PC was clicked first,
// the new drop goes straight to that PC.
func (w *Window) deliver(items []dropItem) {
	w.mu.Lock()
	targets := w.beamTargets
	w.beamTargets = nil
	if len(targets) > 0 {
		// A batch addressed to PCs stays on the PC page, where its progress
		// and the nearby list live; a plain batch opens the phone page.
		w.pane = panePC
	} else {
		w.pane = paneSend
	}
	w.mu.Unlock()

	w.setBusy(fmt.Sprintf("Sending %d %s…", len(items), plural(len(items), "file", "files")))
	id, err := w.upload(items)
	w.mu.Lock()
	w.busy = ""
	if err != nil {
		w.notice = err.Error()
	} else {
		w.send = &drop{
			id:      id,
			expires: time.Now().Add(5 * time.Minute),
			count:   len(items),
		}
		w.qrFor = ""
		w.notice = ""
	}
	w.mu.Unlock()
	if err == nil && len(targets) > 0 {
		w.sendBeamToPeers(id, targets)
	}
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
	// The dialog opens on Any file: a drop is a hand-off of whatever the person
	// chose, and a filter that starts on photos would hide every document.
	filter := strings.Join([]string{
		"Any file", "*.*",
		"Photos and videos", "*.jpg;*.jpeg;*.png;*.gif;*.webp;*.heic;*.heif;*.avif;*.mp4;*.mov;*.webm",
		"Documents", "*.pdf;*.doc;*.docx;*.xls;*.xlsx;*.ppt;*.pptx;*.txt;*.csv;*.md;*.rtf;*.odt;*.ods;*.odp",
		"Archives", "*.zip;*.rar;*.7z;*.tar;*.gz",
	}, "\x00") + "\x00\x00"

	buffer := make([]uint16, 64*1024)
	filterPtr, _ := syscall.UTF16PtrFromString(filter)
	title, _ := syscall.UTF16PtrFromString("Choose files to send")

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
