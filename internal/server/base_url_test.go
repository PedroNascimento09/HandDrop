package server

import (
	"net/url"
	"strings"
	"testing"
)

func TestPhoneURLCarriesTheSessionToken(t *testing.T) {
	h := newHarness(t)
	h.server.SetBaseURL("http://192.168.1.50:8778/")

	got := h.server.PhoneURL()
	const prefix = "http://192.168.1.50:8778/?t="
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("PhoneURL = %q, want the %s prefix", got, prefix)
	}
	if token := strings.TrimPrefix(got, prefix); token != url.QueryEscape(h.sess.Token()) {
		t.Fatalf("PhoneURL token = %q, want the session token", token)
	}
}

func TestSetBaseURLIgnoresEmptyAddresses(t *testing.T) {
	h := newHarness(t)
	h.server.SetBaseURL("http://192.168.1.50:8778")
	before := h.server.PhoneURL()

	h.server.SetBaseURL("   ")
	if got := h.server.PhoneURL(); got != before {
		t.Fatalf("a blank address replaced the working one: %q", got)
	}
}

func TestSetBaseURLTrimsTheTrailingSlash(t *testing.T) {
	h := newHarness(t)
	h.server.SetBaseURL("  http://192.168.1.51:8778///  ")

	got := h.server.PhoneURL()
	if !strings.HasPrefix(got, "http://192.168.1.51:8778/?t=") {
		t.Fatalf("PhoneURL = %q, want one trimmed address", got)
	}
}

func TestDirectLinkPinsTheQRAddressUntilItStops(t *testing.T) {
	h := newHarness(t)
	h.server.SetBaseURL("http://192.168.1.50:8778")
	if h.server.HotspotActive() {
		t.Fatal("the direct link starts inactive")
	}

	h.server.setDirectBase("http://10.42.0.1:8778")
	if !h.server.HotspotActive() {
		t.Fatal("a direct link did not report itself active")
	}
	if got := h.server.PhoneURL(); !strings.HasPrefix(got, "http://10.42.0.1:8778/?t=") {
		t.Fatalf("the QR did not use the direct link: %q", got)
	}

	// The network watcher keeps updating the LAN address while a phone is
	// joining the direct link. It must not overwrite the pinned one.
	h.server.SetBaseURL("http://192.168.1.99:8778")
	if !h.server.HotspotActive() {
		t.Fatal("a LAN update cancelled the direct link")
	}
	if got := h.server.PhoneURL(); !strings.HasPrefix(got, "http://10.42.0.1:8778/?t=") {
		t.Fatalf("a LAN update overwrote the direct link: %q", got)
	}

	// Once the link stops, the next code goes back to the LAN address the
	// watcher kept up to date in the meantime.
	h.server.clearDirectBase()
	if h.server.HotspotActive() {
		t.Fatal("the direct link stayed active after it stopped")
	}
	if got := h.server.PhoneURL(); !strings.HasPrefix(got, "http://192.168.1.99:8778/?t=") {
		t.Fatalf("the QR did not return to the LAN address: %q", got)
	}
}

func TestHotkeySuspenderIsOptional(t *testing.T) {
	h := newHarness(t)

	// Browser-only builds never wire a suspender, and a settings save must
	// not panic because of it.
	h.server.suspendHotkeys(true)

	var paused []bool
	h.server.SetHotkeySuspender(func(p bool) { paused = append(paused, p) })
	h.server.suspendHotkeys(true)
	h.server.suspendHotkeys(false)

	if len(paused) != 2 {
		t.Fatalf("the suspender ran %d times, want 2", len(paused))
	}
	if !paused[0] || paused[1] {
		t.Fatalf("suspender calls = %v, want [true false]", paused)
	}
}
