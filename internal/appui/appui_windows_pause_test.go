//go:build windows

package appui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

func TestConnectionStatusDrainingCarriesRealProgress(t *testing.T) {
	live := connectionView{label: "HANDING OFF", detail: "50% transferred to your phone.", live: true}
	pause := derivePause(true, &drop{
		scanned: true, claims: 1, count: 3, sent: 50, total: 100,
	}, nil)
	if !pause.draining || pause.percent != 50 || pause.progress != "50% transferred" {
		t.Fatalf("derived pause = %#v", pause)
	}

	view, hint := connectionStatus(live, "1 OF 3 SAVED", pause)
	if view.label != pausedFinishing || view.detail != "Finishing the current hand-off · 50% transferred." || !view.paused || view.live {
		t.Fatalf("draining strip = %#v", view)
	}
	if hint != pausedFinishingHint {
		t.Fatalf("draining hint = %q", hint)
	}

	// The same hand-off at the same byte count is the same frame; a later byte
	// count moves the percentage. Nothing is interpolated by the UI.
	same, _ := connectionStatus(live, "", derivePause(true, &drop{
		scanned: true, claims: 1, count: 3, sent: 50, total: 100,
	}, nil))
	if same != view {
		t.Fatalf("an unchanged hand-off moved: %#v", same)
	}
	later, _ := connectionStatus(live, "", derivePause(true, &drop{
		scanned: true, claims: 1, count: 3, sent: 80, total: 100,
	}, nil))
	if later.detail == view.detail || !strings.Contains(later.detail, "80%") {
		t.Fatalf("later progress did not move: %#v", later)
	}

	drained := derivePause(true, &drop{scanned: true, done: true, claims: 3, count: 3, sent: 100, total: 100}, nil)
	if drained.draining {
		t.Fatalf("a finished hand-off is still draining: %#v", drained)
	}
	plain, plainHint := connectionStatus(later, "100% transferred", drained)
	if plain.label != pausedLabel || plain.detail != pausedDetail || plainHint != pausedHint {
		t.Fatalf("drained strip = %#v / %q", plain, plainHint)
	}
}

func TestPausedSendFrameShowsFinishingThenPlainPause(t *testing.T) {
	w := proofWindow(paneSend, true)
	w.send.claims = 1
	w.send.sent, w.send.total = 50, 100
	w.send.connection = connectionInfo{Phase: "handoff", Transport: "local"}
	w.state.Paused = true

	frame := proofFrame(t, w, 1280, 900, 1)
	if frame.audit.flags["connection-paused"] != 1 {
		t.Fatal("the draining pill did not switch to its pause glyph")
	}
	texts := settingsTextSet(frame)
	for _, want := range []string{
		pausedFinishing,
		"Finishing the current hand-off · 50% transferred.",
		pausedFinishingHint,
		"Paused · finishing hand-off · 50%",
	} {
		if !texts[want] {
			t.Fatalf("draining Send pane never drew %q", want)
		}
	}
	for _, forbidden := range []string{pausedLabel, pausedDetail, pausedHint, pausedTab, "1 OF 3 SAVED", "50% transferred to your phone."} {
		if texts[forbidden] {
			t.Fatalf("draining Send pane drew %q", forbidden)
		}
	}

	// Bytes moved: the visible percentage follows the server, not a timer.
	w.send.sent = 80
	later := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !later["Paused · finishing hand-off · 80%"] || !later["Finishing the current hand-off · 80% transferred."] {
		t.Fatalf("advanced progress is missing: %v", later)
	}
	if later["Paused · finishing hand-off · 50%"] {
		t.Fatal("the old percentage survived the advance")
	}

	// Resuming mid-drain returns the normal strip with the current number,
	// not the one from the pause and not nothing.
	w.state.Paused = false
	resumed := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if resumed[pausedFinishing] || resumed[pausedFinishingHint] {
		t.Fatal("the pause survived the resume")
	}
	if !resumed["80% transferred to your phone."] || !resumed["1 OF 3 SAVED"] {
		t.Fatalf("the current progress did not return on resume: %v", resumed)
	}

	// Pause again and let the hand-off land: every trace of progress goes in
	// the same frame.
	w.state.Paused = true
	w.send.done = true
	w.send.sent = 100
	drained := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{pausedLabel, pausedDetail, pausedHint, pausedTab} {
		if !drained[want] {
			t.Fatalf("drained Send pane never drew %q", want)
		}
	}
	for text := range drained {
		if strings.Contains(text, "FINISHING") || strings.Contains(text, "hand-off ·") {
			t.Fatalf("progress survived the drain: %q", text)
		}
	}
}

func TestPausedReceiveFrameShowsFinishingThenPlainPause(t *testing.T) {
	w := proofWindow(paneReceive, false)
	w.recvQR = proofQR()
	w.receive = &request{
		expires: clock().Add(4 * time.Minute), scanned: true, state: "sending", count: 3,
	}
	w.state.Paused = true

	start := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{
		pausedFinishing,
		"Finishing the current hand-off · 0 of 3 photos landed.",
		pausedFinishingHint,
		"Paused · finishing hand-off · 0%",
	} {
		if !start[want] {
			t.Fatalf("draining Receive pane never drew %q", want)
		}
	}

	// One photo lands: the save card replaces the QR, and its header keeps the
	// same paused/finishing truth with the real count.
	w.receive.files = []receiveFile{{Name: "one.jpg"}}
	partial := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · FINISHING · 33%", "1 of 3 photos landed", "Paused · finishing hand-off · 33%"} {
		if !partial[want] {
			t.Fatalf("partial Receive pane never drew %q", want)
		}
	}

	// The upload finishes. The files stay ready to save, but the drain copy is
	// gone and only the pause remains.
	w.receive.state = "pending"
	drained := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · READY TO SAVE", pausedTab} {
		if !drained[want] {
			t.Fatalf("drained Receive pane never drew %q", want)
		}
	}
	for text := range drained {
		if strings.Contains(text, "FINISHING") || strings.Contains(text, "landed") {
			t.Fatalf("progress survived the drain: %q", text)
		}
	}
}

func TestMinimizedPollKeepsWatchingOnlyARealDrain(t *testing.T) {
	if needsMinimizedPoll(false, &drop{scanned: true, sent: 1, total: 2}, nil) {
		t.Fatal("an idle unpaused send should stay asleep while minimized")
	}
	if !needsMinimizedPoll(true, &drop{scanned: true, sent: 1, total: 2}, nil) {
		t.Fatal("a paused drain must keep polling while minimized")
	}
	if needsMinimizedPoll(true, &drop{scanned: true, done: true, sent: 2, total: 2}, nil) {
		t.Fatal("a drained send should go back to sleep")
	}
	if !needsMinimizedPoll(false, nil, &request{}) {
		t.Fatal("an open receive code must keep polling")
	}
}

func TestPausedSettingsShowsDrainAndThenPlainPause(t *testing.T) {
	w := proofWindow(paneSettings, true)
	w.state.Paused = true
	w.send = &drop{scanned: true, claims: 1, count: 3, sent: 50, total: 100}

	draining := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !draining["Paused. Finishing hand-off (50%); new transfers are refused."] {
		t.Fatalf("Settings does not explain the drain: %v", draining)
	}
	if !draining["Paused · finishing hand-off · 50%"] {
		t.Fatalf("Settings does not carry the draining tab line: %v", draining)
	}
	if draining["Paused. New transfers are refused until you turn this off."] {
		t.Fatal("Settings shows the drained copy while a hand-off is running")
	}

	w.send.done = true
	drained := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !drained["Paused. New transfers are refused until you turn this off."] || !drained[pausedTab] {
		t.Fatalf("Settings lost the plain pause after the drain: %v", drained)
	}
	for text := range drained {
		if strings.Contains(text, "Finishing") || strings.Contains(text, "50%") {
			t.Fatalf("Settings kept drain copy: %q", text)
		}
	}
}

// TestPauseEntriesPublishTheDrainToTheTray drives the Settings command and the
// tray callback, then checks the server, the window snapshot, the tray badge
// and the derived frame state at both ends of the drain.
func TestPauseEntriesPublishTheDrainToTheTray(t *testing.T) {
	var paused, done atomic.Bool
	var sent atomic.Int64
	sent.Store(50)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/settings":
			var body struct {
				Paused *bool `json:"paused"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.Paused != nil {
				paused.Store(*body.Paused)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		case "/api/state":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"pc":"TEST","onboarded":true,"paused":%t,"drop":{"id":"d1","count":3,"scanned":true,"claims":1,"done":%t,"sentBytes":%d,"totalBytes":100}}`,
				paused.Load(), done.Load(), sent.Load())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	window := &Window{base: server.URL, fast: server.Client(), dpi: 96}
	activeMu.Lock()
	previous := active
	active = window
	activeMu.Unlock()
	defer func() {
		activeMu.Lock()
		active = previous
		activeMu.Unlock()
		native.SetPauseStatus(false, false, 0, 0)
	}()

	if !window.fetch() || window.send == nil {
		t.Fatal("the window did not load the open hand-off")
	}
	window.run("settings:pause")
	if !paused.Load() || !window.snapshot().Paused {
		t.Fatal("the Settings entry did not pause the server and the snapshot")
	}
	if on, draining, percent, drains := native.PauseStatus(); !on || !draining || percent != 50 || drains != 1 {
		t.Fatalf("the tray during the drain = %v/%v/%d/%d, want paused at 50%%", on, draining, percent, drains)
	}
	window.mu.Lock()
	pause := derivePause(window.state.Paused, window.send, window.receive)
	window.mu.Unlock()
	if !pause.draining || pause.percent != 50 {
		t.Fatalf("the frame disagrees with the tray: %#v", pause)
	}

	done.Store(true)
	sent.Store(100)
	if !window.fetch() {
		t.Fatal("the window did not repaint when the hand-off drained")
	}
	if on, draining, percent, drains := native.PauseStatus(); !on || draining || percent != 0 || drains != 0 {
		t.Fatalf("the tray after the drain = %v/%v/%d/%d, want paused with no progress", on, draining, percent, drains)
	}

	TogglePause()
	if paused.Load() || window.snapshot().Paused {
		t.Fatal("the tray entry did not resume the server and the snapshot")
	}
	if on, draining, percent, drains := native.PauseStatus(); on || draining || percent != 0 || drains != 0 {
		t.Fatalf("the tray after resuming = %v/%v/%d/%d", on, draining, percent, drains)
	}
}
