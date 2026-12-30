package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/localhttp"
	"github.com/grandcat/zeroconf"
)

const ServiceType = "_handdrop._tcp"

type Service struct {
	Name    string
	Host    string
	IP      string
	Port    int
	PIN     string
	Version string
	URL     string
	// ID is the PC's stable beam identity and Beam marks a build that can
	// receive a direct PC-to-PC batch. Both are optional; older builds omit
	// them and still advertise the same service.
	ID   string
	Beam bool
	// Private keeps the person's PC name off mDNS: the service is announced
	// as an opaque HandDrop-<id> instance and the name is resolved only by
	// HandDrop clients through GET /api/peer.
	Private bool
	// Generic marks a discovered service whose name still has to be looked
	// up from its HandDrop endpoint.
	Generic bool
	// HTTPS marks a server that answers with its own self-signed TLS
	// certificate, so peers call it over https:// instead of http://.
	HTTPS bool
}

type Advertiser struct {
	server *zeroconf.Server
	info   Service
	// started anchors the grace period Stop gives the library's goroutines.
	started time.Time
	// mu serialises Stop so two callers (or a double Stop) can never race on
	// the field or on the server's own shutdown path.
	mu sync.Mutex
}

func Advertise(info Service) (*Advertiser, error) {
	// zeroconf does not report a usable error when the mDNS port is already
	// owned by another responder on Windows; it can bind the group address
	// and then send nothing. Check the real wildcard port first so callers
	// get an honest "unavailable" result instead of a silent no-op.
	if err := checkMDNSPort(); err != nil {
		return nil, fmt.Errorf("mDNS unavailable: %w", err)
	}

	instance := info.Name
	text := []string{
		"name=" + info.Name,
		"version=" + info.Version,
	}
	if info.Private {
		suffix := info.ID
		if len(suffix) > 8 {
			suffix = suffix[:8]
		}
		if suffix == "" {
			suffix = "pc"
		}
		instance = "HandDrop-" + suffix
		text = []string{
			"version=" + info.Version,
			"private=1",
		}
	}
	if info.ID != "" {
		text = append(text, "id="+info.ID)
	}
	if info.Beam {
		text = append(text, "beam=1")
	}
	if info.HTTPS {
		text = append(text, "https=1")
	}

	server, err := zeroconf.Register(instance, ServiceType, "local.", info.Port, text, nil)
	if err != nil {
		return nil, err
	}

	return &Advertiser{server: server, info: info, started: time.Now()}, nil
}

func checkMDNSPort() error {
	var ipv4Err, ipv6Err error
	for _, target := range []struct {
		network string
		ip      net.IP
	}{
		{network: "udp4", ip: net.IPv4zero},
		{network: "udp6", ip: net.IPv6unspecified},
	} {
		conn, err := net.ListenUDP(target.network, &net.UDPAddr{IP: target.ip, Port: 5353})
		if err == nil {
			return conn.Close()
		}
		if target.network == "udp4" {
			ipv4Err = err
		} else {
			ipv6Err = err
		}
	}
	return fmt.Errorf("UDP 5353 is already in use by another mDNS responder (usually Bonjour/Windows, another HandDrop instance, or a VPN) or blocked by the firewall (IPv4: %v; IPv6: %v)", ipv4Err, ipv6Err)
}

// Note turns a discovery failure into the short, human note shown in the
// window, the terminal banner and /api/state. Discovery is optional: the QR
// code and the typed address reach the same server, so the note says what
// still works and never repeats raw socket errors. The technical detail stays
// in the log.
func Note(err error) string {
	if err == nil {
		return ""
	}
	return "Automatic discovery is off on this network. Use the QR code or the typed address — everything else works."
}

func (a *Advertiser) Stop() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server == nil {
		return
	}
	// zeroconf v1.0.0 starts its receive loops and its probe in goroutines and
	// exposes no readiness signal, while Shutdown closes the sockets those
	// goroutines are still wiring up; two runs of the race detector caught the
	// library overlapping close with start in TestStopIsIdempotent. Waiting out
	// the first few milliseconds costs nothing at quit time and keeps the
	// library's own start-up out of our shutdown.
	if wait := time.Until(a.started.Add(50 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	a.server.Shutdown()
	a.server = nil
}

func Browse(ctx context.Context, wanted string) ([]Service, error) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil, err
	}

	entries := make(chan *zeroconf.ServiceEntry)
	found := make([]Service, 0, 4)
	var mu sync.Mutex

	var collector sync.WaitGroup
	collector.Add(1)
	go func() {
		defer collector.Done()
		for entry := range entries {
			service := toService(entry)
			mu.Lock()
			duplicate := false
			for _, existing := range found {
				if existing.Name == service.Name && existing.IP == service.IP && existing.Port == service.Port {
					duplicate = true
					break
				}
			}
			if !duplicate {
				found = append(found, service)
			}
			mu.Unlock()
		}
	}()

	if err := resolver.Browse(ctx, ServiceType, "local.", entries); err != nil {
		collector.Wait()
		return nil, err
	}

	<-ctx.Done()
	collector.Wait()

	// Private advertisements carry no name. HandDrop clients ask each PC
	// for it over its own HandDrop endpoint; a plain mDNS browser only ever
	// sees the opaque HandDrop-<id> instance.
	resolveNames(found)

	mu.Lock()
	defer mu.Unlock()

	if wanted == "" {
		result := make([]Service, len(found))
		copy(result, found)
		return result, nil
	}

	matches := make([]Service, 0, len(found))
	for _, service := range found {
		if strings.EqualFold(service.Name, wanted) {
			matches = append(matches, service)
		}
	}
	return matches, nil
}

func Find(timeout time.Duration, wanted string) ([]Service, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return Browse(ctx, wanted)
}

func unescape(label string) string {
	var out strings.Builder
	for i := 0; i < len(label); i++ {
		if label[i] == '\\' && i+1 < len(label) {
			if i+3 < len(label) && isDigit(label[i+1]) && isDigit(label[i+2]) && isDigit(label[i+3]) {
				// Three digits can spell a number above 255, which is not a
				// byte; those stay literal text instead of wrapping silently.
				if value, err := strconv.Atoi(label[i+1 : i+4]); err == nil && value <= 0xff {
					out.WriteByte(byte(value))
					i += 3
					continue
				}
			}
			out.WriteByte(label[i+1])
			i++
			continue
		}
		out.WriteByte(label[i])
	}
	return out.String()
}

func isDigit(value byte) bool {
	return value >= '0' && value <= '9'
}

// resolveNames fills in the display name of private HandDrop services by
// asking their /api/peer endpoint. Older builds already advertise their name,
// so they are left untouched; a failed lookup keeps the opaque instance name
// and is tried again on the next refresh.
func resolveNames(services []Service) {
	client := localhttp.Client(800 * time.Millisecond)
	var wg sync.WaitGroup
	for index := range services {
		if !services[index].Generic {
			continue
		}
		base := serviceBase(services[index])
		if base == "" {
			continue
		}
		wg.Add(1)
		go func(index int, base string) {
			defer wg.Done()
			response, err := client.Get(base + "/api/peer")
			if err != nil {
				return
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				return
			}
			var body struct {
				App  string `json:"app"`
				Name string `json:"name"`
			}
			if json.NewDecoder(response.Body).Decode(&body) != nil || body.App != "HandDrop" {
				return
			}
			name := strings.TrimSpace(body.Name)
			if name == "" || len([]rune(name)) > 64 {
				return
			}
			services[index].Name = name
			services[index].Generic = false
		}(index, base)
	}
	wg.Wait()
}

// Merge combines nearby-PC lists and keeps one entry per stable id. Entries
// from the LAN beacon are Generic: their display name is resolved through
// /api/peer here, just like private mDNS announcements. Entries already named
// by mDNS win over the beacon copy.
func Merge(lists ...[]Service) []Service {
	out := make([]Service, 0, 8)
	seen := make(map[string]bool)
	for _, list := range lists {
		for _, service := range list {
			key := service.ID
			if key == "" {
				key = service.Name + "|" + service.IP + "|" + strconv.Itoa(service.Port)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, service)
		}
	}
	resolveNames(out)
	return out
}

func serviceBase(service Service) string {
	if service.URL != "" {
		return strings.TrimRight(service.URL, "/")
	}
	if service.Port <= 0 {
		return ""
	}
	scheme := "http"
	if service.HTTPS {
		scheme = "https"
	}
	if service.IP != "" {
		return fmt.Sprintf("%s://%s:%d", scheme, service.IP, service.Port)
	}
	if host := strings.TrimSuffix(service.Host, "."); host != "" {
		return fmt.Sprintf("%s://%s:%d", scheme, host, service.Port)
	}
	return ""
}

func toService(entry *zeroconf.ServiceEntry) Service {
	service := Service{
		Host: entry.HostName,
		Port: entry.Port,
	}
	name := ""
	private := false

	switch {
	case len(entry.AddrIPv4) > 0:
		service.IP = entry.AddrIPv4[0].String()
	case len(entry.AddrIPv6) > 0:
		service.IP = entry.AddrIPv6[0].String()
	}

	for _, field := range entry.Text {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch key {
		case "pin":
			service.PIN = value
		case "version":
			service.Version = value
		case "url":
			service.URL = value
		case "id":
			service.ID = value
		case "beam":
			service.Beam = value == "1"
		case "name":
			name = value
		case "private":
			private = value == "1"
		case "https":
			service.HTTPS = value == "1"
		}
	}

	service.Name = unescape(entry.Instance)
	if private {
		service.Generic = true
	} else if service.Name == "" && name != "" {
		service.Name = name
	}
	if service.Name == "" {
		service.Name = "HandDrop"
	}

	return service
}
