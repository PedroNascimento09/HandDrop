package netif

import (
	"net"
	"testing"
)

func TestIsIgnoredSkipsVirtualAndTunnelAdapters(t *testing.T) {
	cases := map[string]bool{
		"Docker0":                     true,
		"vEthernet (WSL (Hyper-V))":   true,
		"Tailscale":                   true,
		"utun3":                       true,
		"tun0":                        true,
		"Loopback Pseudo-Interface 1": true,
		"vboxnet0":                    true,
		"Wi-Fi":                       false,
		"Ethernet":                    false,
		"en0":                         false,
		"wlan0":                       false,
	}
	for name, want := range cases {
		if got := isIgnored(name); got != want {
			t.Errorf("isIgnored(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestLANIPIsAlwaysAPhoneReachableAddress is the property that matters: the
// address that ends up inside the QR must be a private IPv4 the phone can dial
// on the same network, or empty so the caller falls back to 127.0.0.1. A
// regression that returns a VPN, loopback or link-local address would only be
// noticed by a user whose phone silently cannot connect.
func TestLANIPIsAlwaysAPhoneReachableAddress(t *testing.T) {
	ip := LANIP()
	if ip == "" {
		t.Skip("this host has no private IPv4 address")
	}
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.To4() == nil {
		t.Fatalf("LANIP returned %q, which is not an IPv4 address", ip)
	}
	if parsed.IsLoopback() {
		t.Fatalf("LANIP returned the loopback address %q", ip)
	}
	if parsed.IsLinkLocalUnicast() {
		t.Fatalf("LANIP returned the link-local address %q", ip)
	}
	if !parsed.IsPrivate() {
		t.Fatalf("LANIP returned the public address %q", ip)
	}
	if isIgnored(ip) {
		t.Fatalf("LANIP returned an address that is ignored by name: %q", ip)
	}
}
