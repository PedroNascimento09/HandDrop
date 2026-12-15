//go:build windows

package hotspot

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed tether.ps1
var tetherScript []byte

// Manager owns the one direct network this process creates. It intentionally
// never stops a hotspot it did not start: a user may have Mobile Hotspot on
// for another device, and HandDrop is not entitled to take it down.
type Manager struct {
	opMu sync.Mutex
	mu   sync.Mutex

	status  Status
	checked time.Time
	creds   Credentials
	owned   bool
}

func New() Controller {
	return &Manager{
		status: Status{Available: false, State: Unavailable, Note: "Direct Wi-Fi needs Windows Mobile Hotspot."},
	}
}

type scriptResult struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	State   string `json:"state"`
	SSID    string `json:"ssid"`
	Clients int    `json:"clients"`
}

func (m *Manager) Status(ctx context.Context) (Status, error) {
	m.mu.Lock()
	if time.Since(m.checked) < 15*time.Second && m.status.State != Starting && m.status.State != Stopping {
		status := m.status
		m.mu.Unlock()
		return status, nil
	}
	owned := m.owned
	creds := m.creds
	m.mu.Unlock()

	result, err := runTether(ctx, "status", Credentials{})
	if err != nil {
		m.mu.Lock()
		// A status check can time out while Windows is busy. Do not turn a
		// known live network into "unavailable" (and do not make the server
		// retarget its QR) because one sidecar call was slow.
		if m.status.State == On || m.status.State == Starting || m.status.State == Stopping {
			m.status.Note = friendlyTetherError(err)
			m.checked = time.Now()
			status := m.status
			m.mu.Unlock()
			return status, nil
		}
		status := Status{Available: false, State: Unavailable, Note: friendlyTetherError(err)}
		m.status = status
		m.checked = time.Now()
		m.mu.Unlock()
		return status, nil
	}

	state := stateFromScript(result.State)
	status := Status{
		Available: true,
		State:     state,
		SSID:      result.SSID,
		Clients:   result.Clients,
		Owned:     owned,
	}
	if owned {
		status.Password = creds.Password
	}
	if state == On {
		status.Address = waitForAddress(ctx, 5*time.Second)
		if status.Address == "" {
			status.Note = "The hotspot is on, but Windows has not assigned its address yet."
		}
	}
	if state == On && !owned {
		if IsHandDropSSID(result.SSID) {
			status.Stale = true
			status.Note = "A HandDrop direct link from a previous run is still on. Stop it and create a new one."
		} else {
			status.Note = "A Windows Mobile Hotspot is already on. Turn it off before HandDrop creates its own."
		}
	}
	if state == Unavailable {
		status.Available = false
	}

	m.mu.Lock()
	// A concurrent Start/Stop owns the transitional state; otherwise an Off
	// sample is authoritative, including a hotspot the user turned off in
	// Windows Settings while HandDrop still believed it was on.
	if m.status.State != Starting && m.status.State != Stopping {
		if state != On && m.owned {
			m.owned = false
			m.creds = Credentials{}
			status.Owned = false
		}
		m.status = status
		m.checked = time.Now()
	}
	status = m.status
	m.mu.Unlock()
	return status, nil
}

func (m *Manager) Start(ctx context.Context) (Status, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	current, _ := m.Status(ctx)
	if current.State == On {
		if !current.Stale {
			//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
			return current, errors.New("A hotspot is already on. Turn it off before creating a HandDrop direct link.")
		}
		// The previous process died without stopping its own network. The
		// password died with it, so the only honest recovery is to take the
		// network down and create a fresh one with fresh credentials.
		if err := m.stopNetwork(ctx); err != nil {
			m.mu.Lock()
			m.status = current
			m.status.State = On
			m.status.Note = friendlyTetherError(err)
			m.checked = time.Now()
			m.mu.Unlock()
			return m.status, errors.New(friendlyTetherError(err))
		}
		current = Status{Available: true, State: Off}
	}
	if !current.Available {
		return current, errors.New(friendlyNote(current.Note))
	}

	creds, err := NewCredentials()
	if err != nil {
		//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
		return current, errors.New("Could not generate a private Wi-Fi password.")
	}

	m.mu.Lock()
	m.status = Status{Available: true, State: Starting, SSID: creds.SSID, Password: creds.Password}
	m.checked = time.Now()
	m.mu.Unlock()

	startCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	result, err := runTether(startCtx, "start", creds)
	if err != nil {
		m.mu.Lock()
		m.status = Status{Available: true, State: Off, Note: friendlyTetherError(err)}
		m.checked = time.Now()
		m.mu.Unlock()
		return m.status, errors.New(friendlyTetherError(err))
	}
	if stateFromScript(result.State) != On {
		// StartTetheringAsync can report success while Windows is still moving
		// through Starting. Never leave that half-started network behind: the
		// app cannot claim ownership of a state it did not reach.
		_, _ = runTether(context.Background(), "stop", Credentials{})
		m.mu.Lock()
		m.status = Status{Available: true, State: Off, Note: "Windows did not turn the hotspot on."}
		m.checked = time.Now()
		m.mu.Unlock()
		//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
		return m.status, errors.New("Windows did not turn the hotspot on.")
	}

	address := waitForAddress(startCtx, 12*time.Second)
	if address == "" {
		// Do not leave a half-configured network behind after a start that
		// cannot produce a reachable HandDrop URL.
		_, _ = runTether(context.Background(), "stop", Credentials{})
		m.mu.Lock()
		m.status = Status{Available: true, State: Off, Note: "Windows created the hotspot but did not expose its address."}
		m.checked = time.Now()
		m.mu.Unlock()
		//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
		return m.status, errors.New("Windows created the hotspot but did not expose its address.")
	}

	status := Status{
		Available: true,
		State:     On,
		SSID:      firstNonEmpty(result.SSID, creds.SSID),
		Password:  creds.Password,
		Address:   address,
		Clients:   result.Clients,
		Owned:     true,
	}
	m.mu.Lock()
	m.creds = creds
	m.owned = true
	m.status = status
	m.checked = time.Now()
	m.mu.Unlock()
	return status, nil
}

func (m *Manager) Stop(ctx context.Context) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	owned := m.owned
	was := m.status
	m.mu.Unlock()

	if !owned {
		current, _ := m.Status(ctx)
		was = current
		if current.State != On {
			return nil
		}
		if !current.Stale {
			//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
			return errors.New("This hotspot was not created by HandDrop. Turn it off in Windows Settings.")
		}
	}

	m.mu.Lock()
	m.status.State = Stopping
	m.checked = time.Now()
	m.mu.Unlock()

	if err := m.stopNetwork(ctx); err != nil {
		m.mu.Lock()
		m.status = was
		m.status.State = On
		m.status.Note = friendlyTetherError(err)
		m.checked = time.Now()
		m.mu.Unlock()
		return errors.New(friendlyTetherError(err))
	}
	return nil
}

// stopNetwork stops whatever network is on and clears ownership. The caller
// holds opMu; Start uses it to replace a stale HandDrop network, and Stop to
// take down one this process owns or one a previous run left behind.
func (m *Manager) stopNetwork(ctx context.Context) error {
	stopCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := runTether(stopCtx, "stop", Credentials{}); err != nil {
		return err
	}

	m.mu.Lock()
	m.owned = false
	m.creds = Credentials{}
	m.status = Status{Available: true, State: Off}
	m.checked = time.Now()
	m.mu.Unlock()
	return nil
}

// IsDirectRequest tells the server whether a phone request arrived through the
// hotspot instead of the ordinary LAN. The address is taken from the live
// Windows adapter, not from a client-supplied header.
func (m *Manager) IsDirectRequest(remoteAddr string) bool {
	m.mu.Lock()
	active := m.status.State == On && m.status.Address != ""
	address := m.status.Address
	m.mu.Unlock()
	if !active {
		return false
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	remote := net.ParseIP(strings.Trim(host, "[]")).To4()
	direct := net.ParseIP(address).To4()
	if remote == nil || direct == nil {
		return false
	}
	_, network, err := net.ParseCIDR(address + "/24")
	if err != nil {
		return remote.Equal(direct)
	}
	return network.Contains(remote)
}

func waitForAddress(ctx context.Context, timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	for {
		if address := directAddress(); address != "" {
			return address
		}
		if time.Now().After(deadline) {
			return ""
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// directAddress finds the Windows Wi-Fi Direct adapter. Mobile Hotspot uses
// 192.168.137.0/24 in every supported Windows version; the interface-name
// fallback covers a machine whose subnet was customised by an OEM.
func directAddress() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	fallback := ""
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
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
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if strings.HasPrefix(ip.String(), "192.168.137.") {
				return ip.String()
			}
			name := strings.ToLower(iface.Name)
			if fallback == "" && (strings.Contains(name, "local area connection") ||
				strings.Contains(name, "wi-fi direct") || strings.Contains(name, "wifi direct")) {
				fallback = ip.String()
			}
		}
	}
	return fallback
}

func runTether(ctx context.Context, action string, creds Credentials) (scriptResult, error) {
	script, err := writeScript()
	if err != nil {
		return scriptResult{}, err
	}
	defer os.RemoveAll(filepath.Dir(script))

	command := exec.CommandContext(ctx,
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-File", script,
		action,
	)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	command.Env = os.Environ()
	if action == "start" {
		command.Env = append(command.Env,
			"HANDDROP_HOTSPOT_SSID="+creds.SSID,
			"HANDDROP_HOTSPOT_PASSWORD="+creds.Password,
		)
	}
	output, err := command.CombinedOutput()
	raw := strings.TrimSpace(string(output))
	var result scriptResult
	decodeErr := json.Unmarshal([]byte(raw), &result)
	if decodeErr != nil {
		if err != nil {
			//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
			return scriptResult{}, fmt.Errorf("Windows Mobile Hotspot did not answer: %w", err)
		}
		//lint:ignore ST1005 this sentence is shown verbatim in the direct-link dialog
		return scriptResult{}, errors.New("Windows Mobile Hotspot returned an unreadable answer")
	}
	if !result.OK {
		message := strings.TrimSpace(result.Error)
		if message == "" {
			message = "Windows Mobile Hotspot could not complete the request."
		}
		return scriptResult{}, errors.New(message)
	}
	return result, nil
}

func writeScript() (string, error) {
	dir, err := os.MkdirTemp("", "handdrop-hotspot-*")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "tether.ps1")
	if err := os.WriteFile(path, tetherScript, 0o600); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return path, nil
}

func stateFromScript(value string) State {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on":
		return On
	case "off":
		return Off
	case "starting":
		return Starting
	case "stopping":
		return Stopping
	default:
		return Unavailable
	}
}

func friendlyTetherError(err error) string {
	if err == nil {
		return ""
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "already on"):
		return "A hotspot is already on. Turn it off before creating a HandDrop direct link."
	// Windows phrases this as "no network connection" from WinRT and as "the
	// system cannot find any network connection" through the PowerShell
	// bridge; both mean the same thing to the person reading it.
	case strings.Contains(lower, "no network connection"),
		strings.Contains(lower, "cannot find any network connection"),
		strings.Contains(lower, "network connection"):
		return "Connect this PC to Wi-Fi or Ethernet before creating a direct link."
	case strings.Contains(lower, "access is denied") || strings.Contains(lower, "acesso negado"):
		return "Windows did not allow the hotspot. Check Mobile Hotspot in Windows Settings."
	case strings.Contains(lower, "timeout") || errors.Is(err, context.DeadlineExceeded):
		return "Windows took too long to start the direct link. Try again."
	default:
		return "Windows could not create the direct link. Check that Wi-Fi is on and Mobile Hotspot is allowed."
	}
}

func friendlyNote(note string) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return "Direct Wi-Fi is not available on this PC."
	}
	return note
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// Join connects this PC to another HandDrop PC's private link using the
// credentials inside the invite. Windows keeps the WLAN profile, so the link
// reconnects on its own while it stays in range. The caller still has to reach
// the host's HTTP endpoint; only that proves the join really worked.
func Join(ctx context.Context, invite Invite) error {
	if !IsHandDropSSID(invite.SSID) || invite.Password == "" {
		return errors.New("that Beam invite is not valid")
	}
	profile := fmt.Sprintf(`<?xml version="1.0"?>
<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">
<name>%s</name>
<SSIDConfig><SSID><name>%s</name></SSID></SSIDConfig>
<connectionType>ESS</connectionType>
<connectionMode>manual</connectionMode>
<MSM><security><authEncryption><authentication>WPA2PSK</authentication><encryption>AES</encryption><useOneX>false</useOneX></authEncryption><sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>%s</keyMaterial></sharedKey></security></MSM>
</WLANProfile>`, xmlEscape(invite.SSID), xmlEscape(invite.SSID), xmlEscape(invite.Password))
	file, err := os.CreateTemp("", "handdrop-link-*.xml")
	if err != nil {
		return errors.New("could not prepare the Wi-Fi link")
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.WriteString(profile); err != nil {
		file.Close()
		return errors.New("could not prepare the Wi-Fi link")
	}
	if err := file.Close(); err != nil {
		return errors.New("could not prepare the Wi-Fi link")
	}

	add := exec.CommandContext(ctx, "netsh", "wlan", "add", "profile", `filename="`+name+`"`, "user=all")
	if output, err := add.CombinedOutput(); err != nil {
		return errors.New(friendlyJoinError(output, "Windows could not save the link's Wi-Fi profile"))
	}
	connect := exec.CommandContext(ctx, "netsh", "wlan", "connect", "name="+invite.SSID, "ssid="+invite.SSID)
	if output, err := connect.CombinedOutput(); err != nil {
		return errors.New(friendlyJoinError(output, "Windows could not join the link's Wi-Fi"))
	}
	return nil
}

// Leave removes the profile Join created and disconnects only when this PC is
// still on that HandDrop network, so the user's own Wi-Fi is never touched.
func Leave(ctx context.Context, ssid string) error {
	if !IsHandDropSSID(ssid) {
		return errors.New("that is not a HandDrop link")
	}
	show := exec.CommandContext(ctx, "netsh", "wlan", "show", "interfaces")
	if output, err := show.CombinedOutput(); err == nil && strings.Contains(string(output), ssid) {
		disconnect := exec.CommandContext(ctx, "netsh", "wlan", "disconnect")
		_, _ = disconnect.CombinedOutput()
	}
	remove := exec.CommandContext(ctx, "netsh", "wlan", "delete", "profile", "name="+ssid)
	if output, err := remove.CombinedOutput(); err != nil {
		text := strings.ToLower(string(output))
		if !strings.Contains(text, "not found") && !strings.Contains(text, "não") {
			return errors.New(friendlyJoinError(output, "Windows could not remove the link's Wi-Fi profile"))
		}
	}
	return nil
}

func xmlEscape(value string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(value)
}

func friendlyJoinError(output []byte, fallback string) string {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	detail := ""
	for index := len(lines) - 1; index >= 0; index-- {
		line := strings.TrimSpace(lines[index])
		if line != "" {
			detail = line
			break
		}
	}
	lower := strings.ToLower(detail)
	if strings.Contains(lower, "no wireless") || strings.Contains(lower, "wireless local area network") ||
		strings.Contains(lower, "sem rede") {
		return "No Wi-Fi adapter answered. Turn Wi-Fi on and try again."
	}
	if detail == "" {
		return fallback + ". Try again."
	}
	if len(detail) > 140 {
		detail = detail[:140]
	}
	return fallback + ": " + detail
}
