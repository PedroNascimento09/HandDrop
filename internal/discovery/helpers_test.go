package discovery

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/grandcat/zeroconf"
)

func TestUnescapeDecodesDNSSDLabels(t *testing.T) {
	cases := map[string]string{
		`plain`:              "plain",
		`Casa\032do\032João`: "Casa do João",
		`a\\b`:               `a\b`,
		`\255`:               "\xff",
		`trailing\`:          `trailing\`,
	}
	for input, want := range cases {
		if got := unescape(input); got != want {
			t.Errorf("unescape(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestToServicePrefersIPv4AndReadsTheTXTRecord(t *testing.T) {
	// Instance, HostName, Port and Text are promoted from the embedded
	// ServiceRecord, so they are assigned rather than written in a literal.
	entry := &zeroconf.ServiceEntry{
		AddrIPv4: []net.IP{net.ParseIP("192.168.1.45")},
		AddrIPv6: []net.IP{net.ParseIP("fe80::1")},
	}
	entry.Instance = `Casa\032do\032João`
	entry.HostName = "pc.local."
	entry.Port = 8778
	entry.Text = []string{"name=HandDrop", "version=0.1.2"}
	service := toService(entry)

	if service.Name != "Casa do João" {
		t.Errorf("name = %q", service.Name)
	}
	if service.IP != "192.168.1.45" {
		t.Errorf("ip = %q, want the IPv4 address a phone can reach", service.IP)
	}
	if service.Port != 8778 {
		t.Errorf("port = %d", service.Port)
	}
	if service.Version != "0.1.2" {
		t.Errorf("version = %q", service.Version)
	}
}

func TestToServiceMarksPrivateAdvertisementsForNameLookup(t *testing.T) {
	entry := &zeroconf.ServiceEntry{}
	entry.Instance = "HandDrop-abc12345"
	entry.HostName = "pc.local."
	entry.Port = 8778
	entry.Text = []string{"private=1", "id=abc12345-full-id", "version=0.1.5"}
	service := toService(entry)
	if !service.Generic {
		t.Fatal("a private advertisement was treated as a public name")
	}
	if service.Name != "HandDrop-abc12345" {
		t.Fatalf("fallback name = %q, want the opaque instance", service.Name)
	}
	if service.ID != "abc12345-full-id" {
		t.Fatalf("id = %q", service.ID)
	}
}

func TestToServiceFallsBackToIPv6AndADefaultName(t *testing.T) {
	entry := &zeroconf.ServiceEntry{AddrIPv6: []net.IP{net.ParseIP("fe80::1")}}
	entry.HostName = "pc.local."
	entry.Port = 8778
	service := toService(entry)
	if service.IP != "fe80::1" {
		t.Errorf("ip = %q, want the IPv6 address when no IPv4 was advertised", service.IP)
	}
	if service.Name != "HandDrop" {
		t.Errorf("name = %q, want a default", service.Name)
	}
}

func TestNoteKeepsDiscoveryFailuresOptional(t *testing.T) {
	if Note(nil) != "" {
		t.Fatal("a working discovery must have no note")
	}
	note := Note(errors.New("mDNS unavailable: UDP 5353 is already in use"))
	for _, want := range []string{"Automatic discovery is off", "QR", "everything else works"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note %q is missing %q", note, want)
		}
	}
}
