package discovery

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func TestAdvertiseAndFind(t *testing.T) {
	if testing.Short() {
		t.Skip("mDNS test skipped in short mode")
	}

	name := fmt.Sprintf("FotoShare test %d", rand.Intn(1_000_000))

	advertiser, err := Advertise(Service{
		Name:    name,
		Port:    8778,
		PIN:     "493021",
		Version: "0.3.0",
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
	if found.Version != "0.3.0" {
		t.Fatalf("unexpected version: %q", found.Version)
	}
	if found.IP == "" {
		t.Fatal("service has no address")
	}
	if found.URL != "" {
		t.Fatalf("the address must be derived from IP and port, got url TXT %q", found.URL)
	}
}

func TestStopIsIdempotent(t *testing.T) {
	advertiser, err := Advertise(Service{Name: "FotoShare stop test", Port: 8779, Version: "0.3.0"})
	if err != nil {
		t.Skipf("mDNS unavailable; skipping the stop idempotency check: %v", err)
	}

	advertiser.Stop()
	advertiser.Stop()

	var empty *Advertiser
	empty.Stop()
}
