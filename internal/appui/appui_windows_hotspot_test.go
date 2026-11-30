//go:build windows

package appui

import (
	"os"
	"strings"
	"testing"
)

func TestDirectLinkWaitingCardNamesTheNetwork(t *testing.T) {
	for _, pane := range []struct {
		name  string
		value pane
	}{
		{"send", paneSend},
		{"receive", paneReceive},
	} {
		w := proofWindow(pane.value, true)
		w.state.Hotspot = hotspotStatus{Available: true, State: "on", SSID: "HandDrop-ABC123"}
		if pane.name == "send" && w.send != nil {
			w.send.scanned = false
		}
		if pane.name == "receive" && w.receive != nil {
			// Waiting means nothing has arrived yet: with a batch staged the
			// pane shows the save card instead of the code.
			w.receive.scanned = false
			w.receive.files = nil
			w.receive.thumbs = nil
		}
		frame := proofFrame(t, w, 1000, 680, 1)
		var texts []string
		for _, draw := range frame.audit.texts {
			texts = append(texts, draw.text)
		}
		all := strings.Join(texts, "\n")
		for _, want := range []string{"READY · DIRECT LINK", "Join HandDrop-ABC123, then scan."} {
			if !strings.Contains(all, want) {
				t.Fatalf("%s: waiting on a direct link never drew %q", pane.name, want)
			}
		}
	}
}

func TestExternalHotspotIsNotOfferedHandDropStop(t *testing.T) {
	w := proofWindow(paneSettings, true)
	w.state.Hotspot = hotspotStatus{
		Available: true,
		State:     "on",
		SSID:      "SomeoneElsesPhone",
		Note:      "A Windows Mobile Hotspot is already on. Turn it off before HandDrop creates its own.",
	}
	w.hotspotPrompt = true
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if ids["hotspot:stop"] {
		t.Fatal("an external Windows hotspot was offered a HandDrop stop action")
	}
	if !ids["hotspot:close"] {
		t.Fatal("the external hotspot dialog cannot be closed")
	}
}

func TestSettingsDoesNotAnnounceUnimplementedTransports(t *testing.T) {
	w := proofWindow(paneSettings, true)
	w.state.Hotspot = hotspotStatus{Available: true, State: "off"}
	frame := proofFrame(t, w, 1000, 680, 1)
	var texts []string
	for _, draw := range frame.audit.texts {
		texts = append(texts, draw.text)
	}
	all := strings.ToUpper(strings.Join(texts, "\n"))
	for _, banned := range []string{"P2P", "RELAY", "DIRECT · INTERNET", "WI-FI DIRECT"} {
		if strings.Contains(all, banned) {
			t.Fatalf("Settings advertises the unimplemented %q transport", banned)
		}
	}
}

func TestHotspotDialogFitsAtDefaultAndNarrowSizes(t *testing.T) {
	for _, size := range []struct {
		name   string
		width  int32
		height int32
	}{
		{"default", 1000, 680},
		{"narrow", 820, 660},
	} {
		w := proofWindow(paneSettings, true)
		w.state.Hotspot = hotspotStatus{
			Available: true,
			State:     "on",
			SSID:      "HandDrop-ABC123",
			Password:  "JuniperLake482",
			Address:   "192.168.137.1",
			Owned:     true,
			Clients:   1,
		}
		w.hotspotQR = proofQR()
		w.recvQR = proofQR()
		w.hotspotPrompt = true
		frame := proofFrame(t, w, size.width, size.height, 1)

		seen := map[string]bool{}
		for _, draw := range frame.audit.texts {
			seen[draw.text] = true
			if draw.box.left < 0 || draw.box.top < 0 ||
				draw.box.right > size.width || draw.box.bottom > size.height {
				t.Fatalf("%s: %q is outside the window: %+v", size.name, draw.text, draw.box)
			}
		}
		for _, want := range []string{"DIRECT LINK", "1 · JOIN THIS WI-FI", "PASSWORD", "JuniperLake482", "2 · OPEN HANDDROP"} {
			if !seen[want] {
				t.Fatalf("%s: the direct dialog never drew %q", size.name, want)
			}
		}
		ids := map[string]bool{}
		for _, spot := range frame.audit.hotspots {
			ids[spot.id] = true
		}
		for _, want := range []string{"hotspot:stop", "hotspot:close"} {
			if !ids[want] {
				t.Fatalf("%s: the direct dialog is missing %q", size.name, want)
			}
		}
		if path := os.Getenv("HANDDROP_DIALOG_PNG"); path != "" {
			if err := frame.save(strings.TrimSuffix(path, ".png") + "-" + size.name + ".png"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestStaleHandDropHotspotOffersStop(t *testing.T) {
	w := proofWindow(paneSettings, true)
	w.state.Hotspot = hotspotStatus{
		Available: true,
		State:     "on",
		SSID:      "HandDrop-ABC123",
		Stale:     true,
		Note:      "A HandDrop direct link from a previous run is still on. Stop it and create a new one.",
	}
	w.hotspotPrompt = true
	frame := proofFrame(t, w, 1000, 680, 1)
	ids := map[string]bool{}
	for _, spot := range frame.audit.hotspots {
		ids[spot.id] = true
	}
	if !ids["hotspot:stop"] {
		t.Fatal("a stale HandDrop hotspot was not offered its stop action")
	}
}
