package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/hotspot"
)

// TestBeamLinkJoinsAcrossNetworks covers the whole different-Wi-Fi door: the
// host publishes an invite, the other PC joins the private link and registers,
// both sides see each other immediately as Beam peers, and leaving clears it.
func TestBeamLinkJoinsAcrossNetworks(t *testing.T) {
	host := newHarness(t)
	receiver := newHarness(t)
	hostHTTP := httptest.NewServer(host.server.Handler())
	defer hostHTTP.Close()
	parsed, err := url.Parse(hostHTTP.URL)
	if err != nil {
		t.Fatal(err)
	}
	hostPort, _ := strconv.Atoi(parsed.Port())

	// The fake network listens on loopback so the test can reach the host's
	// join route; the invite validation is unchanged.
	host.server.cfgMu.Lock()
	host.server.cfg.Port = hostPort
	host.server.cfgMu.Unlock()
	host.server.hotspotMu.Lock()
	host.server.hotspotState = hotspot.Status{
		Available: true, State: hotspot.On, SSID: "HandDrop-TEST42",
		Password: "JuniperLake482", Address: "127.0.0.1", Owned: true,
	}
	host.server.hotspotMu.Unlock()

	invite, err := hotspot.EncodeInvite(hotspot.Invite{
		SSID: "HandDrop-TEST42", Password: "JuniperLake482", Host: "127.0.0.1", Port: hostPort,
	})
	if err != nil {
		t.Fatal(err)
	}

	joinedNetwork := false
	receiver.server.linkJoin = func(ctx context.Context, inv hotspot.Invite) error {
		if inv.SSID != "HandDrop-TEST42" || inv.Password != "JuniperLake482" || inv.Port != hostPort {
			return fmt.Errorf("unexpected invite %+v", inv)
		}
		joinedNetwork = true
		return nil
	}
	leftNetwork := false
	receiver.server.linkLeave = func(ctx context.Context, ssid string) error {
		leftNetwork = ssid == "HandDrop-TEST42"
		return nil
	}

	body, _ := json.Marshal(map[string]string{"invite": invite})
	rec := receiver.local(http.MethodPost, "/api/beam/link/join", body, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("join: %d %s", rec.Code, rec.Body.String())
	}
	if !joinedNetwork {
		t.Fatal("the invite never reached the Wi-Fi joiner")
	}

	rec = host.local(http.MethodGet, "/api/peers", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("host peers: %d %s", rec.Code, rec.Body.String())
	}
	var peersBody struct {
		Peers []map[string]any `json:"peers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &peersBody); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, peer := range peersBody.Peers {
		if peer["id"] == host.server.BeamID() {
			continue
		}
		if peer["id"] == receiver.server.BeamID() {
			found = true
			if peer["link"] != true {
				t.Fatalf("joined PC is not marked as a link peer: %v", peer)
			}
			if peer["url"] == "" || peer["ip"] == "" {
				t.Fatalf("joined PC has no address: %v", peer)
			}
		}
	}
	if !found {
		t.Fatalf("host never listed the joined PC: %s", rec.Body.String())
	}

	view := linkPeerState(t, receiver)
	foundHost := false
	for _, peer := range view.Peers {
		if peer.ID == host.server.BeamID() {
			foundHost = true
		}
	}
	if !foundHost {
		t.Fatalf("joined PC never listed the host: %+v", view.Peers)
	}

	// A wrong invite is refused before any network change.
	badBody, _ := json.Marshal(map[string]string{"invite": "HDB1|HandDrop-TEST42|wrong-password|127.0.0.1|" + strconv.Itoa(hostPort)})
	badRec := receiver.local(http.MethodPost, "/api/beam/link/join", badBody, map[string]string{"Content-Type": "application/json"})
	if badRec.Code == http.StatusOK {
		t.Fatalf("a wrong invite joined a link: %s", badRec.Body.String())
	}

	// Leaving removes the host from the local peer list and calls the WLAN
	// cleanup with the SSID that was joined.
	rec = receiver.local(http.MethodPost, "/api/beam/link/leave", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("leave: %d %s", rec.Code, rec.Body.String())
	}
	if !leftNetwork {
		t.Fatal("leaving did not clear the Wi-Fi profile")
	}
	after := linkPeerState(t, receiver)
	for _, peer := range after.Peers {
		if peer.ID == host.server.BeamID() {
			t.Fatalf("host still listed after leaving: %+v", after.Peers)
		}
	}
}

// The host rejects a registration when its link is off or the invite belongs
// to another network.
func TestBeamJoinRefusesStaleInvite(t *testing.T) {
	host := newHarness(t)
	invite, _ := hotspot.EncodeInvite(hotspot.Invite{
		SSID: "HandDrop-TEST42", Password: "JuniperLake482", Host: "192.168.137.1", Port: 8778,
	})
	body, _ := json.Marshal(map[string]any{
		"invite": invite, "id": "pc-other", "name": "Other PC", "port": 8778,
	})
	rec := host.requestFrom(http.MethodPost, "/api/beam/join", body,
		map[string]string{"Content-Type": "application/json"}, nil, "192.168.137.9:5000")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("stale invite accepted: %d %s", rec.Code, rec.Body.String())
	}
}

type linkPeerView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	IP     string `json:"ip"`
	URL    string `json:"url"`
	Link   bool   `json:"link"`
	Paired bool   `json:"paired"`
}

type linkPeerStateView struct {
	Peers []linkPeerView `json:"peers"`
	Link  *struct {
		Joined   bool   `json:"joined"`
		SSID     string `json:"ssid"`
		HostName string `json:"hostName"`
	} `json:"link"`
}

func linkPeerState(t *testing.T, h *harness) linkPeerStateView {
	t.Helper()
	rec := h.local(http.MethodGet, "/api/beam", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("beam state: %d %s", rec.Code, rec.Body.String())
	}
	var view linkPeerStateView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatalf("beam state decode: %v", err)
	}
	return view
}
