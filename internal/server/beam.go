// PC to PC: nearby discovery, one-click beam and its receiving door.
//
// A sender offers a batch to a paired HandDrop and streams every original
// straight into the receiver's staging folder. The receiver applies the same
// Save rules as a phone batch: folder, ZIP preference, duplicate check,
// Received list and history. Nothing travels through a third party.

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/localhttp"
)

const (
	beamAcceptWait = 3 * time.Minute
	beamPollEvery  = 400 * time.Millisecond
)

// outboundBeam is the sending PC's view of one delivery.
type outboundBeam struct {
	ID       string `json:"id"`
	DropID   string `json:"dropId"`
	PeerID   string `json:"peerId"`
	PeerName string `json:"peerName"`
	State    string `json:"state"`
	Sent     int64  `json:"sent"`
	Total    int64  `json:"total"`
	Error    string `json:"error,omitempty"`
}

// beamOfferReply is the receiving PC's answer to a new offer.
type beamOfferReply struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error"`
	ID       string `json:"id"`
	Accepted bool   `json:"accepted"`
	E2E      string `json:"e2e"`
	Eph      string `json:"eph"`
	Nonce    string `json:"nonce"`
	AuthAck  string `json:"authAck"`
}

// SetBeamStore replaces the in-memory beam store with the persisted one.
func (s *Server) SetBeamStore(store *beam.Store) {
	if store != nil {
		s.beam = store
	}
}

// BeamID is this PC's stable identity for nearby PC pairing.
func (s *Server) BeamID() string {
	return s.beam.ID()
}

// SetPeerFinder installs the nearby-PC lookup (mDNS in production).
func (s *Server) SetPeerFinder(finder func() ([]discovery.Service, error)) {
	s.peersMu.Lock()
	s.peerFinder = finder
	s.peersMu.Unlock()
}

// SetPeers publishes a fixed peer list. Tests use it instead of mDNS.
func (s *Server) SetPeers(peers []discovery.Service) {
	s.peersMu.Lock()
	s.peers = append([]discovery.Service(nil), peers...)
	s.peersMu.Unlock()
}

// WatchPeers keeps the nearby PC list fresh in the background. It asks once
// a second and never overlaps two lookups, so a PC that opens HandDrop shows
// up within a moment instead of waiting for the next slow mDNS round.
func (s *Server) WatchPeers(ctx context.Context) {
	s.peersMu.RLock()
	finder := s.peerFinder
	s.peersMu.RUnlock()
	if finder == nil {
		return
	}
	var running atomic.Bool
	refresh := func() {
		found, err := finder()
		if err != nil {
			return
		}
		s.peersMu.Lock()
		s.peers = found
		s.peersMu.Unlock()
	}
	schedule := func() {
		if !running.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer running.Store(false)
			refresh()
		}()
	}
	schedule()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			schedule()
		}
	}
}

func beamURL(service discovery.Service) string {
	if service.URL != "" {
		return strings.TrimRight(service.URL, "/")
	}
	if service.IP == "" || service.Port <= 0 {
		return ""
	}
	scheme := "http"
	if service.HTTPS {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s:%d", scheme, service.IP, service.Port)
}

func peerIP(peer discovery.Service, base string) string {
	if peer.IP != "" {
		return peer.IP
	}
	if parsed, err := url.Parse(base); err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	return strings.TrimSuffix(peer.Host, ".")
}

func (s *Server) peersPayload() []map[string]any {
	s.peersMu.RLock()
	mdns := append([]discovery.Service(nil), s.peers...)
	s.peersMu.RUnlock()
	linked := s.linkServices()
	peers := make([]discovery.Service, 0, len(linked)+len(mdns))
	peers = append(peers, linked...)
	peers = append(peers, mdns...)
	linkIDs := make(map[string]bool, len(linked))
	for _, peer := range linked {
		linkIDs[peer.ID] = true
	}
	type listedPeer struct {
		service discovery.Service
		base    string
		paired  bool
		link    bool
		manual  bool
		offline bool
	}
	listed := make([]listedPeer, 0, len(peers))
	seen := make(map[string]bool, len(peers))
	for _, peer := range peers {
		if peer.ID == "" || peer.ID == s.beam.ID() || !peer.Beam {
			continue
		}
		base := beamURL(peer)
		if base == "" {
			continue
		}
		// One PC can answer on Wi-Fi and Ethernet with the same stable id;
		// list it once, because sending to it lands on the same PC anyway.
		if seen[peer.ID] {
			continue
		}
		seen[peer.ID] = true
		listed = append(listed, listedPeer{service: peer, base: base, paired: s.beam.Knows(peer.ID), link: linkIDs[peer.ID]})
	}
	// A paired PC that discovery cannot see right now stays in the list with
	// its last known address, so a send can still try it.
	for _, known := range s.beam.KnownPeers() {
		if known.PeerID == "" || known.URL == "" || seen[known.PeerID] {
			continue
		}
		seen[known.PeerID] = true
		base := strings.TrimRight(known.URL, "/")
		listed = append(listed, listedPeer{
			service: discovery.Service{ID: known.PeerID, Name: known.Name, URL: base, Beam: true},
			base:    base,
			paired:  true,
			offline: true,
		})
	}
	// PCs added by address stay pickable even when discovery is off or cannot
	// see them, which is the way in on networks where mDNS is blocked.
	for _, m := range s.beam.ManualPeers() {
		if m.PeerID == "" || m.URL == "" || seen[m.PeerID] {
			continue
		}
		seen[m.PeerID] = true
		base := strings.TrimRight(m.URL, "/")
		listed = append(listed, listedPeer{
			service: discovery.Service{ID: m.PeerID, Name: m.Name, URL: base, Beam: true},
			base:    base,
			paired:  s.beam.Knows(m.PeerID),
			manual:  true,
		})
	}
	sort.SliceStable(listed, func(i, j int) bool {
		if listed[i].paired != listed[j].paired {
			return listed[i].paired
		}
		left, right := strings.ToLower(listed[i].service.Name), strings.ToLower(listed[j].service.Name)
		if left != right {
			return left < right
		}
		return peerIP(listed[i].service, listed[i].base) < peerIP(listed[j].service, listed[j].base)
	})
	out := make([]map[string]any, 0, len(listed))
	for _, item := range listed {
		entry := map[string]any{
			"id":     item.service.ID,
			"name":   item.service.Name,
			"ip":     peerIP(item.service, item.base),
			"url":    item.base,
			"paired": item.paired,
		}
		if item.link {
			entry["link"] = true
		}
		if item.manual {
			entry["manual"] = true
		}
		if item.offline {
			entry["offline"] = true
		}
		out = append(out, entry)
	}
	return out
}

func (s *Server) findPeer(id string) (discovery.Service, bool) {
	for _, peer := range s.linkServices() {
		if peer.ID == id && peer.Beam && beamURL(peer) != "" {
			return peer, true
		}
	}
	s.peersMu.RLock()
	defer s.peersMu.RUnlock()
	for _, peer := range s.peers {
		if peer.ID == id && peer.Beam && beamURL(peer) != "" {
			return peer, true
		}
	}
	// Discovery may be off or the PC may be on another network segment: try
	// the last address it answered on before giving up.
	if known, ok := s.beam.Known(id); ok && known.URL != "" {
		base := strings.TrimRight(known.URL, "/")
		return discovery.Service{ID: known.PeerID, Name: known.Name, URL: base, Beam: true}, true
	}
	for _, m := range s.beam.ManualPeers() {
		if m.PeerID == id && m.URL != "" {
			base := strings.TrimRight(m.URL, "/")
			return discovery.Service{ID: m.PeerID, Name: m.Name, URL: base, Beam: true}, true
		}
	}
	return discovery.Service{}, false
}

// handleBeamForget drops a paired PC on this PC's side. The next send to it
// asks for one Accept click again.
func (s *Server) handleBeamForget(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PeerID string `json:"peerId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	if !s.beam.Forget(body.PeerID) {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "that PC is not paired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "peers": s.peersPayload()})
}

func (s *Server) handlePeers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"self":  s.beam.ID(),
		"peers": s.peersPayload(),
	})
}

// peerAddressCandidates turns what a person copied (an IP, host, host:port or
// full URL) into the base URLs worth probing. A missing port means the same
// HandDrop port this PC uses, which is what most pairs share.
func (s *Server) peerAddressCandidates(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n<>\"'\\") {
		return nil, errors.New("paste the other PC's address, like 192.168.1.20:8778")
	}
	scheme, rest := "", raw
	if strings.Contains(raw, "://") {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
			(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.User != nil {
			return nil, errors.New("that is not a PC address")
		}
		scheme, rest = parsed.Scheme, parsed.Host
	}
	if strings.ContainsAny(rest, "/?#@\\ \t\r\n") {
		return nil, errors.New("that is not a PC address")
	}
	host, port := rest, ""
	if ip := net.ParseIP(rest); ip != nil {
		host = rest
	} else if h, p, err := net.SplitHostPort(rest); err == nil {
		host, port = h, p
	} else if strings.Count(rest, ":") > 0 {
		return nil, errors.New("that is not a PC address")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("that is not a PC address")
	}
	if port == "" {
		s.cfgMu.RLock()
		port = strconv.Itoa(s.cfg.Port)
		s.cfgMu.RUnlock()
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return nil, errors.New("that is not a PC port")
	}
	address := net.JoinHostPort(host, port)
	if scheme != "" {
		return []string{scheme + "://" + address}, nil
	}
	return []string{"http://" + address, "https://" + address}, nil
}

// probePeerBase asks one candidate address who it is. Only a HandDrop PC
// answers /api/peer with app=HandDrop, so a random web server is refused.
func probePeerBase(candidates []string) (string, string, string, error) {
	client := localhttp.Client(4 * time.Second)
	for _, base := range candidates {
		response, err := client.Get(base + "/api/peer")
		if err != nil {
			continue
		}
		var body struct {
			App  string `json:"app"`
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || body.App != "HandDrop" || strings.TrimSpace(body.ID) == "" {
			continue
		}
		return base, strings.TrimSpace(body.ID), strings.TrimSpace(body.Name), nil
	}
	return "", "", "", errors.New("no HandDrop PC answered at that address. Check the address and that HandDrop is open on that PC")
}

// handlePeersAdd adds a PC by the address the person copied. The PC is probed
// first, so a typo or a different app never becomes a dead row in the list.
func (s *Server) handlePeersAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	candidates, err := s.peerAddressCandidates(body.Address)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	base, id, name, err := probePeerBase(candidates)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if id == s.beam.ID() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "that is this PC. Add the other PC's address."})
		return
	}
	if name == "" {
		name = "HandDrop PC"
	}
	if err := s.beam.AddManual(id, name, base); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save that PC"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "id": id, "name": name, "url": base, "peers": s.peersPayload(),
	})
}

// beamOffersPayload lists incoming offers for the local window. No pairing
// token or upload secret ever appears here.
func (s *Server) beamOffersPayload() []map[string]any {
	offers := s.beam.Open()
	out := make([]map[string]any, 0, len(offers))
	for _, offer := range offers {
		files := make([]map[string]any, 0, len(offer.Files))
		for _, file := range offer.Files {
			files = append(files, map[string]any{"name": file.Name, "size": file.Size, "type": file.Type, "rel": file.Rel})
		}
		out = append(out, map[string]any{
			"id":        offer.ID,
			"fromName":  offer.FromName,
			"fromId":    offer.FromID,
			"state":     offer.State,
			"count":     len(offer.Files),
			"total":     offer.Total,
			"files":     files,
			"expiresAt": offer.ExpiresAt,
		})
	}
	return out
}

func (s *Server) beamOutboundPayload() []outboundBeam {
	s.beamMu.Lock()
	defer s.beamMu.Unlock()
	out := make([]outboundBeam, 0, len(s.outbound))
	for _, item := range s.outbound {
		out = append(out, *item)
	}
	return out
}

func (s *Server) beamPayload() map[string]any {
	return map[string]any{
		"self":     s.beam.ID(),
		"peers":    s.peersPayload(),
		"offers":   s.beamOffersPayload(),
		"outbound": s.beamOutboundPayload(),
		"link":     s.beamLinkPayload(),
	}
}

func (s *Server) handleBeamState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"self":     s.beam.ID(),
		"peers":    s.peersPayload(),
		"offers":   s.beamOffersPayload(),
		"outbound": s.beamOutboundPayload(),
		"link":     s.beamLinkPayload(),
	})
}

// handleBeamSend is the sender's one-click action: take an open drop and
// deliver it to one or several nearby, discovered PCs. Each PC gets its own
// independent job and its own upload, so one refusal never blocks the rest.
func (s *Server) handleBeamSend(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	var body struct {
		DropID  string   `json:"dropId"`
		PeerID  string   `json:"peerId"`
		PeerIDs []string `json:"peerIds"`
		// Zip is the sender's delivery choice for this batch: true for one
		// ZIP file, false for loose originals and folders, nil to leave the
		// decision to the receiving PC's own setting.
		Zip *bool `json:"zip"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
		return
	}
	ids := make([]string, 0, len(body.PeerIDs)+1)
	seen := make(map[string]bool, len(body.PeerIDs)+1)
	addID := func(raw string) {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	addID(body.PeerID)
	for _, raw := range body.PeerIDs {
		addID(raw)
	}
	if len(ids) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "choose a PC first"})
		return
	}
	if len(ids) > 12 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "too many PCs at once"})
		return
	}

	drop, ok := s.drops.Get(strings.TrimSpace(body.DropID))
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	peers := make([]discovery.Service, 0, len(ids))
	for _, id := range ids {
		peer, found := s.findPeer(id)
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "that PC is no longer nearby"})
			return
		}
		peers = append(peers, peer)
	}

	type startedJob struct {
		ID   string `json:"id"`
		Peer string `json:"peerId"`
		Name string `json:"peerName"`
	}
	jobs := make([]startedJob, 0, len(peers))
	var launch []discovery.Service
	s.beamMu.Lock()
	for _, peer := range peers {
		active := false
		for _, existing := range s.outbound {
			if existing.DropID == drop.ID && existing.PeerID == peer.ID &&
				(existing.State == "offering" || existing.State == "waiting" || existing.State == "sending") {
				active = true
				break
			}
		}
		if active {
			s.beamMu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "already sending to " + peer.Name})
			return
		}
		// The first job for a drop keeps the drop id as its key. A second job
		// for the same drop (another PC, or a retry while one is still in
		// flight) gets a per-PC key, so one send never overwrites another.
		key := drop.ID
		for _, existing := range s.outbound {
			if existing.DropID == drop.ID && existing.PeerID != peer.ID &&
				(existing.State == "offering" || existing.State == "waiting" || existing.State == "sending") {
				key = drop.ID + ":" + peer.ID
				break
			}
		}
		s.outbound[key] = &outboundBeam{
			ID: key, DropID: drop.ID, PeerID: peer.ID, PeerName: peer.Name,
			State: "offering", Total: drop.TotalBytes(),
		}
		jobs = append(jobs, startedJob{ID: key, Peer: peer.ID, Name: peer.Name})
		launch = append(launch, peer)
	}
	s.beamMu.Unlock()

	for index, peer := range launch {
		go s.deliver(drop, peer, jobs[index].ID, body.Zip)
	}
	payload := map[string]any{"ok": true, "id": drop.ID, "peer": peers[0].Name, "jobs": jobs}
	if len(peers) > 1 {
		payload["peers"] = len(peers)
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) setOutbound(id string, update func(job *outboundBeam)) {
	s.beamMu.Lock()
	if job, ok := s.outbound[id]; ok {
		update(job)
	}
	s.beamMu.Unlock()
}

// markDropDoneIfFinished marks the sender's card done only when no active job
// is still running for that drop, so a multi-PC send keeps showing progress
// until the last PC finishes.
func (s *Server) markDropDoneIfFinished(dropID string) {
	s.beamMu.Lock()
	active := false
	for _, job := range s.outbound {
		if job.DropID == dropID && (job.State == "offering" || job.State == "waiting" || job.State == "sending") {
			active = true
			break
		}
	}
	s.beamMu.Unlock()
	if !active {
		s.drops.MarkDone(dropID)
	}
}

func (s *Server) deliver(drop drops.Drop, peer discovery.Service, key string, zip *bool) {
	files := make([]beam.File, 0, len(drop.Files))
	for _, file := range drop.Files {
		files = append(files, beam.File{Name: file.Name, Size: file.Size, Type: file.Type, Rel: file.Rel})
	}
	base := beamURL(peer)

	// Fresh ephemeral key material for this transfer only. The file key is
	// derived from X25519 with the receiver's answer, never from a value on
	// the wire.
	priv, senderEph, senderNonce, err := newBeamEphemeral()
	if err != nil {
		s.setOutbound(key, func(job *outboundBeam) {
			job.State = "failed"
			job.Error = "could not start the encrypted transfer"
		})
		return
	}
	offerTranscript := beamOfferTranscript(s.beam.ID(), peer.ID, senderEph, senderNonce, beamFilesDigest(files))
	// A paired sender proves it knows the pairing key; the raw token never
	// leaves this PC. The token belongs to the pair, not to one address: a
	// paired PC that got a new DHCP lease is still the same pair.
	var pairKey []byte
	var pairToken string
	if known, ok := s.beam.Known(peer.ID); ok && known.Token != "" {
		if derived := beamPairKeyFromToken(known.Token); len(derived) > 0 {
			pairKey, pairToken = derived, known.Token
		}
	}
	sendOffer := func(key []byte) (int, beamOfferReply, error) {
		body := map[string]any{
			"fromId":   s.beam.ID(),
			"fromName": s.session.Name(),
			"files":    files,
			// The sender requires the encrypted protocol. A receiver that does
			// not confirm it is never sent plaintext.
			"e2e":   beamE2EVersion,
			"eph":   senderEph,
			"nonce": senderNonce,
		}
		if len(key) > 0 {
			body["auth"] = beamMAC(key, "offer", offerTranscript)
		}
		if zip != nil {
			body["zip"] = *zip
		}
		var reply beamOfferReply
		code, err := beamJSONStatus(base+"/api/beam/offer", body, &reply)
		return code, reply, err
	}
	code, created, err := sendOffer(pairKey)
	if len(pairKey) > 0 && err == nil && !created.OK && code == http.StatusUnauthorized {
		// The other PC no longer knows this pair (HandDrop was reinstalled,
		// its beam.json was reset, or the pair was forgotten there). Drop the
		// stale token and offer again without auth, so that PC shows one
		// Accept and the pair heals itself instead of failing every send.
		s.beam.Forget(peer.ID)
		pairKey, pairToken = nil, ""
		code, created, err = sendOffer(nil)
	}
	if err != nil || !created.OK {
		reason := "the other PC did not answer"
		if created.Error != "" {
			reason = created.Error
		}
		if err != nil {
			log.Printf("beam offer to %s: %v", logLine.Replace(base), err)
		}
		s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = reason })
		return
	}
	// Keep the remembered address current, so a paired PC that moved to a new
	// address is still known if discovery loses it again.
	if len(pairKey) > 0 && pairToken != "" {
		if known, ok := s.beam.Known(peer.ID); !ok || known.URL != base || known.Name != peer.Name {
			if err := s.beam.Remember(peer.ID, peer.Name, base, pairToken); err != nil {
				log.Printf("beam pairing save: %v", err)
			}
		}
	}
	// No silent downgrade: an older receiver that cannot confirm the
	// encrypted protocol never gets the file, not even in clear text.
	if created.E2E != beamE2EVersion {
		s.setOutbound(key, func(job *outboundBeam) {
			job.State = "failed"
			job.Error = "that PC does not support encrypted transfers. Update HandDrop on both PCs."
		})
		return
	}
	sessionTranscript := beamSessionTranscript(created.ID, s.beam.ID(), peer.ID, senderEph, created.Eph, senderNonce, created.Nonce)
	sessionKey, deriveErr := beamSessionKey(priv, created.Eph, sessionTranscript)
	if deriveErr != nil {
		s.setOutbound(key, func(job *outboundBeam) {
			job.State = "failed"
			job.Error = "the other PC sent an invalid key exchange"
		})
		return
	}
	// A paired sender authenticates the receiver before a byte is sent, so an
	// impostor answering the offer cannot harvest the file.
	if len(pairKey) > 0 && !beamMACMatches(pairKey, "accept", sessionTranscript, created.AuthAck) {
		s.setOutbound(key, func(job *outboundBeam) {
			job.State = "failed"
			job.Error = "the other PC could not prove the pairing. Pair the PCs again."
		})
		return
	}
	uploadToken := beamUploadToken(sessionKey, sessionTranscript)

	if !created.Accepted {
		s.setOutbound(key, func(job *outboundBeam) { job.State = "waiting" })
		deadline := time.Now().Add(beamAcceptWait)
		accepted := false
		for !accepted {
			if time.Now().After(deadline) {
				s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = "no answer on the other PC" })
				return
			}
			time.Sleep(beamPollEvery)
			var status struct {
				OK    bool   `json:"ok"`
				State string `json:"state"`
				Grant string `json:"grant"`
				Error string `json:"error"`
			}
			if err := beamJSON(base+"/api/beam/offer/"+url.PathEscape(created.ID), nil, &status); err != nil {
				continue
			}
			switch status.State {
			case beam.StateAccepted:
				if status.Grant == "" {
					s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = "the other PC did not send a pairing grant" })
					return
				}
				token, openErr := decryptBeamGrant(sessionKey, status.Grant)
				if openErr != nil {
					s.setOutbound(key, func(job *outboundBeam) {
						job.State = "failed"
						job.Error = "the other PC sent an invalid pairing grant"
					})
					return
				}
				if err := s.beam.Remember(peer.ID, peer.Name, base, token); err != nil {
					log.Printf("beam pairing save: %v", err)
				}
				accepted = true
			case beam.StateRefused:
				s.setOutbound(key, func(job *outboundBeam) { job.State = "refused"; job.Error = "refused on the other PC" })
				return
			case beam.StateFailed:
				s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = "the offer expired" })
				return
			}
		}
	}

	s.setOutbound(key, func(job *outboundBeam) { job.State = "sending" })
	err = s.uploadBeam(base, created.ID, uploadToken, sessionKey, drop, func(sent int64) {
		s.setOutbound(key, func(job *outboundBeam) { job.Sent = sent })
	})
	if err != nil {
		log.Printf("beam upload: %v", err)
		message := "the transfer stopped"
		if errors.Is(err, errBeamTampered) {
			message = "the other PC rejected a frame that failed authentication"
		}
		s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = message })
		return
	}
	s.setOutbound(key, func(job *outboundBeam) { job.State = "done"; job.Sent = job.Total })
	s.markDropDoneIfFinished(drop.ID)
}

// beamJSON posts (or gets) a small JSON exchange with a nearby HandDrop.
func beamJSON(target string, body any, out any) error {
	_, err := beamJSONStatus(target, body, out)
	return err
}

// beamJSONStatus is beamJSON with the HTTP status, so the caller can tell a
// stale pairing (401) from a network failure.
func beamJSONStatus(target string, body any, out any) (int, error) {
	client := localhttp.Client(8 * time.Second)
	var reader io.Reader
	method := http.MethodGet
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = strings.NewReader(string(raw))
		method = http.MethodPost
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return resp.StatusCode, err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		if resp.StatusCode >= 400 {
			return resp.StatusCode, nil
		}
		return resp.StatusCode, err
	}
	if resp.StatusCode >= 400 && !strings.Contains(string(raw), `"error"`) {
		return resp.StatusCode, fmt.Errorf("status %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// uploadBeam sends the drop's originals one file per request. Each file can
// resume from the byte the receiver already kept, so a Wi-Fi drop mid-file
// continues instead of starting the batch again. The files are not zipped on
// the wire: both ends are PCs and the bytes already travel as a stream.
// beamParallelFiles is how many files a sender moves at once. One stream can
// already fill a Wi-Fi link; two keep the link busy through per-file request
// setup and let a photo batch finish in less wall-clock time. Each file still
// has its own authenticated frames and its own resume offset.
const beamParallelFiles = 2

func (s *Server) uploadBeam(base, offerID, token string, key []byte, drop drops.Drop, progress func(int64)) error {
	files := drop.Files
	var progressMu sync.Mutex
	doneByFile := make([]int64, len(files))
	report := func(index int, done int64) {
		if progress == nil {
			return
		}
		progressMu.Lock()
		if done > doneByFile[index] {
			doneByFile[index] = done
		}
		total := int64(0)
		for _, value := range doneByFile {
			total += value
		}
		// Emit while holding the lock so two files finishing together cannot
		// report an older total after a newer one.
		progress(total)
		progressMu.Unlock()
	}

	uploadOne := func(index int) error {
		file := files[index]
		var offset int64
		attempts := 0
		for {
			received, retryable, err := sendBeamPart(beamTransferClient, base, offerID, token, key, index, file.Path, file.Size, offset,
				func(done int64) { report(index, done) })
			if err == nil {
				report(index, file.Size)
				return nil
			}
			if !retryable {
				return err
			}
			attempts++
			if attempts > beamUploadAttempts {
				return err
			}
			time.Sleep(beamRetryPause(attempts))
			if got, ok := beamReceived(beamTransferClient, base, offerID, token, index); ok {
				offset = got
			} else if received > offset {
				offset = received
			}
		}
	}

	workers := beamParallelFiles
	if len(files) < workers {
		workers = len(files)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int, len(files))
	for index := range files {
		jobs <- index
	}
	close(jobs)

	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				errMu.Lock()
				failed := firstErr != nil
				errMu.Unlock()
				if failed {
					return
				}
				if err := uploadOne(index); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return finishBeam(beamTransferClient, base, offerID, token)
}

// handleBeamAccept is the one click on the receiving PC. It pairs the sender
// so every later send from that PC needs no click.
func (s *Server) handleBeamAccept(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	offer, ok := s.beam.Accept(id)
	if !ok {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	// Accept is the trust click: issue a fresh pairing token and send it to
	// the sender encrypted under this offer's session key, so the raw token
	// never appears on the wire.
	token, err := s.beam.Issue(offer.FromID, offer.FromName)
	if err != nil {
		log.Printf("beam pairing: %v", err)
	} else if sessionKey, ok := s.beam.SessionKey(id); ok {
		if grant, grantErr := encryptBeamGrant(sessionKey, token); grantErr != nil {
			log.Printf("beam pairing grant: %v", grantErr)
		} else {
			s.beam.SetPairGrant(id, grant)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "state": beam.StateAccepted})
}

func (s *Server) handleBeamRefuse(w http.ResponseWriter, r *http.Request) {
	id := path.Base(r.PathValue("id"))
	if !s.beam.Refuse(id) {
		writeJSON(w, http.StatusGone, map[string]any{"ok": false, "error": "expired"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "state": beam.StateRefused})
}

// handleBeamOffer is the receiving PC's LAN door for a new offer. It runs the
// receiver half of the authenticated key exchange before creating anything.
func (s *Server) handleBeamOffer(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	var body struct {
		FromID   string      `json:"fromId"`
		FromName string      `json:"fromName"`
		Files    []beam.File `json:"files"`
		E2E      string      `json:"e2e"`
		Eph      string      `json:"eph"`
		Nonce    string      `json:"nonce"`
		Auth     string      `json:"auth"`
		Zip      *bool       `json:"zip"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid offer"})
		return
	}
	body.FromID = strings.TrimSpace(body.FromID)
	if body.FromID == "" || body.FromID == s.beam.ID() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid sender"})
		return
	}
	// Refuse plaintext or older peers up front with a message the sender can
	// show.
	if body.E2E != beamE2EVersion {
		message := "this PC requires encrypted Beam transfers. Update HandDrop on the sending PC."
		if body.E2E != "" {
			message = "unsupported encrypted transfer version; update HandDrop on both PCs."
		}
		writeJSON(w, http.StatusUpgradeRequired, map[string]any{"ok": false, "error": message})
		return
	}
	if !validBeamPublicKey(strings.TrimSpace(body.Eph)) || !validBeamNonce(strings.TrimSpace(body.Nonce)) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid key exchange"})
		return
	}
	if len(body.Files) == 0 || len(body.Files) > config.MaxBatchFiles {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid file list"})
		return
	}
	var total int64
	for _, file := range body.Files {
		if strings.TrimSpace(file.Name) == "" || file.Size < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid file list"})
			return
		}
		total += file.Size
	}
	if total > config.MaxUploadBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "too large"})
		return
	}

	// Pairing is proven with an HMAC under the pair key, never by sending the
	// pairing token itself.
	paired := false
	var pairKey []byte
	if auth := strings.TrimSpace(body.Auth); auth != "" {
		hash, known := s.beam.DeviceHash(body.FromID)
		if !known {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "this PC is not paired with that sender. Pair the PCs again."})
			return
		}
		key, keyErr := beamPairKeyFromHash(hash)
		if keyErr != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "pairing authentication failed. Pair the PCs again."})
			return
		}
		offerTranscript := beamOfferTranscript(body.FromID, s.beam.ID(), strings.TrimSpace(body.Eph), strings.TrimSpace(body.Nonce), beamFilesDigest(body.Files))
		if !beamMACMatches(key, "offer", offerTranscript, auth) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "pairing authentication failed. Pair the PCs again."})
			return
		}
		pairKey = key
		paired = true
	}

	receiverPriv, receiverEph, receiverNonce, ephErr := newBeamEphemeral()
	if ephErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not start the encrypted transfer"})
		return
	}
	offer, _, ok := s.beam.Create(body.FromID, body.FromName, body.Files, paired, total)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not create the offer"})
		return
	}
	if body.Zip != nil {
		s.beam.SetZipChoice(offer.ID, body.Zip)
	}
	sessionTranscript := beamSessionTranscript(offer.ID, body.FromID, s.beam.ID(), strings.TrimSpace(body.Eph), receiverEph, strings.TrimSpace(body.Nonce), receiverNonce)
	sessionKey, keyErr := beamSessionKey(receiverPriv, strings.TrimSpace(body.Eph), sessionTranscript)
	if keyErr != nil {
		s.beam.SetState(offer.ID, beam.StateFailed)
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid key exchange"})
		return
	}
	if !s.beam.SetE2E(offer.ID, sessionKey, beamUploadToken(sessionKey, sessionTranscript)) {
		s.beam.SetState(offer.ID, beam.StateFailed)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not create the offer"})
		return
	}
	payload := map[string]any{
		"ok": true, "id": offer.ID, "accepted": paired, "expiresAt": offer.ExpiresAt,
		"e2e": beamE2EVersion, "eph": receiverEph, "nonce": receiverNonce,
	}
	if paired {
		payload["authAck"] = beamMAC(pairKey, "accept", sessionTranscript)
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleBeamOfferStatus is polled by the sender while the receiving PC waits
// for the Accept click. The 128-bit offer id is the capability.
func (s *Server) handleBeamOfferStatus(w http.ResponseWriter, r *http.Request) {
	offer, _, grant, ok := s.beam.Status(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown offer"})
		return
	}
	payload := map[string]any{"ok": true, "id": offer.ID, "state": offer.State, "e2e": beamE2EVersion}
	if grant != "" {
		payload["grant"] = grant
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleBeamFiles streams the sender's originals into staging, then places
// them with the receiver's own folder and ZIP preference.
func (s *Server) handleBeamFiles(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	if rejectBodyTooLarge(w, r) {
		return
	}
	s.tempMu.RLock()
	defer s.tempMu.RUnlock()

	id := path.Base(r.PathValue("id"))
	offer, ok := s.beam.Authorize(id, r.Header.Get("X-Beam-Token"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "not accepted"})
		return
	}
	_ = offer
	// This legacy multipart door has no encryption; every new transfer goes
	// through the authenticated frames of /file/{index}.
	writeJSON(w, http.StatusUpgradeRequired, map[string]any{"ok": false, "error": "this PC requires encrypted Beam transfers"})
}
