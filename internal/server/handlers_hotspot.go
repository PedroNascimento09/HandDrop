package server

import (
	"context"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/connection"
	"github.com/PedroNascimento09/handdrop/internal/hotspot"
	"github.com/PedroNascimento09/handdrop/internal/qr"
)

// directProbe verifies that a freshly created direct address accepts TCP
// connections. It is an indirection so unit tests can use a fake network.
type directProbe func(ctx context.Context, address string, port int) error

// waitForDirectReachable closes the gap between "Windows assigned the
// address" and "the interface actually answers": the first connection to a
// fresh Mobile Hotspot can hang for several seconds while Windows finishes
// bringing the adapter up.
func waitForDirectReachable(ctx context.Context, address string, port int) error {
	target := net.JoinHostPort(strings.TrimSpace(address), strconv.Itoa(port))
	deadline := time.Now().Add(12 * time.Second)
	var lastErr error
	for {
		conn, err := net.DialTimeout("tcp", target, 750*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// SetHotspot attaches the platform controller. It is optional: server tests
// and non-Windows builds keep the honest unavailable state.
func (s *Server) SetHotspot(controller hotspot.Controller) {
	s.hotspotMu.Lock()
	s.hotspotCtl = controller
	s.hotspotVersion++
	s.hotspotChecked = time.Time{}
	s.hotspotRefreshing = controller != nil
	s.hotspotMu.Unlock()
	if controller != nil {
		go s.refreshHotspot(controller)
	}
}

// hotspotSnapshot is deliberately non-blocking. The first state poll after a
// cold start returns the last known status and starts one background refresh;
// spawning PowerShell on the HTTP thread would make the window look broken on
// a slow machine.
func (s *Server) hotspotSnapshot() hotspot.Status {
	s.hotspotMu.Lock()
	status := s.hotspotState
	if status.State == hotspot.On && s.directInviteCode != "" && s.directInviteSSID == status.SSID {
		status.Invite = s.directInviteCode
	}
	controller := s.hotspotCtl
	due := controller != nil && !s.hotspotRefreshing && time.Since(s.hotspotChecked) > 15*time.Second
	if due {
		s.hotspotRefreshing = true
	}
	s.hotspotMu.Unlock()
	if due {
		go s.refreshHotspot(controller)
	}
	return status
}

func (s *Server) refreshHotspot(controller hotspot.Controller) {
	s.hotspotMu.Lock()
	if s.hotspotCtl != controller {
		s.hotspotMu.Unlock()
		return
	}
	version := s.hotspotVersion
	s.hotspotMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	next, err := controller.Status(ctx)
	if err != nil {
		log.Printf("direct link status: %v", err)
		next = hotspot.Status{
			Available: false,
			State:     hotspot.Unavailable,
			Note:      "Direct Wi-Fi could not be checked on this PC.",
		}
	}

	s.hotspotMu.Lock()
	if s.hotspotCtl != controller || s.hotspotVersion != version {
		if s.hotspotCtl == controller {
			s.hotspotRefreshing = false
		}
		s.hotspotMu.Unlock()
		return
	}
	s.hotspotState = next
	s.hotspotChecked = time.Now()
	s.hotspotRefreshing = false
	s.hotspotMu.Unlock()

	// If Windows turned the network off outside HandDrop, the QR must stop
	// pointing at an address that no longer exists.
	if next.State != hotspot.On {
		s.clearDirectBase()
		s.clearDirectInvite()
		s.clearLinkPeers()
	}
}

func (s *Server) setHotspotState(next hotspot.Status) {
	s.hotspotMu.Lock()
	s.hotspotState = next
	s.hotspotChecked = time.Now()
	s.hotspotVersion++
	s.hotspotRefreshing = false
	s.hotspotMu.Unlock()
}

func (s *Server) hotspotController() hotspot.Controller {
	s.hotspotMu.Lock()
	defer s.hotspotMu.Unlock()
	return s.hotspotCtl
}

// transportForRequest labels a phone request with the network it actually
// used. A direct Wi-Fi request must never be described as an ordinary LAN
// hand-off just because both are plain HTTP.
func (s *Server) transportForRequest(r *http.Request) connection.Transport {
	controller := s.hotspotController()
	if controller != nil && controller.IsDirectRequest(r.RemoteAddr) {
		return connection.Hotspot
	}
	return connection.Local
}

func (s *Server) rememberDropTransport(id string, r *http.Request) {
	s.drops.SetTransport(id, string(s.transportForRequest(r)))
}

func (s *Server) rememberReceiveTransport(id string, r *http.Request) {
	s.inbox.SetTransport(id, string(s.transportForRequest(r)))
}

func (s *Server) handleHotspotStart(w http.ResponseWriter, r *http.Request) {
	controller := s.hotspotController()
	if controller == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"ok":      false,
			"error":   "Direct Wi-Fi is available in the Windows app.",
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}

	s.cfgMu.RLock()
	bindLAN, port := s.cfg.BindLAN, s.cfg.Port
	s.cfgMu.RUnlock()
	if !bindLAN {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":      false,
			"error":   "Phone access is off. Start HandDrop with phone access before creating a direct link.",
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	status, err := controller.Start(ctx)
	s.setHotspotState(status)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":      false,
			"error":   err.Error(),
			"hotspot": status,
		})
		return
	}
	base, err := hotspot.DirectBase(status.Address, port)
	if err != nil {
		_ = controller.Stop(context.Background())
		s.setHotspotState(hotspot.Status{Available: true, State: hotspot.Off})
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"error":   "Windows created a network without a reachable address.",
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}

	s.setDirectBase(base)
	status.Address = strings.TrimSpace(status.Address)
	invite, inviteErr := hotspot.EncodeInvite(hotspot.Invite{
		SSID: status.SSID, Password: status.Password, Host: status.Address, Port: port,
	})
	if inviteErr != nil {
		_ = controller.Stop(context.Background())
		s.clearDirectBase()
		s.setHotspotState(hotspot.Status{Available: true, State: hotspot.Off})
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"error":   "Windows created a network without a usable link invite.",
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}

	// Windows exposes the address before the interface is ready to answer.
	// Only call the link ready after a real connection to it succeeds, so the
	// first scan cannot open a page that times out.
	if s.hotspotProbe != nil {
		probeCtx, probeCancel := context.WithTimeout(r.Context(), 15*time.Second)
		probeErr := s.hotspotProbe(probeCtx, status.Address, port)
		probeCancel()
		if probeErr != nil {
			log.Printf("direct link %s did not answer: %v", status.Address, probeErr)
			_ = controller.Stop(context.Background())
			s.clearDirectBase()
			s.setHotspotState(hotspot.Status{
				Available: true,
				State:     hotspot.Off,
				Note:      "Windows created the direct link but its address did not answer.",
			})
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok":      false,
				"error":   "Windows created the direct link but its address did not answer. Try again.",
				"hotspot": s.hotspotSnapshot(),
			})
			return
		}
	}

	s.setDirectInvite(status.SSID, invite)
	status.Invite = invite
	s.setHotspotState(status)
	log.Printf("direct link on: %s (%s)", base, status.SSID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"hotspot": status,
		"url":     base,
	})
}

func (s *Server) handleHotspotStop(w http.ResponseWriter, r *http.Request) {
	controller := s.hotspotController()
	if controller == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"ok":      false,
			"error":   "Direct Wi-Fi is not available in this build.",
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	if err := controller.Stop(ctx); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":      false,
			"error":   err.Error(),
			"hotspot": s.hotspotSnapshot(),
		})
		return
	}
	next := hotspot.Status{Available: true, State: hotspot.Off}
	s.setHotspotState(next)
	s.clearDirectBase()
	s.clearDirectInvite()
	s.clearLinkPeers()
	log.Printf("direct link off")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"hotspot": next,
	})
}

func (s *Server) handleHotspotWiFiQR(w http.ResponseWriter, r *http.Request) {
	status := s.hotspotSnapshot()
	if status.State != hotspot.On || status.SSID == "" || status.Password == "" {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":      false,
			"error":   "The direct link is not ready yet.",
			"hotspot": status,
		})
		return
	}
	png, err := qr.PNG(hotspot.WiFiPayload(status.SSID, status.Password), 768)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "qr failed"})
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

// stopOwnedHotspot is called during app shutdown. It never stops a Windows
// hotspot the app did not create, but it does take down a HandDrop network
// left behind by a previous run.
func (s *Server) stopOwnedHotspot() {
	controller := s.hotspotController()
	if controller == nil {
		return
	}
	status := s.hotspotSnapshot()
	if !status.Owned && !status.Stale {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := controller.Stop(ctx); err != nil {
		log.Printf("direct link shutdown: %v", err)
		return
	}
	s.setHotspotState(hotspot.Status{Available: true, State: hotspot.Off})
}
