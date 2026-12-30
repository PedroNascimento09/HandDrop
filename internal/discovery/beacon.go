package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// BeaconRequest is the small datagram a PC broadcasts to ask "who is
	// here?". Replies are JSON so a field can be added later without breaking
	// older builds: unknown fields are ignored and an unknown App is skipped.
	BeaconRequest = "HANDDROP-BEACON-1?"
	beaconApp     = "HandDrop"
	beaconEvery   = 2 * time.Second
	beaconTTL     = 12 * time.Second
)

type beaconReply struct {
	App   string `json:"app"`
	ID    string `json:"id"`
	Port  int    `json:"port"`
	HTTPS bool   `json:"https"`
}

type beaconPeer struct {
	service Service
	seen    time.Time
}

// Beacon announces this PC on the local network over UDP broadcast and keeps
// the PCs that answer. Unlike mDNS it needs no Bonjour or Windows mDNS
// service, so it still finds the other PC when UDP 5353 is taken or blocked.
// The name never travels in the broadcast: Merge resolves it through
// /api/peer, the same way private mDNS announcements are resolved.
type Beacon struct {
	conn  *net.UDPConn
	port  int
	id    string
	https bool
	every time.Duration
	ttl   time.Duration

	mu    sync.Mutex
	peers map[string]beaconPeer
	stop  chan struct{}
	once  sync.Once
}

// StartBeacon binds the UDP discovery port (the same number as the HandDrop
// port; UDP and TCP do not collide) and starts asking the network for PCs.
func StartBeacon(port int, id string, https bool) (*Beacon, error) {
	if port < 1 || port > 65535 {
		return nil, errors.New("invalid discovery port")
	}
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("missing PC id")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lc := net.ListenConfig{Control: func(network, address string, c syscall.RawConn) error {
		var sockErr error
		if err := c.Control(func(fd uintptr) { sockErr = setBroadcast(fd) }); err != nil {
			return err
		}
		return sockErr
	}}
	packet, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return nil, err
	}
	conn, ok := packet.(*net.UDPConn)
	if !ok {
		packet.Close()
		return nil, errors.New("udp discovery unavailable")
	}
	b := &Beacon{
		conn: conn, port: port, id: id, https: https,
		every: beaconEvery, ttl: beaconTTL,
		peers: make(map[string]beaconPeer), stop: make(chan struct{}),
	}
	go b.loop()
	return b, nil
}

func (b *Beacon) loop() {
	go b.read()
	b.send()
	ticker := time.NewTicker(b.every)
	defer ticker.Stop()
	for {
		select {
		case <-b.stop:
			return
		case now := <-ticker.C:
			b.send()
			b.prune(now)
		}
	}
}

func (b *Beacon) read() {
	buf := make([]byte, 2048)
	for {
		n, from, err := b.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		b.handlePacket(buf[:n], from)
	}
}

// handlePacket answers a discovery question or learns a PC from its reply.
func (b *Beacon) handlePacket(data []byte, from *net.UDPAddr) {
	if from == nil {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), BeaconRequest) {
		reply, err := json.Marshal(beaconReply{App: beaconApp, ID: b.id, Port: b.port, HTTPS: b.https})
		if err == nil {
			_, _ = b.conn.WriteToUDP(reply, from)
		}
		return
	}
	var reply beaconReply
	if json.Unmarshal(data, &reply) != nil || reply.App != beaconApp || reply.ID == "" || reply.ID == b.id ||
		reply.Port < 1 || reply.Port > 65535 {
		return
	}
	ip := from.IP
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsUnspecified() || ip.IsMulticast() {
		return
	}
	scheme := "http"
	if reply.HTTPS {
		scheme = "https"
	}
	short := reply.ID
	if len(short) > 8 {
		short = short[:8]
	}
	service := Service{
		Name: "HandDrop-" + short, IP: ip.String(), Port: reply.Port,
		URL: scheme + "://" + net.JoinHostPort(ip.String(), strconv.Itoa(reply.Port)),
		ID:  reply.ID, Beam: true, Private: true, Generic: true, HTTPS: reply.HTTPS,
	}
	b.mu.Lock()
	b.peers[reply.ID] = beaconPeer{service: service, seen: time.Now()}
	b.mu.Unlock()
}

func (b *Beacon) send() {
	packet := []byte(BeaconRequest)
	sent := make(map[string]bool, 4)
	for _, ip := range broadcastTargets() {
		key := ip.String()
		if sent[key] {
			continue
		}
		sent[key] = true
		_, _ = b.conn.WriteToUDP(packet, &net.UDPAddr{IP: ip, Port: b.port})
	}
}

// broadcastTargets lists the limited broadcast plus the directed broadcast of
// every up IPv4 interface, so a PC with several adapters reaches each subnet.
func broadcastTargets() []net.IP {
	out := []net.IP{net.IPv4bcast}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok || len(ipnet.Mask) != 4 {
				continue
			}
			v4 := ipnet.IP.To4()
			if v4 == nil {
				continue
			}
			bcast := make(net.IP, 4)
			for i := 0; i < 4; i++ {
				bcast[i] = v4[i] | ^ipnet.Mask[i]
			}
			out = append(out, bcast)
		}
	}
	return out
}

func (b *Beacon) prune(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, peer := range b.peers {
		if now.Sub(peer.seen) > b.ttl {
			delete(b.peers, id)
		}
	}
}

// Services lists the PCs that answered in the last few seconds, in the same
// shape mDNS discovery returns. Their names are resolved by Merge.
func (b *Beacon) Services() []Service {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Service, 0, len(b.peers))
	for _, peer := range b.peers {
		out = append(out, peer.service)
	}
	return out
}

// Close stops the beacon and closes its socket.
func (b *Beacon) Close() {
	if b == nil {
		return
	}
	b.once.Do(func() {
		close(b.stop)
		_ = b.conn.Close()
	})
}
