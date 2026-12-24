//go:build windows

package appui

import (
	"strings"
	"testing"
	"time"
)

// While a phone is pulling a batch, the tab row shows one line with progress
// and a Cancel link, in place of the direction hint. The link sits in the tab
// row and never covers the tabs.
func TestActivityLineShowsSendingProgressAndCancel(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.send = &drop{id: "drop-1", count: 3, claims: 1, total: 10 << 20, sent: 4 << 20, expires: clock().Add(4 * time.Minute)}
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	ids := settingsHotspotSet(frame)

	if !texts["Sending… 40%"] {
		t.Fatalf("the tab row does not show the send progress: %v", texts)
	}
	if !ids["activity:cancel"] {
		t.Fatalf("there is no Cancel target while sending: %v", ids)
	}
	if texts["This PC → your phone"] {
		t.Fatal("the direction hint stayed beside the activity line")
	}
	var cancel, home, settings rect
	for _, spot := range frame.audit.hotspots {
		switch spot.id {
		case "activity:cancel":
			cancel = spot.box
		case "tab:home":
			home = spot.box
		case "tab:settings":
			settings = spot.box
		}
	}
	if cancel.right <= settings.right || overlap(cancel, home) || overlap(cancel, settings) {
		t.Fatalf("the Cancel link %+v collides with the tabs %+v %+v", cancel, home, settings)
	}
	if cancel.top < 60 || cancel.bottom > 113 {
		t.Fatalf("the Cancel link %+v is outside the tab row", cancel)
	}
}

// A receive upload shows how many files have landed so far, with Cancel.
func TestActivityLineShowsReceiveCount(t *testing.T) {
	w := proofWindow(paneReceive, false)
	w.receive = &request{id: "req-1", state: "sending", uploaded: 2, count: 5,
		files: []receiveFile{{Name: "a.jpg"}, {Name: "b.jpg"}}}
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	if !texts["RECEIVING FILES 2/5"] {
		t.Fatalf("the tab row does not show the receive count: %v", texts)
	}
	if !settingsHotspotSet(frame)["activity:cancel"] {
		t.Fatal("there is no Cancel target while receiving")
	}
}

// A Beam job waiting for the other PC says so, and has no Cancel link because
// the Beam job has no cancel route.
func TestActivityLineShowsBeamWaitingWithoutCancel(t *testing.T) {
	w := proofWindow(panePC, false)
	w.state.Beam.Outbound = []outboundBeam{{ID: "job-1", State: "waiting", PeerName: "Ana PC"}}
	frame := proofFrame(t, w, 1000, 680, 1)
	texts := settingsTextSet(frame)
	if !texts["Waiting for Accept on the other PC…"] {
		t.Fatalf("the tab row does not show the Beam wait: %v", texts)
	}
	if settingsHotspotSet(frame)["activity:cancel"] {
		t.Fatal("a Beam wait must not offer a Cancel link")
	}
}

// An idle window keeps the direction hint and shows no activity line.
func TestActivityLineIsAbsentWhenIdle(t *testing.T) {
	w := proofWindow(paneSend, false)
	w.send = &drop{id: "drop-1", count: 3, expires: clock().Add(4 * time.Minute)}
	frame := proofFrame(t, w, 1000, 680, 1)
	if settingsHotspotSet(frame)["activity:cancel"] {
		t.Fatal("an idle code shows a Cancel link in the tab row")
	}
	if !settingsTextSet(frame)["This PC → your phone"] {
		t.Fatal("the direction hint disappeared while idle")
	}
}

// The rate is sampled once per second, smoothed, and drops to zero when the
// bytes stop moving instead of showing an old speed as if it were true.
func TestActivityRateSmoothsAndDecays(t *testing.T) {
	w := &Window{}
	t0 := time.Now()
	value, short := w.transferProgressLocked("send", 0, 10<<20, t0)
	if short != "0%" || value != "0%" {
		t.Fatalf("start = %q / %q", value, short)
	}
	value, _ = w.transferProgressLocked("send", 2<<20, 10<<20, t0.Add(time.Second))
	if !strings.HasPrefix(value, "20% · 2.0 MB/s · ~") {
		t.Fatalf("after one second = %q, want percent, speed and ETA", value)
	}
	value, _ = w.transferProgressLocked("send", 2<<20, 10<<20, t0.Add(6*time.Second))
	if value != "20%" {
		t.Fatalf("stalled transfer = %q, want just the percent", value)
	}
}

// Every language keeps the activity line, its Cancel link and the tabs inside
// the minimum window without clipped text or colliding targets.
func TestActivityLineFitsInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { setUILanguage("en") })
	codes := []string{"en"}
	for code := range uiCatalogs {
		codes = append(codes, code)
	}
	for _, code := range codes {
		setUILanguage(code)

		send := proofWindow(paneSend, false)
		send.send = &drop{id: "drop-1", count: 3, claims: 1, total: 10 << 20, sent: 4 << 20, expires: clock().Add(4 * time.Minute)}
		assertFrameFits(t, code+"/send-activity", send, proofFrame(t, send, 820, 660, 1), 1)

		receive := proofWindow(paneReceive, false)
		receive.receive = &request{id: "req-1", state: "sending", uploaded: 2, count: 5,
			files: []receiveFile{{Name: "a.jpg"}, {Name: "b.jpg"}}}
		assertFrameFits(t, code+"/receive-activity", receive, proofFrame(t, receive, 820, 660, 1), 1)

		beam := proofWindow(panePC, false)
		beam.state.Beam.Outbound = []outboundBeam{{ID: "job-1", State: "waiting", PeerName: "Ana PC"}}
		assertFrameFits(t, code+"/beam-wait", beam, proofFrame(t, beam, 820, 660, 1), 1)
	}
}

func TestETATextIsShortAndLanguageNeutral(t *testing.T) {
	cases := map[float64]string{
		0.2:  "1 s",
		12.4: "12 s",
		125:  "2 min",
		3600: "1 h",
		3900: "1 h 5 min",
	}
	for seconds, want := range cases {
		if got := etaText(seconds); got != want {
			t.Fatalf("etaText(%v) = %q, want %q", seconds, got, want)
		}
	}
}

// Each linked phone row in Settings shows where its files go, with Change and
// (only when a folder of its own is set) Reset.
func TestSettingsPhoneRowShowsItsFolderAndActions(t *testing.T) {
	w := proofWindow(paneSettings, true)
	frame := proofFrame(t, w, 1440, 900, 1)
	texts := settingsTextSet(frame)
	ids := settingsHotspotSet(frame)
	if !texts["Saves to"] || !texts["Same as this PC"] {
		t.Fatalf("the phone row does not say where it saves: %v", texts)
	}
	if !ids["pair-folder:p1"] || !ids["pair:p1"] {
		t.Fatalf("the phone row is missing Change or Forget: %v", ids)
	}
	if ids["pair-default:p1"] {
		t.Fatal("Reset appears while the phone uses the default folder")
	}

	w.state.PhoneFolders = map[string]string{"p1": `C:\Photos\Pixel`}
	frame = proofFrame(t, w, 1440, 900, 1)
	texts = settingsTextSet(frame)
	ids = settingsHotspotSet(frame)
	if !texts[`C:\Photos\Pixel`] {
		t.Fatalf("the phone's own folder is not shown: %v", texts)
	}
	if !ids["pair-default:p1"] {
		t.Fatalf("Reset is missing while the phone has its own folder: %v", ids)
	}
}
