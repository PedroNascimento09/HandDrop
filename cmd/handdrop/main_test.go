package main

import (
	"net"
	"strings"
	"testing"
)

func TestBannerShowsBothDoorsAndTheDestination(t *testing.T) {
	text := banner("http://127.0.0.1:8778", "http://192.168.1.20:8778", "/photos", "0.0.0.0:8778", true, "heif-convert")

	for _, want := range []string{
		"http://127.0.0.1:8778/desktop/",
		"http://192.168.1.20:8778",
		"/photos",
		"heif-convert",
		"announced with mDNS",
		"Access PIN:     set in Settings",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("banner is missing %q:\n%s", want, text)
		}
	}
}

func TestBannerIsHonestWithoutDiscoveryOrConversion(t *testing.T) {
	text := banner("http://127.0.0.1:8778", "http://192.168.1.20:8778", "/photos", "0.0.0.0:8778", false, "")
	if !strings.Contains(text, "mDNS unavailable") {
		t.Fatalf("a host without mDNS must say so:\n%s", text)
	}
	if !strings.Contains(text, "HEIC preview:   disabled") {
		t.Fatalf("no converter must be reported, not hidden:\n%s", text)
	}
}

func TestListenWithFallbackSkipsABusyPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	port := busy.Addr().(*net.TCPAddr).Port

	listener, actual, err := listenWithFallback("127.0.0.1", port)
	if err != nil {
		t.Fatalf("fallback failed: %v", err)
	}
	defer listener.Close()

	if actual == port {
		t.Fatal("the busy port was reported as taken")
	}
	if actual <= port || actual > port+9 {
		t.Fatalf("fallback used port %d, wanted one of %d..%d", actual, port+1, port+9)
	}
	if got := listener.Addr().(*net.TCPAddr).Port; got != actual {
		t.Fatalf("reported port %d does not match the listener %d", actual, got)
	}
}
