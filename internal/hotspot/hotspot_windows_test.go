//go:build windows

package hotspot

import (
	"context"
	"net"
	"os"
	"testing"
	"time"
)

// This test changes the PC's Wi-Fi adapter, so it is opt-in. CI and a normal
// `go test ./...` never touch the user's network. Run it on a Windows machine
// with:
//
//	HANDDROP_HOTSPOT_TEST=1 go test ./internal/hotspot -run TestWindowsHotspot -v
func TestWindowsHotspotLifecycle(t *testing.T) {
	if os.Getenv("HANDDROP_HOTSPOT_TEST") != "1" {
		t.Skip("set HANDDROP_HOTSPOT_TEST=1 to exercise Windows Mobile Hotspot")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	manager := New()
	before, err := manager.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("before: %+v", before)
	if before.State == On {
		t.Skip("a hotspot is already on; refusing to disturb it")
	}
	started, err := manager.Start(ctx)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCancel()
		if err := manager.Stop(stopCtx); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()
	t.Logf("started: %+v", started)
	if started.State != On || !started.Owned {
		t.Fatalf("unexpected started status: %+v", started)
	}
	if started.SSID == "" || started.Password == "" || started.Address == "" {
		t.Fatalf("incomplete direct credentials: %+v", started)
	}
	if !manager.IsDirectRequest(net.JoinHostPort(started.Address, "45678")) {
		t.Fatalf("the hotspot address is not recognised as direct: %s", started.Address)
	}
	if manager.IsDirectRequest("192.0.2.10:45678") {
		t.Fatal("an unrelated address was treated as a direct phone")
	}
}

// A previous HandDrop process may die without stopping its network. The next
// process must recognise the HandDrop-* SSID as stale, take it down and create
// a fresh link instead of sending the person to Windows Settings.
func TestWindowsHotspotRecoversAStaleHandDropNetwork(t *testing.T) {
	if os.Getenv("HANDDROP_HOTSPOT_TEST") != "1" {
		t.Skip("set HANDDROP_HOTSPOT_TEST=1 to exercise Windows Mobile Hotspot")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()

	old := New()
	before, err := old.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before.State == On {
		t.Skip("a hotspot is already on; refusing to disturb it")
	}
	first, err := old.Start(ctx)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Logf("first: %+v", first)

	fresh := New()
	stale, err := fresh.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !stale.Stale || stale.Owned {
		t.Fatalf("a live HandDrop network was not reported as stale: %+v", stale)
	}

	second, err := fresh.Start(ctx)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCancel()
		if err := fresh.Stop(stopCtx); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()
	if second.State != On || !second.Owned || second.Address == "" {
		t.Fatalf("unexpected recovered status: %+v", second)
	}
	if second.SSID == first.SSID {
		t.Fatalf("the recovered network reused the old SSID %q", second.SSID)
	}
}
