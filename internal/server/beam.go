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
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/session"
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

// WatchPeers keeps the nearby PC list fresh in the background.
func (s *Server) WatchPeers(ctx context.Context) {
	s.peersMu.RLock()
	finder := s.peerFinder
	s.peersMu.RUnlock()
	if finder == nil {
		return
	}
	refresh := func() {
		found, err := finder()
		if err != nil {
			return
		}
		s.peersMu.Lock()
		s.peers = found
		s.peersMu.Unlock()
	}
	refresh()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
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
	return fmt.Sprintf("http://%s:%d", service.IP, service.Port)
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
	return discovery.Service{}, false
}

func (s *Server) handlePeers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"self":  s.beam.ID(),
		"peers": s.peersPayload(),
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
		key := drop.ID
		if len(peers) > 1 {
			key = drop.ID + ":" + peer.ID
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
		go s.deliver(drop, peer, jobs[index].ID)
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

func (s *Server) deliver(drop drops.Drop, peer discovery.Service, key string) {
	files := make([]beam.File, 0, len(drop.Files))
	for _, file := range drop.Files {
		files = append(files, beam.File{Name: file.Name, Size: file.Size, Type: file.Type, Rel: file.Rel})
	}
	base := beamURL(peer)

	offerBody := map[string]any{
		"fromId":   s.beam.ID(),
		"fromName": s.session.Name(),
		"files":    files,
	}
	if known, ok := s.beam.Known(peer.ID); ok && known.URL == base {
		offerBody["token"] = known.Token
	}

	var created struct {
		OK          bool   `json:"ok"`
		Error       string `json:"error"`
		ID          string `json:"id"`
		Accepted    bool   `json:"accepted"`
		UploadToken string `json:"uploadToken"`
		PairToken   string `json:"pairToken"`
	}
	if err := beamJSON(base+"/api/beam/offer", offerBody, &created); err != nil || !created.OK {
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
	if created.PairToken != "" {
		if err := s.beam.Remember(peer.ID, peer.Name, base, created.PairToken); err != nil {
			log.Printf("beam pairing save: %v", err)
		}
	}

	uploadToken := created.UploadToken
	if !created.Accepted {
		s.setOutbound(key, func(job *outboundBeam) { job.State = "waiting" })
		deadline := time.Now().Add(beamAcceptWait)
		for uploadToken == "" {
			if time.Now().After(deadline) {
				s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = "no answer on the other PC" })
				return
			}
			time.Sleep(beamPollEvery)
			var status struct {
				OK          bool   `json:"ok"`
				State       string `json:"state"`
				UploadToken string `json:"uploadToken"`
				PairToken   string `json:"pairToken"`
				Error       string `json:"error"`
			}
			if err := beamJSON(base+"/api/beam/offer/"+url.PathEscape(created.ID), nil, &status); err != nil {
				continue
			}
			if status.PairToken != "" {
				if err := s.beam.Remember(peer.ID, peer.Name, base, status.PairToken); err != nil {
					log.Printf("beam pairing save: %v", err)
				}
			}
			switch status.State {
			case beam.StateAccepted:
				uploadToken = status.UploadToken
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
	err := s.uploadBeam(base, created.ID, uploadToken, drop, func(sent int64) {
		s.setOutbound(key, func(job *outboundBeam) { job.Sent = sent })
	})
	if err != nil {
		log.Printf("beam upload: %v", err)
		s.setOutbound(key, func(job *outboundBeam) { job.State = "failed"; job.Error = "the transfer stopped" })
		return
	}
	s.setOutbound(key, func(job *outboundBeam) { job.State = "done"; job.Sent = job.Total })
	s.markDropDoneIfFinished(drop.ID)
}

// beamJSON posts (or gets) a small JSON exchange with a nearby HandDrop.
func beamJSON(target string, body any, out any) error {
	client := &http.Client{Timeout: 8 * time.Second}
	var reader io.Reader
	method := http.MethodGet
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = strings.NewReader(string(raw))
		method = http.MethodPost
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return err
	}
	if resp.StatusCode >= 400 && !strings.Contains(string(raw), `"error"`) {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// uploadBeam streams the drop's originals as one multipart body. The files
// are not zipped on the wire: both ends are PCs and the bytes already travel
// as a stream, so deflate would cost CPU without saving time.
func (s *Server) uploadBeam(base, offerID, token string, drop drops.Drop, progress func(int64)) error {
	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)

	go func() {
		var sent int64
		for _, file := range drop.Files {
			// A file from a folder sends its relative path first, so the
			// receiver rebuilds that folder instead of flattening it.
			if file.Rel != "" {
				if err := writer.WriteField("path", file.Rel); err != nil {
					pw.CloseWithError(err)
					return
				}
			}
			part, err := writer.CreateFormFile("file", file.Name)
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			source, err := os.Open(file.Path)
			if err != nil {
				pw.CloseWithError(err)
				return
			}
			_, copyErr := copyStream(part, source)
			source.Close()
			if copyErr != nil {
				pw.CloseWithError(copyErr)
				return
			}
			sent += file.Size
			if progress != nil {
				progress(sent)
			}
		}
		if err := writer.Close(); err != nil {
			pw.CloseWithError(err)
			return
		}
		pw.Close()
	}()

	client := &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			ResponseHeaderTimeout: 2 * time.Hour,
		},
	}
	target := base + "/api/beam/offer/" + url.PathEscape(offerID) + "/files"
	req, err := http.NewRequest(http.MethodPost, target, pr)
	if err != nil {
		pr.Close()
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Beam-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		pr.Close()
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("receiver answered %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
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
	if !s.beam.HasDevice(offer.FromID) {
		token, err := s.beam.Issue(offer.FromID, offer.FromName)
		if err != nil {
			log.Printf("beam pairing: %v", err)
		} else {
			s.beam.SetPairToken(id, token)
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

// handleBeamOffer is the receiving PC's LAN door for a new offer.
func (s *Server) handleBeamOffer(w http.ResponseWriter, r *http.Request) {
	if s.pauseRefuses(w) {
		return
	}
	var body struct {
		FromID   string      `json:"fromId"`
		FromName string      `json:"fromName"`
		Token    string      `json:"token"`
		Files    []beam.File `json:"files"`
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

	paired := s.beam.Validate(body.FromID, body.Token)
	offer, secret, ok := s.beam.Create(body.FromID, body.FromName, body.Files, paired, total)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not create the offer"})
		return
	}
	payload := map[string]any{"ok": true, "id": offer.ID, "accepted": paired, "expiresAt": offer.ExpiresAt}
	if paired {
		payload["uploadToken"] = secret
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleBeamOfferStatus is polled by the sender while the receiving PC waits
// for the Accept click. The 128-bit offer id is the capability.
func (s *Server) handleBeamOfferStatus(w http.ResponseWriter, r *http.Request) {
	offer, secret, pairToken, ok := s.beam.Status(path.Base(r.PathValue("id")))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown offer"})
		return
	}
	payload := map[string]any{"ok": true, "id": offer.ID, "state": offer.State}
	if secret != "" {
		payload["uploadToken"] = secret
	}
	if pairToken != "" {
		payload["pairToken"] = pairToken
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
	s.beam.SetState(id, "uploading")

	stage := filepath.Join(s.tempDir, "beam", id)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		writeUploadFailure(w, err, true)
		return
	}
	uploaded, err := s.receiveParts(w, r, stage)
	if err != nil {
		_ = os.RemoveAll(stage)
		s.beam.SetState(id, beam.StateFailed)
		writeUploadFailure(w, err, true)
		return
	}

	staged := make([]session.File, 0, len(uploaded))
	for _, file := range uploaded {
		staged = append(staged, session.File{
			ID: file.ID, Name: file.Name, Path: file.Path, Size: file.Size,
			Type: file.Type, Rel: file.Rel, At: time.Now(),
		})
	}
	folder := s.receiveFolder()
	placed, cleanup, duplicates, placeErr := s.placeReceived(staged, folder, s.receiveZip.Load(), nil)
	if placeErr != nil {
		log.Printf("beam save: %v", placeErr)
		_ = os.RemoveAll(stage)
		s.beam.SetState(id, beam.StateFailed)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not save"})
		return
	}
	if len(placed) > 0 {
		s.session.AddReceived(placed...)
		s.warmReceived(placed)
		s.recordHistory(placed, folder, offer.FromName)
	}
	for _, source := range cleanup {
		_ = os.Remove(source)
	}
	_ = os.RemoveAll(stage)
	s.beam.SetState(id, beam.StateDone)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"state":      beam.StateDone,
		"saved":      len(placed),
		"duplicates": duplicates,
		"folder":     folder,
	})
}
