//go:build windows && proofs

package appui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Regenerates the review screenshots in docs/screenshots (local output, not
// tracked) from the proof windows, so the pictures cannot drift from the code.
// The README cards use the 2x captures in docs/marketing/source:
//
//	go test ./internal/appui -tags proofs -run TestScreenshots -count=1
func TestScreenshots(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create screenshots folder: %v", err)
	}
	save := func(name string, w *Window) {
		frame := proofFrame(t, w, 1280, 900, 1)
		if err := frame.save(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	// Home cards: the first screen on launch.
	save("desktop-home.png", proofWindow(paneHome, false))
	// The optional tutorial for a mixed batch.
	tut := proofWindow(paneSend, true)
	tut.send.summary = dropSummary{Photos: 1, Videos: 2, Documents: 1}
	tut.tutorialDoneSend = "drop1"
	tut.tutorialKind, tut.tutorialID, tut.tutorialOpen = "send", "drop1", true
	save("desktop-tutorial.png", tut)
	// Phone send page with a live batch and its code.
	save("desktop-send.png", beamProofWindow(paneSend, true))
	// The clean full-window code view.
	full := beamProofWindow(paneSend, true)
	full.qrFull = true
	save("desktop-qr-full.png", full)
	// The same-Wi-Fi PC page with nearby PCs.
	save("desktop-pc.png", beamProofWindow(panePC, false))
	// PC page with a transfer in progress.
	sending := beamProofWindow(panePC, false)
	sending.state.Beam.Outbound = []outboundBeam{{ID: "job1", DropID: "drop1", PeerID: "pc-ana",
		PeerName: "ANA-PC", State: "sending", Sent: 36100000, Total: 48200000}}
	save("desktop-send-pc.png", sending)
	// Multi-PC chooser.
	save("desktop-pc-choose.png", beamPickerProofWindow())
	// Incoming offer on Receive.
	save("desktop-pc-incoming.png", beamProofWindow(paneReceive, false))
	// Phone on another Wi-Fi: private Wi-Fi plus the HandDrop code.
	direct := proofWindow(paneDirect, false)
	direct.state.Hotspot = hotspotStatus{
		Available: true,
		State:     "on",
		SSID:      "HandDrop-ABC123",
		Password:  "JuniperLake482",
		Address:   "192.168.137.1",
		Owned:     true,
		Clients:   1,
	}
	direct.hotspotQR = proofQR()
	direct.recvQR = proofQR()
	direct.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
	save("desktop-direct.png", direct)
	// Beam link, ready to copy the invite.
	save("desktop-beam-link.png", beamLinkProofWindow("ready"))
	// Received list with a video Preview action.
	recv := proofWindow(paneReceive, true)
	now := clock()
	name := "Trip clip.mp4"
	recv.state.Received = []file{
		{ID: name, Name: name, Type: "video/mp4", Size: 48200000, At: now.Format(time.RFC3339)},
		{ID: "IMG_2041.jpg", Name: "IMG_2041.jpg", Type: "image/jpeg", Size: 3400000, At: now.Format(time.RFC3339)},
		{ID: "notes.pdf", Name: "notes.pdf", Type: "application/pdf", Size: 920000, At: now.Format(time.RFC3339)},
	}
	recv.rebuildReceivedIndexLocked()
	save("desktop-received-video.png", recv)
	// Receive waiting for the phone with a code and countdown.
	receive := proofWindow(paneReceive, false)
	receive.recvQR = proofQR()
	receive.receive = &request{id: "req1", expires: clock().Add(4 * time.Minute), state: "open"}
	save("desktop-receive.png", receive)
	// Settings with folder, ZIP, PIN and linked phones.
	save("desktop-settings.png", proofWindow(paneSettings, true))
	// Direct-link dialog with the Wi-Fi QR, network name and password.
	link := proofWindow(paneSettings, true)
	link.state.Hotspot = hotspotStatus{
		Available: true,
		State:     "on",
		SSID:      "HandDrop-ABC123",
		Password:  "JuniperLake482",
		Address:   "192.168.137.1",
		Owned:     true,
		Clients:   1,
	}
	link.hotspotQR = proofQR()
	link.recvQR = proofQR()
	link.hotspotPrompt = true
	save("direct-link.png", link)
}
