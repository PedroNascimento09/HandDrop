package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/hotspot"
)

type fakeHotspot struct {
	mu     sync.Mutex
	status hotspot.Status
	stops  int
}

func (f *fakeHotspot) Status(context.Context) (hotspot.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, nil
}

func (f *fakeHotspot) Start(context.Context) (hotspot.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = hotspot.Status{
		Available: true,
		State:     hotspot.On,
		SSID:      "HandDrop-TEST42",
		Password:  "JuniperLake482",
		Address:   "192.168.137.1",
		Owned:     true,
	}
	return f.status, nil
}

func (f *fakeHotspot) Stop(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
	f.status = hotspot.Status{Available: true, State: hotspot.Off}
	return nil
}

func (f *fakeHotspot) IsDirectRequest(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return strings.HasPrefix(host, "192.168.137.")
}

func (f *fakeHotspot) stopCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stops
}

func TestClosingTheServerStopsItsOwnHotspot(t *testing.T) {
	h := newHarness(t)
	fake := &fakeHotspot{}
	h.server.SetHotspot(fake)
	if started := h.local(http.MethodPost, "/api/hotspot/start", nil, nil); started.Code != http.StatusOK {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	if got := fake.stopCount(); got != 1 {
		t.Fatalf("close stopped the hotspot %d times, wanted once", got)
	}
}

func TestDirectHotspotPinsTheCodeAddressAndLabelsThePhone(t *testing.T) {
	h := newHarness(t)
	fake := &fakeHotspot{}
	h.server.SetHotspot(fake)

	started := h.local(http.MethodPost, "/api/hotspot/start", nil, nil)
	if started.Code != http.StatusOK {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	if got := h.server.base(); got != "http://192.168.137.1:8778" {
		t.Fatalf("base after start = %q", got)
	}

	var startBody struct {
		Hotspot hotspot.Status `json:"hotspot"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &startBody); err != nil {
		t.Fatal(err)
	}
	if !startBody.Hotspot.Owned || startBody.Hotspot.Password == "" {
		t.Fatalf("start response lost the direct credentials: %+v", startBody.Hotspot)
	}

	wifi := h.local(http.MethodGet, "/api/hotspot/wifi.png", nil, nil)
	if wifi.Code != http.StatusOK || wifi.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("Wi-Fi QR: %d %q", wifi.Code, wifi.Header().Get("Content-Type"))
	}

	created := h.local(http.MethodPost, "/api/receive", []byte("{}"), nil)
	if created.Code != http.StatusOK {
		t.Fatalf("receive: %d %s", created.Code, created.Body.String())
	}
	var receiveBody struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &receiveBody); err != nil || receiveBody.ID == "" {
		t.Fatalf("receive id: %v %s", err, created.Body.String())
	}
	scan := h.requestFrom(http.MethodPost, "/r/"+receiveBody.ID+"/scan", nil, nil, nil, "192.168.137.7:5555")
	if scan.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", scan.Code, scan.Body.String())
	}
	state := h.local(http.MethodGet, "/api/receive/"+receiveBody.ID, nil, nil)
	if state.Code != http.StatusOK {
		t.Fatalf("state: %d %s", state.Code, state.Body.String())
	}
	var stateBody struct {
		Connection struct {
			Phase     string `json:"phase"`
			Transport string `json:"transport"`
		} `json:"connection"`
	}
	if err := json.Unmarshal(state.Body.Bytes(), &stateBody); err != nil {
		t.Fatal(err)
	}
	if stateBody.Connection.Phase != "connected" || stateBody.Connection.Transport != "hotspot" {
		t.Fatalf("direct phone was labelled %+v", stateBody.Connection)
	}

	stopped := h.local(http.MethodPost, "/api/hotspot/stop", nil, nil)
	if stopped.Code != http.StatusOK {
		t.Fatalf("stop: %d %s", stopped.Code, stopped.Body.String())
	}
	if got := h.server.base(); got != "http://192.168.1.45:8778" {
		t.Fatalf("base after stop = %q", got)
	}
	if fake.stopCount() == 0 {
		t.Fatal("stop did not reach the controller")
	}
}

func TestDirectHotspotIsNotReadyUntilTheAddressAnswers(t *testing.T) {
	h := newHarness(t)
	fake := &fakeHotspot{}
	h.server.SetHotspot(fake)
	h.server.hotspotProbe = func(context.Context, string, int) error {
		return errors.New("no route")
	}

	started := h.local(http.MethodPost, "/api/hotspot/start", nil, nil)
	if started.Code != http.StatusConflict {
		t.Fatalf("start: %d %s", started.Code, started.Body.String())
	}
	if got := h.server.base(); got != "http://192.168.1.45:8778" {
		t.Fatalf("base after a failed probe = %q", got)
	}
	if fake.stopCount() != 1 {
		t.Fatalf("a failed probe left the hotspot on: stops=%d", fake.stopCount())
	}
	var body struct {
		Hotspot hotspot.Status `json:"hotspot"`
		OK      bool           `json:"ok"`
	}
	if err := json.Unmarshal(started.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.OK || body.Hotspot.State != hotspot.Off {
		t.Fatalf("failed probe response = %+v", body)
	}
}

func TestClosingTheServerStopsAStaleHandDropHotspot(t *testing.T) {
	h := newHarness(t)
	fake := &fakeHotspot{}
	fake.status = hotspot.Status{
		Available: true,
		State:     hotspot.On,
		SSID:      "HandDrop-OLD123",
		Stale:     true,
	}
	h.server.SetHotspot(fake)
	h.server.setHotspotState(fake.status)

	if err := h.server.Close(); err != nil {
		t.Fatal(err)
	}
	if got := fake.stopCount(); got != 1 {
		t.Fatalf("close stopped the stale hotspot %d times, wanted once", got)
	}
}
