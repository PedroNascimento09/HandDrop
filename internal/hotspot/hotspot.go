// Package hotspot owns the optional direct Wi-Fi path between the PC and a
// phone. It is deliberately small: the HTTP server still does the transfer,
// and the rest of HandDrop only asks whether a direct network is on and which
// address a phone can reach.
package hotspot

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// State is the human-scale lifecycle of the direct network. The UI should
// never have to understand WinRT or PowerShell states.
type State string

const (
	Off         State = "off"
	Starting    State = "starting"
	On          State = "on"
	Stopping    State = "stopping"
	Unavailable State = "unavailable"
)

// Status is safe to expose on the loopback-only state endpoint. The password
// is included because the person at the PC needs to join the phone; it is
// never included in a phone page or in a QR URL.
type Status struct {
	Available bool   `json:"available"`
	State     State  `json:"state"`
	SSID      string `json:"ssid,omitempty"`
	Password  string `json:"password,omitempty"`
	Address   string `json:"address,omitempty"`
	Clients   int    `json:"clients,omitempty"`
	// Invite is the one-line Beam link code for another PC. It carries the
	// Wi-Fi credentials and this PC's direct address; loopback state only.
	Invite string `json:"invite,omitempty"`

	Owned bool `json:"owned"`
	// Stale marks a HandDrop network left behind by a previous run. Its
	// password died with that process, so it can only be stopped (and then
	// replaced with a fresh network), never reused.
	Stale bool   `json:"stale,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Controller is the only surface the HTTP server and tests need. A fake can
// implement it without touching Windows.
type Controller interface {
	Status(ctx context.Context) (Status, error)
	Start(ctx context.Context) (Status, error)
	Stop(ctx context.Context) error
	IsDirectRequest(remoteAddr string) bool
}

// ErrUnavailable means this build/host has no supported hotspot backend.
var ErrUnavailable = errors.New("direct Wi-Fi is not available on this system")

// Credentials are generated once per direct session. They intentionally use
// only letters and digits: phone keyboards, QR codes and Windows' passphrase
// field then cannot disagree about punctuation.
type Credentials struct {
	SSID     string
	Password string
}

const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// ssidPrefix marks every network this app creates. It is the only reliable
// way to recognise our own hotspot after the process that knew its password
// is gone.
const ssidPrefix = "HandDrop-"

// IsHandDropSSID reports whether the network was created by HandDrop, either
// by this process or by a previous run that did not shut down cleanly.
func IsHandDropSSID(ssid string) bool {
	return strings.HasPrefix(strings.TrimSpace(ssid), ssidPrefix)
}

// NewCredentials returns an unguessable, easy-to-pronounce network name and a
// 16-character WPA2 password. crypto/rand can only fail if the OS entropy
// source is broken; returning an error is safer than falling back to math/rand
// for a network secret.
func NewCredentials() (Credentials, error) {
	var raw [5]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Credentials{}, err
	}
	tag := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:])
	tag = strings.ToUpper(tag[:6])
	password, err := randomPassword(16)
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{SSID: ssidPrefix + tag, Password: password}, nil
}

func randomPassword(length int) (string, error) {
	if length < 8 {
		length = 8
	}
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i := range raw {
		raw[i] = alphabet[int(raw[i])%len(alphabet)]
	}
	return string(raw), nil
}

// WiFiPayload is the standard QR payload a phone camera understands. The
// generated credentials contain no reserved punctuation, but escaping here
// keeps the function safe if an older/manual SSID is ever passed in.
func WiFiPayload(ssid, password string) string {
	escape := func(value string) string {
		replacer := strings.NewReplacer(
			`\`, `\\`,
			";", `\;`,
			",", `\,`,
			":", `\:`,
			`"`, `\"`,
		)
		return replacer.Replace(value)
	}
	return fmt.Sprintf("WIFI:T:WPA;S:%s;P:%s;H:false;;", escape(ssid), escape(password))
}

// Invite is everything a second PC needs to join this PC's private Wi-Fi and
// find it again: the network name and password, plus the host and port the
// other HandDrop listens on. It travels as one copy-paste code; it never goes
// to a third-party server.
type Invite struct {
	SSID     string
	Password string
	Host     string
	Port     int
}

const invitePrefix = "HDB1|"

// EncodeInvite turns a live direct link into the one-line code the other PC
// pastes into HandDrop. Fields cannot contain the separator or newlines.
func EncodeInvite(invite Invite) (string, error) {
	ssid := strings.TrimSpace(invite.SSID)
	password := strings.TrimSpace(invite.Password)
	host := strings.TrimSpace(invite.Host)
	clean := func(value string) bool {
		return value != "" && !strings.ContainsAny(value, "|\r\n")
	}
	if !IsHandDropSSID(ssid) || !clean(ssid) || len(password) < 8 || !clean(password) || !clean(host) {
		return "", errors.New("direct link details are incomplete")
	}
	if ip := net.ParseIP(host); ip == nil || ip.To4() == nil || !(ip.IsPrivate() || ip.IsLoopback()) {
		return "", fmt.Errorf("invalid link host %q", host)
	}
	if invite.Port < 1 || invite.Port > 65535 {
		return "", fmt.Errorf("invalid link port %d", invite.Port)
	}
	return fmt.Sprintf("%s%s|%s|%s|%d", invitePrefix, ssid, password, host, invite.Port), nil
}

// DecodeInvite parses a pasted code and rejects anything that could not have
// come from EncodeInvite. The caller still checks the host answers.
func DecodeInvite(code string) (Invite, error) {
	text := strings.TrimSpace(code)
	if !strings.HasPrefix(text, invitePrefix) {
		return Invite{}, errors.New("that is not a Beam invite code")
	}
	parts := strings.Split(strings.TrimPrefix(text, invitePrefix), "|")
	if len(parts) != 4 {
		return Invite{}, errors.New("that Beam invite code is incomplete")
	}
	port, err := strconv.Atoi(parts[3])
	if err != nil {
		return Invite{}, errors.New("that Beam invite code is incomplete")
	}
	invite := Invite{SSID: parts[0], Password: parts[1], Host: parts[2], Port: port}
	if _, err := EncodeInvite(invite); err != nil {
		return Invite{}, errors.New("that Beam invite code is not valid")
	}
	return invite, nil
}

// DirectBase builds the URL the QR code must carry while the phone is on the
// HandDrop hotspot. url.Parse validates the address without making a request.
func DirectBase(address string, port int) (string, error) {
	ip := net.ParseIP(strings.TrimSpace(address))
	if ip == nil || ip.To4() == nil || ip.IsLoopback() || !ip.IsPrivate() {
		return "", fmt.Errorf("invalid direct address %q", address)
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid port %d", port)
	}
	candidate := fmt.Sprintf("http://%s:%d", ip.String(), port)
	if _, err := url.Parse(candidate); err != nil {
		return "", err
	}
	return candidate, nil
}
