//go:build windows

package appui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

func frameHotspotIDs(frame *renderedFrame) map[string]bool {
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	return ids
}

func frameText(frame *renderedFrame) string {
	return fmt.Sprint(frame.audit.texts)
}

// TestTutorialForFollowsTheBatch is the heart of the guide: two videos and a
// photo get the photo and video steps, documents get the file step, and an
// unknown batch falls back to the plain save step instead of inventing a kind.
func TestTutorialForFollowsTheBatch(t *testing.T) {
	titles := func(content tutorialContent) []string {
		out := make([]string, 0, len(content.steps))
		for _, step := range content.steps {
			out = append(out, step.title)
		}
		return out
	}
	has := func(list []string, want string) bool {
		for _, item := range list {
			if item == want {
				return true
			}
		}
		return false
	}

	mixed := tutorialFor("send", dropSummary{Photos: 1, Videos: 2})
	got := titles(mixed)
	for _, want := range []string{
		"Scan the code with your phone camera.",
		"Save each photo to your gallery.",
		"Check the videos you want to keep.",
		"Tap Finish when you are done.",
	} {
		if !has(got, want) {
			t.Fatalf("mixed batch is missing %q: %v", want, got)
		}
	}
	if has(got, "Save each file where it belongs.") {
		t.Fatalf("mixed batch offered the document step: %v", got)
	}
	if len(mixed.steps) != 4 {
		t.Fatalf("mixed batch has %d steps, want 4", len(mixed.steps))
	}
	if mixed.note != "1 photo · 2 videos" {
		t.Fatalf("mixed batch note = %q", mixed.note)
	}

	docs := tutorialFor("send", dropSummary{Documents: 2, Archives: 1})
	if got := titles(docs); !has(got, "Save each file where it belongs.") || has(got, "Save each photo to your gallery.") {
		t.Fatalf("document batch steps = %v", got)
	}
	if len(docs.steps) != 3 {
		t.Fatalf("document batch has %d steps, want 3", len(docs.steps))
	}

	unknown := tutorialFor("send", dropSummary{})
	if got := titles(unknown); !has(got, "Tap Save for each file.") || len(got) != 3 {
		t.Fatalf("empty summary steps = %v", got)
	}
	if unknown.note != "" {
		t.Fatalf("empty summary note = %q", unknown.note)
	}

	receive := tutorialFor("receive", dropSummary{})
	if receive.title != "Sending files from your phone" || len(receive.steps) != 4 {
		t.Fatalf("receive guide = %q with %d steps", receive.title, len(receive.steps))
	}
	if got := titles(receive); !has(got, "Pick the files to send.") || !has(got, "Tap Save on this PC.") {
		t.Fatalf("receive steps = %v", got)
	}
}

// TestHomeCardsOpenTheRightPane proves the cards exist on the first frame and
// route straight to their flow, and that a tab can always come back Home.
func TestHomeCardsOpenTheRightPane(t *testing.T) {
	w := proofWindow(paneHome, false)
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := frameHotspotIDs(frame)
	for _, want := range []string{"tab:home", "tab:settings",
		"home:phone", "home:pc", "home:link", "home:direct", "home:receive"} {
		if !ids[want] {
			t.Fatalf("the Home frame has no %q hotspot", want)
		}
	}
	for _, gone := range []string{"tab:send", "tab:receive"} {
		if ids[gone] {
			t.Fatalf("the top bar still shows %q", gone)
		}
	}
	text := frameText(frame)
	for _, want := range []string{"What do you want to do?", "Send to your phone", "To another PC",
		"PC on another Wi-Fi", "Phone on another Wi-Fi", "Receive from your phone"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the Home frame never drew %q", want)
		}
	}

	w.run("tab:home")
	if w.pane != paneHome {
		t.Fatalf("Home tab landed on %v", w.pane)
	}
	w.run("tab:settings")
	if w.pane != paneSettings {
		t.Fatalf("Settings tab landed on %v", w.pane)
	}

	// Every card lands on its own page, with the right door open.
	phone := proofWindow(paneHome, false)
	phone.run("home:phone")
	if phone.pane != paneSend {
		t.Fatalf("phone card landed on %v", phone.pane)
	}
	pc := proofWindow(paneHome, false)
	pc.run("home:pc")
	if pc.pane != panePC || pc.beamLink {
		t.Fatalf("PC card landed on %v (link modal %v)", pc.pane, pc.beamLink)
	}
	link := proofWindow(paneHome, false)
	link.run("home:link")
	if link.pane != panePC || !link.beamLink {
		t.Fatalf("another-Wi-Fi PC card landed on %v (link modal %v)", link.pane, link.beamLink)
	}
	direct := proofWindow(paneHome, false)
	direct.run("home:direct")
	if direct.pane != paneDirect {
		t.Fatalf("another-Wi-Fi phone card landed on %v", direct.pane)
	}
	direct.run("tab:home")
	direct.run("home:phone")
	if direct.pane != paneSend {
		t.Fatalf("phone card after a detour landed on %v", direct.pane)
	}

	// With a code already open, the Receive card continues it instead of
	// creating another one, so no network is needed to check the route.
	receive := proofWindow(paneHome, false)
	receive.receive = &request{id: "req1"}
	receive.run("home:receive")
	if receive.pane != paneReceive {
		t.Fatalf("Receive card landed on %v", receive.pane)
	}

	send := proofWindow(paneHome, false)
	send.send = &drop{id: "drop1"}
	send.run("home:phone")
	if send.pane != paneSend {
		t.Fatalf("Phone card landed on %v", send.pane)
	}
}

// TestTutorialPromptIsOptionalPerCode walks the whole promise: the row sits
// under the QR, the guide knows the batch, answering it removes the row, and
// a new code offers the guide again.
func TestTutorialPromptIsOptionalPerCode(t *testing.T) {
	w := proofWindow(paneSend, true)
	w.send.summary = dropSummary{Photos: 2, Videos: 1}
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := frameHotspotIDs(frame)
	if !ids["tutorial:show"] || !ids["tutorial:not-now"] {
		t.Fatalf("the QR card has no tutorial row: %v", ids)
	}

	w.run("tutorial:show")
	if !w.tutorialOpen || w.tutorialDoneSend != "drop1" {
		t.Fatalf("Show tutorial did not open: open=%v done=%q", w.tutorialOpen, w.tutorialDoneSend)
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	text := frameText(frame)
	for _, want := range []string{
		"Saving files on your phone",
		"2 photos · 1 video",
		"Save each photo to your gallery.",
		"Check the videos you want to keep.",
		"Tap Finish when you are done.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the guide never drew %q", want)
		}
	}
	if strings.Contains(text, "Save each file where it belongs.") {
		t.Fatal("the guide showed the document step for a photo and video batch")
	}
	if ids := frameHotspotIDs(frame); ids["tutorial:show"] || ids["tutorial:not-now"] || !ids["tutorial:close"] {
		t.Fatalf("the open guide hotspots are wrong: %v", ids)
	}

	w.run("tutorial:close")
	if w.tutorialOpen {
		t.Fatal("Done did not close the guide")
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); ids["tutorial:show"] || ids["tutorial:not-now"] || w.tutorialOpen {
		t.Fatalf("the prompt came back after the guide closed: %v", ids)
	}

	// A fresh code is a fresh offer.
	w.send = &drop{id: "drop2", count: 1, expires: clock().Add(4 * time.Minute), summary: dropSummary{Photos: 1}}
	frame = proofFrame(t, w, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); !ids["tutorial:show"] || !ids["tutorial:not-now"] {
		t.Fatalf("a new code did not offer the guide: %v", ids)
	}
	w.run("tutorial:not-now")
	if w.tutorialOpen || w.tutorialDoneSend != "drop2" {
		t.Fatalf("Not now left the wrong state: open=%v done=%q", w.tutorialOpen, w.tutorialDoneSend)
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); ids["tutorial:show"] || ids["tutorial:not-now"] {
		t.Fatalf("Not now did not hide the row: %v", ids)
	}
}

// TestReceiveTutorialExplainsThePhoneSide checks the guide behind the Receive
// code: before the scan the PC cannot know the files, so the steps teach the
// phone side and the Save on the PC instead.
func TestReceiveTutorialExplainsThePhoneSide(t *testing.T) {
	w := proofWindow(paneReceive, false)
	w.recvQR = proofQR()
	w.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := frameHotspotIDs(frame)
	if !ids["tutorial:show"] || !ids["tutorial:not-now"] {
		t.Fatalf("the Receive code card has no tutorial row: %v", ids)
	}
	w.run("tutorial:show")
	if !w.tutorialOpen || w.tutorialKind != "receive" || w.tutorialDoneReceive != "req1" {
		t.Fatalf("receive guide state is wrong: open=%v kind=%q done=%q", w.tutorialOpen, w.tutorialKind, w.tutorialDoneReceive)
	}
	frame = proofFrame(t, w, 1000, 680, 1)
	text := frameText(frame)
	for _, want := range []string{
		"Sending files from your phone",
		"Pick the files to send.",
		"Tap Send and keep the page open.",
		"Tap Save on this PC.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the receive guide never drew %q", want)
		}
	}
}

// TestHomeShowsOpenCodeOnItsCard turns the card copy into a continue prompt
// whenever a live code already exists, in both directions.
func TestHomeShowsOpenCodeOnItsCard(t *testing.T) {
	fresh := frameText(proofFrame(t, proofWindow(paneHome, false), 1000, 680, 1))
	if !strings.Contains(fresh, "Same Wi-Fi. Choose files, then show the code.") ||
		strings.Contains(fresh, "Continue where you left off.") {
		t.Fatal("an empty Home should keep the plain card description")
	}

	withSend := proofWindow(paneHome, false)
	withSend.send = &drop{id: "drop1"}
	text := frameText(proofFrame(t, withSend, 1000, 680, 1))
	if !strings.Contains(text, "Code ready. Continue where you left off.") ||
		strings.Contains(text, "Same Wi-Fi. Choose files, then show the code.") {
		t.Fatalf("the phone card did not switch to the continue prompt: %s", text)
	}

	waiting := proofWindow(paneHome, false)
	waiting.receive = &request{id: "req1"}
	text = frameText(proofFrame(t, waiting, 1000, 680, 1))
	if !strings.Contains(text, "Code ready. Continue where you left off.") ||
		strings.Contains(text, "Same Wi-Fi. Show a code, then pick files on the phone.") {
		t.Fatalf("the receive card did not switch to the continue prompt: %s", text)
	}

	arrived := proofWindow(paneHome, false)
	arrived.receive = &request{id: "req1", files: []receiveFile{{Name: "IMG_1.jpg"}}}
	text = frameText(proofFrame(t, arrived, 1000, 680, 1))
	if !strings.Contains(text, "Files are waiting. Continue where you left off.") {
		t.Fatalf("received files kept the code-ready copy instead of the waiting copy: %s", text)
	}
}

// TestHomeKeyboardFocus checks the keyboard path across the cards: Tab and the
// arrows move a visible focus, Enter and Space open the focused card, and
// Escape drops the focus without leaving Home.
func TestHomeKeyboardFocus(t *testing.T) {
	w := proofWindow(paneHome, false)
	if w.homeKeyWith(vkTab, false) != true || w.homeFocus != 1 {
		t.Fatalf("Tab did not focus the first card: %d", w.homeFocus)
	}
	if w.homeKeyWith(vkRight, false) != true || w.homeFocus != 2 {
		t.Fatalf("Right did not move to the second card: %d", w.homeFocus)
	}
	w.homeKeyWith(vkLeft, false)
	if w.homeFocus != 1 {
		t.Fatalf("Left did not move back to the first card: %d", w.homeFocus)
	}
	w.homeKeyWith(vkUp, false)
	if w.homeFocus != 5 {
		t.Fatalf("Up did not wrap to the last card: %d", w.homeFocus)
	}
	w.homeKeyWith(vkTab, true)
	if w.homeFocus != 4 {
		t.Fatalf("Shift+Tab did not move back: %d", w.homeFocus)
	}
	w.homeKeyWith(vkEscape, false)
	if w.homeFocus != 0 {
		t.Fatalf("Escape left a focus ring behind: %d", w.homeFocus)
	}

	// Enter opens the focused card. A live drop means the Send card switches
	// panes without opening a file picker, so no shell is needed.
	send := proofWindow(paneHome, false)
	send.send = &drop{id: "drop1"}
	send.homeKeyWith(vkTab, false)
	frame := proofFrame(t, send, 1000, 680, 1)
	if len(frame.audit.hotspots) == 0 {
		t.Fatal("the focus frame recorded no hotspots")
	}
	if !send.homeKeyWith(vkReturn, false) || send.pane != paneSend {
		t.Fatalf("Enter on the phone card landed on %v", send.pane)
	}
	if send.homeFocus != 0 {
		t.Fatalf("leaving Home kept the focus slot: %d", send.homeFocus)
	}

	receive := proofWindow(paneHome, false)
	receive.receive = &request{id: "req1"}
	receive.homeKeyWith(vkLeft, false)
	if !receive.homeKeyWith(vkSpace, false) || receive.pane != paneReceive {
		t.Fatalf("Space on the receive card landed on %v", receive.pane)
	}

	settings := proofWindow(paneSettings, true)
	if settings.homeKeyWith(vkTab, false) {
		t.Fatal("the Home keys fired while another pane was open")
	}
}

// TestTutorialHelpReopensTheGuide proves the ? in the tab strip: hidden while
// the card row is still offered, shown after either answer, and able to bring
// the guide back for the rest of that code in both directions.
func TestTutorialHelpReopensTheGuide(t *testing.T) {
	send := proofWindow(paneSend, true)
	frame := proofFrame(t, send, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); ids["tutorial:help"] {
		t.Fatal("the ? help button showed while the tutorial row was still on the card")
	}
	send.run("tutorial:not-now")
	frame = proofFrame(t, send, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); !ids["tutorial:help"] {
		t.Fatalf("Not now left no way back to the guide: %v", ids)
	}
	send.run("tutorial:help")
	if !send.tutorialOpen || send.tutorialKind != "send" {
		t.Fatalf("the ? did not reopen the Send guide: open=%v kind=%q", send.tutorialOpen, send.tutorialKind)
	}
	send.run("tutorial:close")
	frame = proofFrame(t, send, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); !ids["tutorial:help"] {
		t.Fatalf("closing the guide removed the ? instead of keeping it: %v", ids)
	}

	recv := proofWindow(paneReceive, false)
	recv.recvQR = proofQR()
	recv.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
	recv.run("tutorial:not-now")
	frame = proofFrame(t, recv, 1000, 680, 1)
	if ids := frameHotspotIDs(frame); !ids["tutorial:help"] {
		t.Fatalf("the Receive card left no ? after Not now: %v", ids)
	}
	recv.run("tutorial:help")
	if !recv.tutorialOpen || recv.tutorialKind != "receive" {
		t.Fatalf("the ? did not reopen the Receive guide: open=%v kind=%q", recv.tutorialOpen, recv.tutorialKind)
	}
}

// assertTextFits is the text half of the frame contract: every string stays
// inside the window and inside its box unless it is explicitly wrapped or
// ellipsised. Modal cards use it when the pane underneath still records its
// own buttons, which the modal already blocks.
func assertTextFits(t *testing.T, name string, frame *renderedFrame) {
	t.Helper()
	for _, draw := range frame.audit.texts {
		box := draw.pixels
		if box.left < 0 || box.top < 0 || box.right > frame.width || box.bottom > frame.height {
			t.Fatalf("%s: %q is drawn outside the window at %v", name, draw.text, box)
		}
		if room := box.bottom - box.top; draw.height > room+1 {
			t.Fatalf("%s: %q is %dpx tall in a %dpx box", name, draw.text, draw.height, room)
		}
		if strings.ContainsRune(draw.text, '\n') || draw.ellipsis || draw.wraps {
			continue
		}
		if room := box.right - box.left; draw.width > room+1 {
			t.Fatalf("%s: %q is %dpx wide in a %dpx box", name, draw.text, draw.width, room)
		}
	}
}

// assertFrameFits is the same text and hotspot contract the scale proofs use,
// shared here so the guide is measured at the same bar as the panes.
func assertFrameFits(t *testing.T, name string, w *Window, frame *renderedFrame, zoom float64) {
	t.Helper()
	assertTextFits(t, name, frame)
	spots := frame.audit.hotspots
	for i := range spots {
		box := spots[i].box
		if box.left < 0 || box.top < 0 || devicePixels(box.right, zoom) > frame.width ||
			devicePixels(box.bottom, zoom) > frame.height {
			t.Fatalf("%s: hotspot %q is outside the window at %v", name, spots[i].id, box)
		}
		for j := i + 1; j < len(spots); j++ {
			if spots[i].id != spots[j].id && overlap(box, spots[j].box) {
				t.Fatalf("%s: hotspots %q and %q overlap", name, spots[i].id, spots[j].id)
			}
		}
		centreX := box.left + (box.right-box.left)/2
		centreY := box.top + (box.bottom-box.top)/2
		deviceX := devicePixels(centreX, zoom)
		deviceY := devicePixels(centreY, zoom)
		if got := w.hotspotAt(deviceX, deviceY); got != spots[i].id {
			t.Fatalf("%s: click at %d,%d hits %q, the frame drew %q there",
				name, deviceX, deviceY, got, spots[i].id)
		}
	}
}

// TestHomeAndTutorialFitInEveryLanguage renders the Home cards and both
// guides in every catalogue at the smallest window: a longer translation must
// wrap inside its box instead of spilling or pushing a control out.
func TestHomeAndTutorialFitInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	codes := []string{"en"}
	for code := range uiCatalogs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		setUILanguage(code)
		home := proofWindow(paneHome, false)
		frame := proofFrame(t, home, 820, 660, 1)
		assertFrameFits(t, code+"/home", home, frame, 1)

		// A local build swaps the update link for a warning sentence; every
		// translation of it has to stay inside the footer at the minimum size.
		local := proofWindow(paneSettings, true)
		local.state.LocalBuild = true
		frame = proofFrame(t, local, 820, 660, 1)
		assertFrameFits(t, code+"/settings-local", local, frame, 1)

		send := proofWindow(paneSend, true)
		send.send.summary = dropSummary{Photos: 1, Videos: 2, Documents: 1}
		send.tutorialDoneSend = "drop1"
		send.tutorialKind, send.tutorialID, send.tutorialOpen = "send", "drop1", true
		frame = proofFrame(t, send, 820, 660, 1)
		assertFrameFits(t, code+"/tutorial-send", send, frame, 1)

		recv := proofWindow(paneReceive, false)
		recv.recvQR = proofQR()
		recv.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
		recv.tutorialDoneReceive = "req1"
		recv.tutorialKind, recv.tutorialID, recv.tutorialOpen = "receive", "req1", true
		frame = proofFrame(t, recv, 820, 660, 1)
		assertFrameFits(t, code+"/tutorial-receive", recv, frame, 1)

		// After either answer the tab strip carries the ? help button; the
		// meta line beside it has to keep its room at the minimum width.
		sendDone := proofWindow(paneSend, true)
		sendDone.send.summary = dropSummary{Photos: 1, Videos: 2, Documents: 1}
		sendDone.tutorialDoneSend = "drop1"
		frame = proofFrame(t, sendDone, 820, 660, 1)
		assertFrameFits(t, code+"/send-help", sendDone, frame, 1)

		recvDone := proofWindow(paneReceive, false)
		recvDone.recvQR = proofQR()
		recvDone.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
		recvDone.tutorialDoneReceive = "req1"
		frame = proofFrame(t, recvDone, 820, 660, 1)
		assertFrameFits(t, code+"/receive-help", recvDone, frame, 1)

		if t.Failed() {
			return
		}
	}

	// The dialogs also have to survive a HiDPI frame, not only 100%.
	setUILanguage("en")
	send := proofWindow(paneSend, true)
	send.send.summary = dropSummary{Photos: 1, Videos: 2, Documents: 1}
	send.tutorialDoneSend = "drop1"
	send.tutorialKind, send.tutorialID, send.tutorialOpen = "send", "drop1", true
	frame := proofFrame(t, send, 2000, 1360, 2)
	assertFrameFits(t, "tutorial-send/2x", send, frame, 2)
}

// TestEveryPaneFitsInEveryLanguage renders every main pane and the PC-to-PC
// cards in every catalogue at the smallest window: a longer translation must
// never clip a label, a button or a value. Modal cards that sit over a pane
// check their own text only, because the pane underneath still records the
// buttons the modal blocks.
func TestEveryPaneFitsInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	codes := []string{"en"}
	for code := range uiCatalogs {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	type paneCase struct {
		name      string
		build     func() *Window
		textsOnly bool
	}
	cases := []paneCase{
		{"home", func() *Window { return proofWindow(paneHome, false) }, false},
		{"home-open", func() *Window {
			w := proofWindow(paneHome, false)
			w.send = &drop{id: "drop1"}
			w.receive = &request{id: "req1"}
			return w
		}, false},
		{"send-empty", func() *Window { return proofWindow(paneSend, false) }, false},
		{"send-drop", func() *Window { return proofWindow(paneSend, true) }, false},
		{"send-history", func() *Window {
			w := proofWindow(paneSend, true)
			w.send = nil
			return w
		}, false},
		{"receive-empty", func() *Window { return proofWindow(paneReceive, false) }, false},
		{"receive-wait", func() *Window {
			w := proofWindow(paneReceive, false)
			w.recvQR = proofQR()
			w.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
			return w
		}, false},
		{"receive-save", func() *Window { return proofWindow(paneReceive, true) }, false},
		{"beam-send", func() *Window { return beamProofWindow(paneSend, false) }, false},
		{"beam-link", func() *Window { return beamLinkProofWindow("ready") }, false},
		{"beam-offer", func() *Window { return beamProofWindow(paneReceive, false) }, false},
		{"pc-empty", func() *Window { return proofWindow(panePC, false) }, false},
		{"pc-peers", func() *Window { return beamProofWindow(panePC, false) }, false},
		{"pc-jobs", func() *Window {
			w := beamProofWindow(panePC, false)
			w.state.Beam.Outbound = []outboundBeam{
				{ID: "job1", DropID: "drop1", PeerID: "pc-ana", PeerName: "ANA-PC", State: "done", Sent: 48200000, Total: 48200000},
				{ID: "job2", DropID: "drop2", PeerID: "pc-office", PeerName: "Office Desktop", State: "sending", Sent: 16000000, Total: 48200000},
				{ID: "job3", DropID: "drop3", PeerID: "pc-ana", PeerName: "ANA-PC", State: "waiting"},
			}
			return w
		}, false},
		{"direct-off", func() *Window { return proofWindow(paneDirect, false) }, false},
		{"direct-on", func() *Window {
			w := proofWindow(paneDirect, false)
			w.state.Hotspot = hotspotStatus{Available: true, State: "on", SSID: "HandDrop-ABCDEF", Password: "JuniperLake482",
				Address: "192.168.137.1", Owned: true, Clients: 1}
			w.hotspotQR = proofQR()
			w.recvQR = proofQR()
			w.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
			return w
		}, false},
		{"direct-on-send", func() *Window {
			w := proofWindow(paneDirect, false)
			w.state.Hotspot = hotspotStatus{Available: true, State: "on", SSID: "HandDrop-ABCDEF", Password: "JuniperLake482",
				Address: "192.168.137.1", Owned: true}
			w.hotspotQR = proofQR()
			w.send = &drop{id: "drop1", count: 1, expires: clock().Add(4 * time.Minute)}
			w.qr = proofQR()
			return w
		}, false},
		{"settings", func() *Window { return proofWindow(paneSettings, true) }, false},
		{"settings-name", func() *Window {
			w := proofWindow(paneSettings, true)
			w.nameEditing = true
			w.nameInput = "Sala de Estar"
			return w
		}, false},
		{"settings-name-invalid", func() *Window {
			w := proofWindow(paneSettings, true)
			w.nameEditing = true
			w.nameInvalid = true
			return w
		}, false},
		{"settings-pin", func() *Window {
			w := proofWindow(paneSettings, true)
			w.pinEditing = true
			w.pin = "12"
			return w
		}, true},
		{"settings-pin-saved-off", func() *Window {
			// Security off with a saved PIN adds the warning line above Access
			// PIN, the tallest the left column gets.
			w := proofWindow(paneSettings, true)
			w.state.SecurityMode = false
			return w
		}, false},
		{"beam-picker", func() *Window { return beamPickerProofWindow() }, true},
	}

	for _, code := range codes {
		for _, item := range cases {
			item := item
			t.Run(code+"/"+item.name, func(t *testing.T) {
				setUILanguage(code)
				w := item.build()
				frame := proofFrame(t, w, 820, 660, 1)
				if item.textsOnly {
					assertTextFits(t, item.name, frame)
					return
				}
				assertFrameFits(t, item.name, w, frame, 1)
			})
		}
	}
}

// The Settings name editor takes printable characters up to 32, refuses an
// empty name in place, cancels without saving, and posts the trimmed name to
// the settings endpoint when it saves.
func TestSettingsNameEditorTypesValidatesAndSaves(t *testing.T) {
	w := proofWindow(paneSettings, true)
	w.run("settings:name-edit")
	if !w.nameEditing || w.nameInput != "STUDIO" {
		t.Fatalf("Change did not open the name field with the current name: editing=%v input=%q", w.nameEditing, w.nameInput)
	}
	for _, r := range " Casa" {
		w.typed(r)
	}
	if w.nameInput != "STUDIO Casa" {
		t.Fatalf("typing produced %q", w.nameInput)
	}
	w.typed(0)
	if w.nameInput != "STUDIO Cas" {
		t.Fatalf("Backspace produced %q", w.nameInput)
	}
	w.typed('\t')
	w.typed('\n')
	if w.nameInput != "STUDIO Cas" {
		t.Fatalf("control keys leaked into the name: %q", w.nameInput)
	}
	w.nameInput = strings.Repeat("a", 32)
	w.typed('b')
	if len([]rune(w.nameInput)) != 32 {
		t.Fatalf("the name field accepted %d characters", len([]rune(w.nameInput)))
	}

	w.nameInput = "   "
	w.run("settings:name-save")
	if !w.nameInvalid || !w.nameEditing || !strings.Contains(w.notice, "1 to 32") {
		t.Fatalf("an empty name was not refused in place: invalid=%v editing=%v notice=%q", w.nameInvalid, w.nameEditing, w.notice)
	}

	w.run("settings:name-cancel")
	if w.nameEditing || w.nameInput != "" || w.nameInvalid {
		t.Fatalf("Cancel left editor state behind: editing=%v input=%q invalid=%v", w.nameEditing, w.nameInput, w.nameInvalid)
	}

	posted := ""
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/settings":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			posted, _ = body["device_name"].(string)
			fmt.Fprint(rw, `{"ok":true,"pc":"Sala Nova","device_name":"Sala Nova"}`)
		case "/api/state":
			fmt.Fprint(rw, `{"pc":"Sala Nova"}`)
		default:
			fmt.Fprint(rw, `{}`)
		}
	}))
	defer srv.Close()

	saved := proofWindow(paneSettings, true)
	saved.base = srv.URL
	saved.fast = srv.Client()
	saved.run("settings:name-edit")
	saved.nameInput = "  Sala Nova  "
	saved.run("settings:name-save")
	if posted != "Sala Nova" {
		t.Fatalf("settings endpoint received device_name %q", posted)
	}
	if saved.nameEditing || saved.nameInvalid || saved.notice != "PC name saved." {
		t.Fatalf("saving left the editor wrong: editing=%v invalid=%v notice=%q", saved.nameEditing, saved.nameInvalid, saved.notice)
	}
	if saved.state.PC != "Sala Nova" {
		t.Fatalf("saved PC name in state = %q", saved.state.PC)
	}

	// Switching tabs cancels the half-typed name instead of carrying it.
	saved.run("settings:name-edit")
	saved.typed('!')
	saved.run("tab:home")
	if saved.nameEditing || saved.nameInput != "" {
		t.Fatalf("switching tabs kept the name editor: editing=%v input=%q", saved.nameEditing, saved.nameInput)
	}
}
