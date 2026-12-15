//go:build windows && proofs

package appui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Regenerates the README screenshots in docs/screenshots from the proof
// windows, so the pictures cannot drift from the code:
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

	// Send with nearby PCs (hero shot).
	save("desktop-send.png", beamProofWindow(paneSend, false))
	// Live mixed batch sending to a PC.
	sending := beamProofWindow(paneSend, true)
	sending.state.Beam.Outbound = []outboundBeam{{ID: "job1", DropID: "drop1", PeerID: "pc-ana",
		PeerName: "ANA-PC", State: "sending", Sent: 36100000, Total: 48200000}}
	save("desktop-send-pc.png", sending)
	// Multi-PC chooser.
	save("desktop-pc-choose.png", beamPickerProofWindow())
	// Incoming offer on Receive.
	save("desktop-pc-incoming.png", beamProofWindow(paneReceive, false))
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
}
