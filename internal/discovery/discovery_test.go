package discovery

import (
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryNoteIsShortAndHuman(t *testing.T) {
	note := Note(errors.New("mDNS unavailable: UDP 5353 is already in use by another mDNS responder (IPv4: bind: Only one usage of each socket address)"))
	if Note(nil) != "" {
		t.Fatalf("a working discovery must have no note, got %q", Note(nil))
	}
	for _, want := range []string{"Automatic discovery is off", "QR code", "typed address", "everything else works"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note is missing %q: %s", want, note)
		}
	}
	for _, raw := range []string{"UDP 5353", "mDNS", "IPv4", "bind:", "responder"} {
		if strings.Contains(note, raw) {
			t.Fatalf("the note repeats raw socket detail %q: %s", raw, note)
		}
	}
	if strings.ContainsAny(note, "\n\r") {
		t.Fatalf("the note must be one line: %q", note)
	}
}

func TestAdvertiseAndFind(t *testing.T) {
	if testing.Short() {
		t.Skip("mDNS test skipped in short mode")
	}

	name := fmt.Sprintf("HandDrop test %d", rand.Intn(1_000_000))

	advertiser, err := Advertise(Service{
		Name:    name,
		Port:    8778,
		PIN:     "493021",
		Version: "0.1.0",
		URL:     "http://127.0.0.1:8778",
	})
	if err != nil {
		t.Skipf("mDNS unavailable; skipping the real advertise-then-discover round trip: %v", err)
	}
	defer advertiser.Stop()

	time.Sleep(250 * time.Millisecond)

	services, err := Find(4*time.Second, name)
	if err != nil {
		t.Fatalf("browse: %v", err)
	}
	if len(services) == 0 {
		t.Fatal("service was advertised but not found")
	}

	found := services[0]
	if found.Port != 8778 {
		t.Fatalf("unexpected port: %d", found.Port)
	}
	if found.PIN != "" {
		t.Fatalf("the Access PIN must never be advertised over mDNS, got %q", found.PIN)
	}
	if found.Version != "0.1.0" {
		t.Fatalf("unexpected version: %q", found.Version)
	}
	if found.IP == "" {
		t.Fatal("service has no address")
	}
	if found.URL != "" {
		t.Fatalf("the address must be derived from IP and port, got url TXT %q", found.URL)
	}
}

func TestResolveNamesAsksOnlyHandDropPeers(t *testing.T) {
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/peer" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"app":"HandDrop","id":"abc","name":"Sala de Estar"}`)
	}))
	defer peer.Close()
	parsed, _ := url.Parse(peer.URL)
	port, _ := strconv.Atoi(parsed.Port())

	services := []Service{
		{Name: "HandDrop-abc12345", IP: parsed.Hostname(), Port: port, Generic: true},
		{Name: "Old PC", IP: parsed.Hostname(), Port: port},
	}
	resolveNames(services)
	if services[0].Name != "Sala de Estar" {
		t.Fatalf("private service name = %q", services[0].Name)
	}
	if services[1].Name != "Old PC" {
		t.Fatalf("a public service was rewritten to %q", services[1].Name)
	}

	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"app":"Other","name":"Not HandDrop"}`)
	}))
	defer rogue.Close()
	parsed, _ = url.Parse(rogue.URL)
	port, _ = strconv.Atoi(parsed.Port())
	other := []Service{{Name: "HandDrop-zzz", Host: "pc.local.", IP: net.ParseIP("127.0.0.1").String(), Port: port, Generic: true}}
	other[0].IP = parsed.Hostname()
	resolveNames(other)
	if other[0].Name != "HandDrop-zzz" {
		t.Fatalf("a non-HandDrop answer changed the name to %q", other[0].Name)
	}
}

func TestStopIsIdempotent(t *testing.T) {
	advertiser, err := Advertise(Service{Name: "HandDrop stop test", Port: 8779, Version: "0.1.0"})
	if err != nil {
		t.Skipf("mDNS unavailable; skipping the stop idempotency check: %v", err)
	}

	advertiser.Stop()
	advertiser.Stop()

	var empty *Advertiser
	empty.Stop()
}
