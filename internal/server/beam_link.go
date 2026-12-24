// Beam link: PC-to-PC over a private Wi-Fi created by one of the PCs.
//
// The host starts the existing Windows direct link, then copies one invite
// code. The other PC pastes that code in HandDrop; HandDrop joins the private
// Wi-Fi and registers itself with the host. From there the normal Beam paths
// run over that network, with no internet and no third-party relay.

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/hotspot"
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

type beamLinkUpstream struct {
	SSID string
	Host string
	URL  string
	ID   string
	Name string
	Port int
}

type linkRegistration struct {
	OK    bool   `json:"ok"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Error string `json:"error"`
}

// setDirectInvite remembers the invite for the live owned hotspot. The code is
// rebuilt on every start and never written to disk.
func (s *Server) setDirectInvite(ssid, code string) {
	s.hotspotMu.Lock()
	s.directInviteSSID = ssid
	s.directInviteCode = code
	s.hotspotMu.Unlock()
}

func (s *Server) clearDirectInvite() {
	s.hotspotMu.Lock()
	s.directInviteSSID = ""
	s.directInviteCode = ""
	s.hotspotMu.Unlock()
}

func (s *Server) clearLinkPeers() {
	s.linkMu.Lock()
	s.linkPeers = make(map[string]discovery.Service)
	s.linkMu.Unlock()
}

// linkServices returns the PCs known through a Beam link: the ones that joined
// this PC's hotspot, then the host this PC joined, if any.
func (s *Server) linkServices() []discovery.Service {
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	out := make([]discovery.Service, 0, len(s.linkPeers)+1)
	for _, peer := range s.linkPeers {
		out = append(out, peer)
	}
	if up := s.linkUpstream; up != nil && up.ID != "" && up.URL != "" {
		out = append(out, discovery.Service{
			ID: up.ID, Name: up.Name, Host: up.Name, IP: up.Host, Port: up.Port, URL: up.URL, Beam: true,
		})
	}
	return out
}

// beamLinkPayload is the local window's view of a joined link.
func (s *Server) beamLinkPayload() map[string]any {
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	if s.linkUpstream == nil {
		return nil
	}
	return map[string]any{
		"joined":   true,
		"ssid":     s.linkUpstream.SSID,
		"hostName": s.linkUpstream.Name,
		"hostUrl":  s.linkUpstream.URL,
	}
}

// handleBeamJoin is the host side of a Beam link. A PC that joined the private
// Wi-Fi registers itself with the invite code; the host checks the code against
// its live hotspot before accepting the peer. Nothing can be saved until the
// host accepts a beam offer, exactly as on a normal LAN.
func (s *Server) handleBeamJoin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Invite string `json:"invite"`
		ID     string `json:"id"`
		Name   string `json:"name"`
		Port   int    `json:"port"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	invite, err := hotspot.DecodeInvite(body.Invite)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "that Beam invite is not valid"})
		return
	}
	status := s.hotspotSnapshot()
	s.cfgMu.RLock()
	port := s.cfg.Port
	s.cfgMu.RUnlock()
	if status.State != hotspot.On || !status.Owned || invite.SSID != status.SSID ||
		invite.Password != status.Password || invite.Host != status.Address || invite.Port != port {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "this link is closed or the invite is out of date"})
		return
	}
	id := strings.TrimSpace(body.ID)
	name := strings.TrimSpace(body.Name)
	if id == "" || len(id) > 128 || id == s.beam.ID() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid PC identity"})
		return
	}
	if name == "" {
		name = "HandDrop PC"
	}
	if runes := []rune(name); len(runes) > 64 {
		name = string(runes[:64])
	}
	if body.Port < 1 || body.Port > 65535 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid PC port"})
		return
	}
	remote, _, splitErr := net.SplitHostPort(r.RemoteAddr)
	if splitErr != nil {
		remote = r.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(remote))
	if ip == nil || ip.IsUnspecified() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid PC address"})
		return
	}
	ipText := ip.String()
	if v4 := ip.To4(); v4 != nil {
		ipText = v4.String()
	}
	peer := discovery.Service{
		ID: id, Name: name, Host: name, IP: ipText, Port: body.Port,
		URL: s.scheme() + "://" + net.JoinHostPort(ipText, strconv.Itoa(body.Port)), Beam: true,
	}
	s.linkMu.Lock()
	if s.linkPeers == nil {
		s.linkPeers = make(map[string]discovery.Service)
	}
	if _, exists := s.linkPeers[id]; !exists && len(s.linkPeers) >= 32 {
		s.linkMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "this link already has too many PCs"})
		return
	}
	s.linkPeers[id] = peer
	s.linkMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"id":   s.beam.ID(),
		"name": s.session.Name(),
		"url":  s.scheme() + "://" + net.JoinHostPort(status.Address, strconv.Itoa(port)),
	})
}

// probeHostBase picks the scheme of the PC that owns a Beam link. The host
// may serve plain HTTP or its own self-signed HTTPS; both are tried on the
// public health route and HTTP is the fallback.
func probeHostBase(client *http.Client, host string, port int) string {
	for _, scheme := range []string{"https", "http"} {
		base := scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port))
		response, err := client.Get(base + "/health")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return base
			}
		}
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}

// handleBeamLinkJoin is the receiver side: join the Wi-Fi named in the invite,
// then register with the host until it answers. A join only reports success
// after both steps work, so the new PC is visible in Send immediately.
func (s *Server) handleBeamLinkJoin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Invite string `json:"invite"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	invite, err := hotspot.DecodeInvite(body.Invite)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.linkMu.Lock()
	if s.linkJoining {
		s.linkMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "HandDrop is already joining a link"})
		return
	}
	s.linkJoining = true
	join := s.linkJoin
	s.linkMu.Unlock()
	if join == nil {
		join = hotspot.Join
	}
	defer func() {
		s.linkMu.Lock()
		s.linkJoining = false
		s.linkMu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	if err := join(ctx, invite); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": friendlyLinkError(err)})
		return
	}

	s.cfgMu.RLock()
	localPort := s.cfg.Port
	s.cfgMu.RUnlock()
	client := localhttp.Client(4 * time.Second)
	hostBase := probeHostBase(client, invite.Host, invite.Port)
	payload, _ := json.Marshal(map[string]any{
		"invite": body.Invite, "id": s.beam.ID(), "name": s.session.Name(), "port": localPort,
	})
	deadline := time.Now().Add(24 * time.Second)
	var lastProblem string
	for {
		var registered linkRegistration
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodPost, hostBase+"/api/beam/join", bytes.NewReader(payload))
		if requestErr == nil {
			request.Header.Set("Content-Type", "application/json")
			// codeql[go/request-forgery]
			response, callErr := client.Do(request)
			if callErr == nil {
				_ = json.NewDecoder(http.MaxBytesReader(nil, response.Body, 16<<10)).Decode(&registered)
				response.Body.Close()
				if response.StatusCode == http.StatusOK && registered.OK && registered.ID != "" {
					if registered.Name == "" {
						registered.Name = "HandDrop PC"
					}
					s.linkMu.Lock()
					s.linkUpstream = &beamLinkUpstream{
						SSID: invite.SSID, Host: invite.Host, URL: hostBase,
						ID: registered.ID, Name: registered.Name, Port: invite.Port,
					}
					link := s.beamLinkPayloadLocked()
					s.linkMu.Unlock()
					writeJSON(w, http.StatusOK, map[string]any{
						"ok":   true,
						"host": map[string]any{"id": registered.ID, "name": registered.Name, "url": hostBase},
						"link": link,
					})
					return
				}
				if registered.Error != "" {
					lastProblem = registered.Error
					if response.StatusCode == http.StatusForbidden {
						break
					}
				}
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(450 * time.Millisecond):
		}
	}
	if lastProblem != "" {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": lastProblem})
		return
	}
	writeJSON(w, http.StatusGatewayTimeout, map[string]any{
		"ok":    false,
		"error": "The other PC did not answer on the link. Check that its Beam link is still on and try again.",
	})
}

func (s *Server) beamLinkPayloadLocked() map[string]any {
	if s.linkUpstream == nil {
		return nil
	}
	return map[string]any{
		"joined":   true,
		"ssid":     s.linkUpstream.SSID,
		"hostName": s.linkUpstream.Name,
		"hostUrl":  s.linkUpstream.URL,
	}
}

func friendlyLinkError(err error) string {
	if err == nil {
		return ""
	}
	text := strings.TrimSpace(err.Error())
	if text == "" || strings.Contains(text, "context deadline exceeded") || strings.Contains(text, "context canceled") {
		return "The link took too long to join. Try again."
	}
	return text
}

// handleBeamLinkLeave disconnects this PC from the joined link and removes the
// Wi-Fi profile HandDrop created. A failed Windows call leaves the link state
// intact so the user can retry.
func (s *Server) handleBeamLinkLeave(w http.ResponseWriter, r *http.Request) {
	s.linkMu.Lock()
	up := s.linkUpstream
	leave := s.linkLeave
	s.linkMu.Unlock()
	if up == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if leave == nil {
		leave = hotspot.Leave
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := leave(ctx, up.SSID); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": friendlyLinkError(err)})
		return
	}
	s.linkMu.Lock()
	s.linkUpstream = nil
	s.linkMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
