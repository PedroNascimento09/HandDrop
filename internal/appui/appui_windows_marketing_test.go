//go:build windows && proofs

package appui

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	hotspotpkg "github.com/PedroNascimento09/handdrop/internal/hotspot"
	"github.com/PedroNascimento09/handdrop/internal/qr"
)

// TestMarketingScreenshots renders the desktop states used by the README
// cards and the demo GIF at 2x, straight from the real window code, with real
// QR codes and real sample photos instead of the checkerboard test fixtures:
//
//	go test ./internal/appui -tags proofs -run TestMarketingScreenshots -count=1
func TestMarketingScreenshots(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "marketing", "source")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create marketing source folder: %v", err)
	}
	hotspots := map[string]map[string][4]float64{}
	save := func(name string, w *Window) {
		frame := proofFrame(t, w, 2560, 1800, 2)
		if err := frame.save(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		boxes := map[string][4]float64{}
		for _, spot := range frame.audit.hotspots {
			boxes[spot.id] = [4]float64{
				float64(spot.box.left) / float64(frame.width),
				float64(spot.box.top) / float64(frame.height),
				float64(spot.box.right-spot.box.left) / float64(frame.width),
				float64(spot.box.bottom-spot.box.top) / float64(frame.height),
			}
		}
		hotspots[name] = boxes
	}

	photos := []*frame{
		marketingPhoto(t, filepath.Join("..", "..", "tools", "marketing", "photos", "photo-1.jpg")),
		marketingPhoto(t, filepath.Join("..", "..", "tools", "marketing", "photos", "photo-2.jpg")),
		marketingPhoto(t, filepath.Join("..", "..", "tools", "marketing", "photos", "photo-3.jpg")),
	}
	receiveQR := marketingQR(t, "http://192.168.1.24:8778/r/req1")
	directReceiveQR := marketingQR(t, "http://192.168.137.1:8778/r/req1")
	wifiQR := marketingQR(t, hotspotpkg.WiFiPayload("HandDrop-ABC123", "JuniperLake482"))
	now := clock()
	receiveFiles := []receiveFile{
		{Name: "IMG_2041.jpg", Size: 3412000, Type: "image/jpeg"},
		{Name: "IMG_2042.jpg", Size: 2894000, Type: "image/jpeg"},
		{Name: "IMG_2043.jpg", Size: 3102000, Type: "image/jpeg"},
	}
	received := []file{
		{ID: "IMG_2041.jpg", Name: "IMG_2041.jpg", Type: "image/jpeg", Size: 3412000, At: now.Add(-3 * time.Minute).Format(time.RFC3339)},
		{ID: "IMG_2042.jpg", Name: "IMG_2042.jpg", Type: "image/jpeg", Size: 2894000, At: now.Add(-2 * time.Minute).Format(time.RFC3339)},
		{ID: "IMG_2043.jpg", Name: "IMG_2043.jpg", Type: "image/jpeg", Size: 3102000, At: now.Add(-1 * time.Minute).Format(time.RFC3339)},
	}

	// Home: the first screen on launch.
	save("desktop-home.png", proofWindow(paneHome, false))

	// Receive waiting for the phone, with a real code.
	receive := proofWindow(paneReceive, false)
	receive.recvQR = receiveQR
	receive.receive = &request{id: "req1", expires: now.Add(4 * time.Minute), state: "open"}
	save("desktop-receive.png", receive)

	// The phone opened the code: the strip says the phone is connected.
	scanned := proofWindow(paneReceive, false)
	scanned.recvQR = receiveQR
	scanned.receive = &request{id: "req1", expires: now.Add(4 * time.Minute), state: "open", scanned: true, count: 3}
	save("desktop-receive-scanned.png", scanned)

	// The three photos landed and wait for Save.
	pending := proofWindow(paneReceive, true)
	pending.notice = ""
	pending.recvQR = receiveQR
	pending.receive = &request{
		id: "req1", expires: now.Add(4 * time.Minute), state: "pending",
		scanned: true, count: 3, files: receiveFiles, thumbs: photos,
	}
	save("desktop-receive-save.png", pending)

	// After Save: the arrivals list holds the three originals.
	done := proofWindow(paneReceive, false)
	done.state.Received = received
	done.receivedThumbs = map[string]*frame{
		"IMG_2041.jpg": photos[0],
		"IMG_2042.jpg": photos[1],
		"IMG_2043.jpg": photos[2],
	}
	done.rebuildReceivedIndexLocked()
	save("desktop-received.png", done)

	// PC to PC: nearby PCs, an incoming offer and a Beam link.
	save("desktop-pc.png", beamProofWindow(panePC, false))
	save("desktop-pc-incoming.png", beamProofWindow(paneReceive, false))
	save("desktop-beam-link.png", beamLinkProofWindow("ready"))

	// Offline: private Wi-Fi plus the HandDrop code, with real QR payloads.
	direct := proofWindow(paneDirect, false)
	direct.state.Address = "192.168.137.1:8778"
	direct.state.URL = "http://192.168.137.1:8778/"
	direct.state.Hotspot = hotspotStatus{
		Available: true, State: "on", SSID: "HandDrop-ABC123", Password: "JuniperLake482",
		Address: "192.168.137.1", Owned: true, Clients: 1,
	}
	direct.hotspotQR = wifiQR
	direct.recvQR = directReceiveQR
	direct.receive = &request{id: "req1", expires: now.Add(4 * time.Minute), state: "open"}
	save("desktop-direct.png", direct)

	// Direct-link dialog in Settings.
	link := proofWindow(paneSettings, true)
	link.notice = ""
	link.state.Address = "192.168.137.1:8778"
	link.state.URL = "http://192.168.137.1:8778/"
	link.state.Hotspot = hotspotStatus{
		Available: true, State: "on", SSID: "HandDrop-ABC123", Password: "JuniperLake482",
		Address: "192.168.137.1", Owned: true, Clients: 1,
	}
	link.hotspotQR = wifiQR
	link.recvQR = directReceiveQR
	link.hotspotPrompt = true
	save("direct-link.png", link)

	encoded, err := json.MarshalIndent(hotspots, "", "  ")
	if err != nil {
		t.Fatalf("encode hotspots: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hotspots.json"), encoded, 0o644); err != nil {
		t.Fatalf("write hotspots: %v", err)
	}
}

func marketingQR(t *testing.T, content string) *frame {
	t.Helper()
	encoded, err := qr.PNG(content, qrSize)
	if err != nil {
		t.Fatalf("encode QR %q: %v", content, err)
	}
	picture, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("decode QR %q: %v", content, err)
	}
	return toBGRA(picture, qrSize)
}

func marketingPhoto(t *testing.T, path string) *frame {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open photo %s: %v", path, err)
	}
	defer file.Close()
	picture, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("decode photo %s: %v", path, err)
	}
	return toSquareBGRA(picture, 512)
}
