//go:build windows

package appui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/native"
)

// TestParallelDrainLedgerNeverFalls feeds the same ledger the frames and the
// tray use. One direction finishing is completed work, not a reason to lower
// the percentage while the other direction still moves.
func TestParallelDrainLedgerNeverFalls(t *testing.T) {
	batch := &drop{id: "send-1", scanned: true, claims: 1, count: 3, sent: 40, total: 100}
	receive := &request{id: "receive-1", scanned: true, state: "sending", count: 5,
		files: []receiveFile{{Name: "one.jpg"}}}
	var ledger drainLedger

	steps := []struct {
		name    string
		percent int
		drains  int
	}{
		{"start", 28, 2},
		{"send advances", 43, 2},
		{"send completes", 50, 1},
		{"send disappears", 50, 1},
		{"receive advances", 63, 1},
	}
	previous := -1
	for index, step := range steps {
		if index == 1 {
			batch.sent = 80
		}
		if index == 2 {
			batch.done, batch.sent = true, 100
		}
		if index == 3 {
			batch = nil
		}
		if index == 4 {
			receive.files = append(receive.files, receiveFile{Name: "two.jpg"})
		}
		state := ledger.observe(true, batch, receive)
		if !state.draining || state.percent != step.percent || state.drains != step.drains {
			t.Fatalf("%s: state = %#v, want %d%% over %d active drains", step.name, state, step.percent, step.drains)
		}
		if state.percent < previous {
			t.Fatalf("%s: percentage fell from %d to %d", step.name, previous, state.percent)
		}
		previous = state.percent
	}

	// The upload lands (or the request is consumed): PAUSED is pure again and
	// the next episode starts with a clean ledger.
	receive.state = "pending"
	finished := ledger.observe(true, nil, receive)
	if finished.draining || finished.percent != 0 || finished.drains != 0 || finished.episode != 0 {
		t.Fatalf("finished episode = %#v, want plain PAUSED", finished)
	}
	if ledger.entries != nil {
		t.Fatalf("finished episode kept %d entries", len(ledger.entries))
	}
}

// TestDrainLedgerClampsTransientRegression stops a late or stale state
// response from moving a hand-off backwards, in the aggregate and in the
// single-drain detail.
func TestDrainLedgerClampsTransientRegression(t *testing.T) {
	var single drainLedger
	one := &drop{id: "one", scanned: true, claims: 1, count: 3, sent: 40, total: 100}
	if state := single.observe(true, one, nil); state.percent != 40 || state.progress != "40% transferred" {
		t.Fatalf("single start = %#v", state)
	}
	one.sent = 80
	if state := single.observe(true, one, nil); state.percent != 80 || state.progress != "80% transferred" {
		t.Fatalf("single advance = %#v", state)
	}
	one.sent = 50
	if state := single.observe(true, one, nil); state.percent != 80 || state.progress != "80% transferred" {
		t.Fatalf("single stale response regressed = %#v", state)
	}

	var pair drainLedger
	batch := &drop{id: "send", scanned: true, claims: 1, count: 3, sent: 40, total: 100}
	receive := &request{id: "receive", state: "sending", count: 5,
		files: []receiveFile{{Name: "one.jpg"}}}
	if state := pair.observe(true, batch, receive); state.percent != 28 {
		t.Fatalf("pair start = %#v", state)
	}
	batch.sent = 80
	if state := pair.observe(true, batch, receive); state.percent != 43 {
		t.Fatalf("pair advance = %#v", state)
	}
	batch.sent = 50
	receive.files = nil
	state := pair.observe(true, batch, receive)
	if state.percent != 43 || state.drains != 2 {
		t.Fatalf("a transient lower count regressed the pair: %#v", state)
	}
}

// TestReceiveDrainUsesTheLiveStagedCount proves the production shape: Files is
// empty while the phone uploads, so the uploaded count is what moves.
func TestReceiveDrainUsesTheLiveStagedCount(t *testing.T) {
	var ledger drainLedger
	receive := &request{id: "live", state: "sending", count: 5, uploaded: 2}
	state := ledger.observe(true, nil, receive)
	if !state.draining || state.percent != 40 || state.drains != 1 || state.progress != "2 of 5 photos landed" {
		t.Fatalf("live staged progress = %#v", state)
	}

	// Until an old phone declares its count, keep the direction active rather
	// than claiming PAUSED while bytes are still arriving.
	var unknownLedger drainLedger
	unknown := &request{id: "unknown", state: "sending", uploaded: 3}
	state = unknownLedger.observe(true, nil, unknown)
	if !state.draining || state.drains != 1 || state.percent != 0 {
		t.Fatalf("unknown-count upload lost its drain: %#v", state)
	}
}

// TestParallelDrainsRenderOneMonotonicAggregate paints Send, Receive and
// Settings from the same window and follows the real work through both
// directions. The menu is proved separately by its GDI render test.
func TestParallelDrainsRenderOneMonotonicAggregate(t *testing.T) {
	w := proofWindow(paneSend, true)
	w.state.Paused = true
	w.send.claims, w.send.sent, w.send.total = 1, 40, 100
	w.receive = &request{id: "req-2", scanned: true, state: "sending", count: 5,
		expires: clock().Add(4 * time.Minute),
		files:   []receiveFile{{Name: "one.jpg"}}}

	initial := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{
		pausedFinishing,
		"Finishing 2 hand-offs · 28% of the work done.",
		pausedFinishingHint,
		"Paused · finishing 2 hand-offs · 28%",
	} {
		if !initial[want] {
			t.Fatalf("parallel Send frame never drew %q: %v", want, initial)
		}
	}
	for text := range initial {
		if strings.Contains(text, "Finishing the current hand-off") {
			t.Fatalf("parallel Send frame kept the single-drain copy %q", text)
		}
	}

	// Receive and Settings read the same 28%, not Receive's local 1 of 5.
	w.pane = paneReceive
	receiving := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · FINISHING · 28%", "1 of 5 photos landed", "Paused · finishing 2 hand-offs · 28%"} {
		if !receiving[want] {
			t.Fatalf("parallel Receive frame never drew %q: %v", want, receiving)
		}
	}
	w.pane = paneSettings
	settingsStart := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{
		"Paused. Finishing 2 hand-offs (28%); new transfers are refused.",
		"Paused · finishing 2 hand-offs · 28%",
	} {
		if !settingsStart[want] {
			t.Fatalf("parallel Settings frame never drew %q: %v", want, settingsStart)
		}
	}
	w.pane = paneSend

	w.send.sent = 80
	later := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !later["Finishing 2 hand-offs · 43% of the work done."] || !later["Paused · finishing 2 hand-offs · 43%"] {
		t.Fatalf("advanced parallel frame is missing: %v", later)
	}
	if later["Paused · finishing 2 hand-offs · 28%"] {
		t.Fatal("the old aggregate survived the advance")
	}

	// Send completes; its work stays in the denominator while Receive lands.
	w.send.done = true
	w.send.sent = 100
	done := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !done["Finishing 1 hand-off · 50% of the work done."] || !done["Paused · finishing 1 hand-off · 50%"] {
		t.Fatalf("a completed Send regressed the aggregate: %v", done)
	}

	// The drop is consumed: Receive continues alone, still retaining Send's
	// completed 50% in the episode.
	w.send = nil
	w.pane = paneReceive
	remaining := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · FINISHING · 50%", "1 of 5 photos landed", "Paused · finishing 1 hand-off · 50%"} {
		if !remaining[want] {
			t.Fatalf("Receive after Send disappeared never drew %q: %v", want, remaining)
		}
	}

	w.receive.files = append(w.receive.files, receiveFile{Name: "two.jpg"})
	advanced := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · FINISHING · 63%", "2 of 5 photos landed", "Paused · finishing 1 hand-off · 63%"} {
		if !advanced[want] {
			t.Fatalf("advanced Receive never drew %q: %v", want, advanced)
		}
	}

	// Settings uses the same aggregate while both directions are still known.
	w.pane = paneSettings
	settings := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	if !settings["Paused. Finishing 1 hand-off (63%); new transfers are refused."] ||
		!settings["Paused · finishing 1 hand-off · 63%"] {
		t.Fatalf("Settings disagrees with the aggregate: %v", settings)
	}

	// Both directions are done: PAUSED in one frame, no percentage, no
	// "Finishing", no retained ledger for the next paint.
	w.receive.state = "pending"
	w.receive.files = append(w.receive.files,
		receiveFile{Name: "three.jpg"}, receiveFile{Name: "four.jpg"}, receiveFile{Name: "five.jpg"})
	finished := settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{pausedTab, "Paused. New transfers are refused until you turn this off."} {
		if !finished[want] {
			t.Fatalf("finished Settings frame never drew %q: %v", want, finished)
		}
	}
	w.pane = paneReceive
	finished = settingsTextSet(proofFrame(t, w, 1280, 900, 1))
	for _, want := range []string{"PAUSED · READY TO SAVE", pausedTab} {
		if !finished[want] {
			t.Fatalf("finished Receive frame never drew %q: %v", want, finished)
		}
	}
	for text := range finished {
		if strings.Contains(text, "FINISHING") || strings.Contains(text, "Finishing") ||
			strings.Contains(text, "hand-off") || strings.Contains(text, "hand-offs") {
			t.Fatalf("finished parallel frame kept progress %q", text)
		}
	}
}

// TestPauseEntriesWithTwoDrains flips the switch through the window/Settings
// command and the tray callback while both directions drain, then re-pauses
// after a resume. The tray gets one aggregate and a fresh episode, never a
// stale percentage.
func TestPauseEntriesWithTwoDrains(t *testing.T) {
	var paused, sendDone atomic.Bool
	var sent, received atomic.Int64
	var pauseMu sync.Mutex
	var pauseReports []pauseReport
	sent.Store(40)
	received.Store(1)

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
				paused.Load(), sendDone.Load(), sent.Load())
		case "/api/pause-report":
			var report pauseReport
			if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			pauseMu.Lock()
			pauseReports = append(pauseReports, report)
			pauseMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		case "/api/receive/r1":
			landed := int(received.Load())
			state := "sending"
			if landed >= 5 {
				state = "pending"
			}
			names := make([]string, landed)
			for i := range names {
				names[i] = fmt.Sprintf(`{"name":"photo-%d.jpg","size":1200}`, i)
			}
			files := "[]"
			if state == "pending" {
				files = "[" + strings.Join(names, ",") + "]"
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"ok":true,"id":"r1","state":%q,"count":5,"uploaded":%d,"scanned":true,"files":%s}`,
				state, landed, files)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	window := &Window{base: server.URL, fast: server.Client(), dpi: 96}
	window.receive = &request{id: "r1"}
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

	if !window.fetch() {
		t.Fatal("the window did not load both hand-offs")
	}
	if window.send == nil || window.receive == nil || window.receive.count != 5 {
		t.Fatalf("loaded hand-offs = %#v / %#v", window.send, window.receive)
	}

	window.run("settings:pause")
	if !paused.Load() || !window.snapshot().Paused {
		t.Fatal("the window/Settings entry did not pause")
	}
	if on, draining, percent, drains := native.PauseStatus(); !on || !draining || percent != 28 || drains != 2 {
		t.Fatalf("tray at pause = %v/%v/%d/%d, want two drains at 28%%", on, draining, percent, drains)
	}
	waitPause := func(match func(pauseReport) bool) pauseReport {
		deadline := time.Now().Add(2 * time.Second)
		for {
			pauseMu.Lock()
			for index := len(pauseReports) - 1; index >= 0; index-- {
				if match(pauseReports[index]) {
					report := pauseReports[index]
					pauseMu.Unlock()
					return report
				}
			}
			pauseMu.Unlock()
			if time.Now().After(deadline) {
				t.Fatal("the desktop never published the expected pause report")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	window.mu.Lock()
	firstPause := window.pauseStateLocked()
	wantFirstLine := pauseTabLine(firstPause)
	window.mu.Unlock()
	firstReport := waitPause(func(report pauseReport) bool { return report.Line == wantFirstLine })
	if firstReport.Percent != 28 || firstReport.Drains != 2 || firstReport.Episode != 2 {
		t.Fatalf("first phone report = %#v, want the desktop's 28%%/2 episode", firstReport)
	}

	sent.Store(80)
	window.fetch()
	if _, _, percent, drains := native.PauseStatus(); percent != 43 || drains != 2 {
		t.Fatalf("advanced aggregate = %d%% over %d drains, want 43%% over 2", percent, drains)
	}

	sendDone.Store(true)
	received.Store(2)
	window.fetch()
	if on, draining, percent, drains := native.PauseStatus(); !on || !draining || percent != 63 || drains != 1 {
		t.Fatalf("Send finished first: tray = %v/%v/%d/%d, want 63%% over 1 active", on, draining, percent, drains)
	}
	window.mu.Lock()
	laterPause := window.pauseStateLocked()
	wantLaterLine := pauseTabLine(laterPause)
	window.mu.Unlock()
	laterReport := waitPause(func(report pauseReport) bool { return report.Line == wantLaterLine })
	if laterReport.Percent != 63 || laterReport.Drains != 1 || laterReport.Episode != 2 {
		t.Fatalf("later phone report = %#v, want the desktop's 63%%/1 episode", laterReport)
	}

	TogglePause()
	if paused.Load() || window.snapshot().Paused {
		t.Fatal("the tray entry did not resume")
	}
	if on, draining, percent, drains := native.PauseStatus(); on || draining || percent != 0 || drains != 0 {
		t.Fatalf("tray after resume = %v/%v/%d/%d, want READY", on, draining, percent, drains)
	}
	waitPause(func(report pauseReport) bool { return !report.Paused })

	// A new pause starts a new episode: the finished Send is not carried over
	// and only the work still left (2 of 5 received) is announced.
	window.run("settings:pause")
	if on, draining, percent, drains := native.PauseStatus(); !on || !draining || percent != 40 || drains != 1 {
		t.Fatalf("new pause = %v/%v/%d/%d, want Receive alone at 40%%", on, draining, percent, drains)
	}
	window.mu.Lock()
	newPause := window.pauseStateLocked()
	wantNewLine := pauseTabLine(newPause)
	window.mu.Unlock()
	newReport := waitPause(func(report pauseReport) bool { return report.Line == wantNewLine })
	if newReport.Percent != 40 || newReport.Drains != 1 || newReport.Episode != 1 {
		t.Fatalf("new phone report = %#v, want the desktop's 40%%/1 fresh episode", newReport)
	}

	received.Store(5)
	window.fetch()
	if on, draining, percent, drains := native.PauseStatus(); !on || draining || percent != 0 || drains != 0 {
		t.Fatalf("finished receive = %v/%v/%d/%d, want plain PAUSED", on, draining, percent, drains)
	}
	finishedReport := waitPause(func(report pauseReport) bool { return !report.Draining && report.Line == pausedTab })
	if finishedReport.Percent != 0 || finishedReport.Drains != 0 || finishedReport.Episode != 0 {
		t.Fatalf("finished phone report = %#v, want plain PAUSED", finishedReport)
	}
}
