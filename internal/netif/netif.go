package netif

import (
	"net"
	"strings"
)

var ignored = []string{
	"docker", "veth", "br-", "vmnet", "vboxnet", "virbr", "wsl",
	"vethernet", "utun", "tun", "tap", "zt", "tailscale", "hamachi",
	"loopback", "bluetooth", "npcap", "teredo", "isatap",
}

func LANIP() string {
	if ip := defaultRouteIP(); ip != "" {
		return ip
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		if isIgnored(iface.Name) {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || !ip.IsPrivate() {
				continue
			}
			if ip.IsLinkLocalUnicast() {
				continue
			}
			return ip.String()
		}
	}

	return ""
}

// defaultRouteIP asks the OS which local address it would use for outbound
// traffic. Unlike "first private interface", this follows the Wi-Fi/Ethernet
// route instead of a dormant VPN or virtual adapter. No packet is sent.
func defaultRouteIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer conn.Close()
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || local.IP == nil {
		return ""
	}
	ip := local.IP.To4()
	if ip == nil || ip.IsLoopback() || !ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return ""
	}
	return ip.String()
}

func isIgnored(name string) bool {
	lower := strings.ToLower(name)
	for _, prefix := range ignored {
		if strings.Contains(lower, prefix) {
			return true
		}
	}
	return false
}
