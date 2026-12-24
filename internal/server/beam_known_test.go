package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/discovery"
)

// TestBeamRemembersPairedPCsOfflineAndForgetsThem checks that a paired PC
// stays listed when discovery cannot see it, that a send falls back to its
// last known address, and that Forget removes the pairing on both sides.
func TestBeamRemembersPairedPCsOfflineAndForgetsThem(t *testing.T) {
	h := newHarness(t)
	if err := h.server.beam.Remember("pc-far", "Ana PC", "http://192.168.1.50:8778", "token-1"); err != nil {
		t.Fatalf("remember: %v", err)
	}
	if _, err := h.server.beam.Issue("pc-far", "Ana PC"); err != nil {
		t.Fatalf("issue: %v", err)
	}
	h.server.SetPeers(nil)

	peers := h.server.peersPayload()
	if len(peers) != 1 {
		t.Fatalf("peers = %v, want the paired PC alone", peers)
	}
	if peers[0]["id"] != "pc-far" || peers[0]["paired"] != true || peers[0]["offline"] != true {
		t.Fatalf("offline paired peer = %v", peers[0])
	}
	if peers[0]["url"] != "http://192.168.1.50:8778" {
		t.Fatalf("url = %v, want the remembered address", peers[0]["url"])
	}
	peer, ok := h.server.findPeer("pc-far")
	if !ok || peer.URL != "http://192.168.1.50:8778" {
		t.Fatalf("findPeer fallback = %+v, %v", peer, ok)
	}

	// A discovered PC replaces the remembered entry instead of duplicating it.
	h.server.SetPeers([]discovery.Service{{ID: "pc-far", Name: "Ana PC", IP: "192.168.1.77", Port: 8778, Beam: true}})
	peers = h.server.peersPayload()
	if len(peers) != 1 {
		t.Fatalf("peers = %v, want one entry when discovery sees the PC again", peers)
	}
	if peers[0]["url"] != "http://192.168.1.77:8778" {
		t.Fatalf("url = %v, want the live address", peers[0]["url"])
	}
	if _, offline := peers[0]["offline"]; offline {
		t.Fatalf("a discovered PC must not be marked offline: %v", peers[0])
	}

	h.server.SetPeers(nil)
	body, _ := json.Marshal(map[string]string{"peerId": "pc-far"})
	headers := map[string]string{"Content-Type": "application/json"}
	rec := h.local(http.MethodPost, "/api/beam/forget", body, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("forget: %d %s", rec.Code, rec.Body.String())
	}
	if h.server.beam.Knows("pc-far") || h.server.beam.HasDevice("pc-far") {
		t.Fatal("forget must remove both sides of the pairing")
	}
	if len(h.server.peersPayload()) != 0 {
		t.Fatalf("peers after forget = %v, want none", h.server.peersPayload())
	}

	rec = h.local(http.MethodPost, "/api/beam/forget", body, headers)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second forget: %d, want 404", rec.Code)
	}
}
