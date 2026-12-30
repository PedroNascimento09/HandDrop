package discovery

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

func freeUDPPort(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port
	conn.Close()
	return port
}

// TestBeaconAnswersAndLearns covers both halves of the UDP discovery: a PC
// answers a question with who it is, and a reply from another PC becomes a
// listed service at the reply's source address. Bad and self replies are
// ignored, and a PC that stops answering leaves the list.
func TestBeaconAnswersAndLearns(t *testing.T) {
	port := freeUDPPort(t)
	beacon, err := StartBeacon(port, "self-id-123456", false)
	if err != nil {
		t.Fatalf("start beacon: %v", err)
	}
	defer beacon.Close()

	// Another PC listens for the answer to its discovery question.
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	from := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: listener.LocalAddr().(*net.UDPAddr).Port}
	beacon.handlePacket([]byte(BeaconRequest), from)
	_ = listener.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1024)
	n, _, err := listener.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("the beacon did not answer: %v", err)
	}
	var reply beaconReply
	if err := json.Unmarshal(buf[:n], &reply); err != nil {
		t.Fatalf("answer is not JSON: %v (%q)", err, buf[:n])
	}
	if reply.App != "HandDrop" || reply.ID != "self-id-123456" || reply.Port != port || reply.HTTPS {
		t.Fatalf("answer = %+v", reply)
	}

	// A reply from the other PC lists it with the address it came from.
	other, _ := json.Marshal(beaconReply{App: "HandDrop", ID: "other-pc-abcdef", Port: 8778, HTTPS: true})
	beacon.handlePacket(other, &net.UDPAddr{IP: net.IPv4(192, 168, 1, 50), Port: port})
	services := beacon.Services()
	if len(services) != 1 {
		t.Fatalf("services = %+v, want the other PC alone", services)
	}
	got := services[0]
	if got.ID != "other-pc-abcdef" || got.IP != "192.168.1.50" || got.Port != 8778 ||
		got.URL != "https://192.168.1.50:8778" || !got.Beam || !got.Generic || !got.HTTPS {
		t.Fatalf("listed PC = %+v", got)
	}

	self, _ := json.Marshal(beaconReply{App: "HandDrop", ID: "self-id-123456", Port: 8778})
	stranger, _ := json.Marshal(beaconReply{App: "SomethingElse", ID: "other-pc-zzzzzz", Port: 8778})
	beacon.handlePacket(self, &net.UDPAddr{IP: net.IPv4(192, 168, 1, 51), Port: port})
	beacon.handlePacket(stranger, &net.UDPAddr{IP: net.IPv4(192, 168, 1, 52), Port: port})
	beacon.handlePacket([]byte("not json"), &net.UDPAddr{IP: net.IPv4(192, 168, 1, 53), Port: port})
	if len(beacon.Services()) != 1 {
		t.Fatalf("bad replies were listed: %+v", beacon.Services())
	}

	beacon.mu.Lock()
	peer := beacon.peers["other-pc-abcdef"]
	peer.seen = time.Now().Add(-beaconTTL - time.Second)
	beacon.peers["other-pc-abcdef"] = peer
	beacon.mu.Unlock()
	beacon.prune(time.Now())
	if len(beacon.Services()) != 0 {
		t.Fatalf("a PC that stopped answering stayed listed: %+v", beacon.Services())
	}
}

// TestMergeKeepsOneEntryPerID makes sure the mDNS list and the beacon list do
// not double a PC that both doors found, and that the named entry wins.
func TestMergeKeepsOneEntryPerID(t *testing.T) {
	mdns := []Service{{ID: "pc-a", Name: "ANA-PC", IP: "192.168.1.31", Port: 8778, Beam: true}}
	lan := []Service{
		{ID: "pc-a", Name: "HandDrop-abcdefgh", IP: "192.168.1.31", Port: 8778, Beam: true, Generic: true},
		{ID: "pc-b", Name: "Office Desktop", IP: "192.168.1.44", Port: 8778, Beam: true},
	}
	merged := Merge(mdns, lan)
	if len(merged) != 2 {
		t.Fatalf("merged = %+v, want two PCs", merged)
	}
	for _, service := range merged {
		if service.ID == "pc-a" && service.Name != "ANA-PC" {
			t.Fatalf("the named mDNS entry lost to the beacon copy: %+v", service)
		}
	}
}
