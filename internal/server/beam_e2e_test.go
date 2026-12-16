package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/beam"
	"github.com/PedroNascimento09/handdrop/internal/discovery"
)

// encryptBeamForTest seals plain as frames starting at startChunk. Tests use
// it to build exactly the bytes the sender's encrypt reader produces.
func encryptBeamForTest(t *testing.T, secret, offerID string, fileIndex int, startChunk uint64, plain []byte) []byte {
	t.Helper()
	aead, err := newBeamAEAD(beamE2EKey(secret))
	if err != nil {
		t.Fatalf("aead: %v", err)
	}
	var out bytes.Buffer
	chunk := startChunk
	aad := beamAAD(offerID, fileIndex)
	for off := 0; off < len(plain); off += beamChunkSize {
		end := off + beamChunkSize
		if end > len(plain) {
			end = len(plain)
		}
		sealed := aead.Seal(nil, beamNonce(fileIndex, chunk), plain[off:end], aad)
		var header [beamFrameHeader]byte
		binary.BigEndian.PutUint32(header[:], uint32(len(sealed)))
		out.Write(header[:])
		out.Write(sealed)
		chunk++
	}
	return out.Bytes()
}

type trafficLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *trafficLog) add(data []byte) {
	l.mu.Lock()
	l.buf.Write(data)
	l.mu.Unlock()
}

func (l *trafficLog) bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.buf.Bytes()...)
}

// captureTraffic records every request line and body that reaches the wrapped
// handler, so a test can prove what actually crossed the wire.
func captureTraffic(next http.Handler) (http.Handler, *trafficLog) {
	log := &trafficLog{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "capture failed", http.StatusBadRequest)
			return
		}
		r.Body.Close()
		log.add([]byte(r.Method + " " + r.URL.RequestURI() + "\n"))
		if len(body) > 0 {
			log.add(body)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	}), log
}

// A complete Beam transfer between two Servers must deliver the original byte
// for byte while the file content never appears in clear text on the wire.
func TestBeamTransferEncryptsContentEndToEnd(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)

	wrapped, traffic := captureTraffic(receiver.server.Handler())
	receiverHTTP := httptest.NewServer(wrapped)
	defer receiverHTTP.Close()

	sender.server.SetPeers([]discovery.Service{{
		Name: "Receiver PC", URL: receiverHTTP.URL, ID: receiver.server.BeamID(), Beam: true,
	}})

	marker := []byte("HANDDROP-E2E-PLAINTEXT-MARKER-0123456789")
	original := bytes.Repeat(marker, 1_500_000/len(marker)+1)[:1_500_000]

	dropID := createDrop(t, sender, "segredo.bin", original)
	startBeam(t, sender, dropID, receiver)

	waitFor(t, "the pending offer", 5*time.Second, func() bool {
		return len(beamState(t, receiver).Offers) == 1
	})
	offer := beamState(t, receiver).Offers[0]
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+offer.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the encrypted delivery", 20*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "done"
	})

	saved, err := os.ReadFile(filepath.Join(receiver.store.Root(), "segredo.bin"))
	if err != nil {
		t.Fatalf("saved file: %v", err)
	}
	if !bytes.Equal(saved, original) {
		t.Fatalf("saved bytes differ: got %d bytes, want %d", len(saved), len(original))
	}

	captured := traffic.bytes()
	if !bytes.Contains(captured, []byte("/api/beam/offer/")) {
		t.Fatalf("the traffic capture missed the transfer (%d bytes)", len(captured))
	}
	if bytes.Contains(captured, marker) {
		t.Fatal("plaintext marker appeared on the wire")
	}
	// Authenticated frames add a header and a tag per chunk, so the captured
	// upload must be larger than the plaintext itself.
	if len(captured) <= len(original) {
		t.Fatalf("captured traffic is too small (%d bytes) to carry %d encrypted bytes", len(captured), len(original))
	}

	// The second batch uses the pairing from the first: no Accept click, no
	// new manual step, and it is encrypted the same way.
	secondMarker := []byte("SECOND-BATCH-E2E-PLAINTEXT-MARKER-9876543210")
	second := bytes.Repeat(secondMarker, 400_000/len(secondMarker)+1)[:400_000]
	nextDrop := createDrop(t, sender, "segredo-dois.bin", second)
	startBeam(t, sender, nextDrop, receiver)
	waitFor(t, "the paired encrypted delivery", 20*time.Second, func() bool {
		state, _ := outboundState(t, sender, nextDrop)
		return state == "done"
	})
	saved, err = os.ReadFile(filepath.Join(receiver.store.Root(), "segredo-dois.bin"))
	if err != nil {
		t.Fatalf("second saved file: %v", err)
	}
	if !bytes.Equal(saved, second) {
		t.Fatalf("second saved bytes differ: got %d, want %d", len(saved), len(second))
	}
	captured = traffic.bytes()
	if bytes.Contains(captured, secondMarker) {
		t.Fatal("second plaintext marker appeared on the wire")
	}
}

// createBeamOfferForTest performs the offer/accept exchange against a fresh
// receiver and returns the offer id and the upload token both sides share.
func createBeamOfferForTest(t *testing.T, receiver *harness, baseURL, name string, size int) (string, string) {
	t.Helper()
	offerBody, _ := json.Marshal(map[string]any{
		"fromId": "sender-pc", "fromName": "Sender", "e2e": beamE2EVersion,
		"files": []map[string]any{{"name": name, "size": size, "type": "application/octet-stream"}},
	})
	resp, err := http.Post(baseURL+"/api/beam/offer", "application/json", bytes.NewReader(offerBody))
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	var created struct {
		OK  bool   `json:"ok"`
		ID  string `json:"id"`
		E2E string `json:"e2e"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if decodeErr != nil || !created.OK || created.ID == "" || created.E2E != beamE2EVersion {
		t.Fatalf("offer was not created: %+v %v", created, decodeErr)
	}
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+created.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	status, err := http.Get(baseURL + "/api/beam/offer/" + created.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var accepted struct {
		UploadToken string `json:"uploadToken"`
		E2E         string `json:"e2e"`
	}
	decodeErr = json.NewDecoder(status.Body).Decode(&accepted)
	status.Body.Close()
	if decodeErr != nil || accepted.UploadToken == "" || accepted.E2E != beamE2EVersion {
		t.Fatalf("status gave no upload token: %+v %v", accepted, decodeErr)
	}
	return created.ID, accepted.UploadToken
}

func postBeamFrames(t *testing.T, baseURL, offerID, token, encryption string, index int, offset int64, body []byte) (*http.Response, map[string]any) {
	t.Helper()
	target := baseURL + "/api/beam/offer/" + offerID + "/file/" + strconv.Itoa(index) + "?offset=" + strconv.FormatInt(offset, 10)
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if token != "" {
		req.Header.Set("X-Beam-Token", token)
	}
	if encryption != "" {
		req.Header.Set("X-Beam-E2E", encryption)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("part: %v", err)
	}
	defer resp.Body.Close()
	var reply map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		t.Fatalf("part reply: %v", err)
	}
	return resp, reply
}

// A frame altered on the way, a wrong key or a missing encryption header must
// all be rejected, and no plaintext may be saved.
func TestBeamRejectsTamperedFramesAndPlaintext(t *testing.T) {
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()

	size := 300_000 // two chunks, so tampering can hit the first or the second
	plain := bytes.Repeat([]byte("tamper-me-please-"), size/16+1)[:size]

	// 1. A tampered frame with the right token is refused.
	offerID, token := createBeamOfferForTest(t, receiver, receiverHTTP.URL, "tamper.bin", size)
	frames := encryptBeamForTest(t, token, offerID, 0, 0, plain)
	frames[len(frames)-1] ^= 0x01 // flip a tag byte
	resp, reply := postBeamFrames(t, receiverHTTP.URL, offerID, token, beamE2EVersion, 0, 0, frames)
	if resp.StatusCode == http.StatusOK || reply["ok"] == true {
		t.Fatalf("tampered frame was accepted: %d %v", resp.StatusCode, reply)
	}
	if reply["error"] != errBeamTampered.Error() || reply["retryable"] == true {
		t.Fatalf("tampered reply = %v", reply)
	}
	if state, ok := receiver.server.beam.Get(offerID); !ok || state.State != beam.StateFailed {
		t.Fatalf("offer state after tampering = %+v (found %v)", state, ok)
	}
	if _, err := os.Stat(receiver.server.beamStage(offerID)); !os.IsNotExist(err) {
		t.Fatalf("staging folder survived a tampered frame: %v", err)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("tampered transfer saved files: %v", entries)
	}

	// 2. Frames sealed under a different key are refused the same way.
	offerID, token = createBeamOfferForTest(t, receiver, receiverHTTP.URL, "wrong-key.bin", size)
	wrongKey := encryptBeamForTest(t, "not-the-offer-secret", offerID, 0, 0, plain)
	resp, reply = postBeamFrames(t, receiverHTTP.URL, offerID, token, beamE2EVersion, 0, 0, wrongKey)
	if resp.StatusCode == http.StatusOK || reply["error"] != errBeamTampered.Error() {
		t.Fatalf("wrong-key frame = %d %v", resp.StatusCode, reply)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("wrong-key transfer saved files: %v", entries)
	}

	// 3. A wrong token or an unauthenticated caller is refused before any
	// frame is looked at.
	offerID, token = createBeamOfferForTest(t, receiver, receiverHTTP.URL, "no-token.bin", size)
	good := encryptBeamForTest(t, token, offerID, 0, 0, plain)
	if resp, _ := postBeamFrames(t, receiverHTTP.URL, offerID, "not-the-token", beamE2EVersion, 0, 0, good); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token = %d, want 403", resp.StatusCode)
	}

	// 4. Clear bytes with a valid token and no encryption header are refused.
	resp, reply = postBeamFrames(t, receiverHTTP.URL, offerID, token, "", 0, 0, plain)
	if resp.StatusCode != http.StatusUpgradeRequired || !strings.Contains(strings.ToLower(reply["error"].(string)), "encrypt") {
		t.Fatalf("plaintext frame = %d %v, want 426", resp.StatusCode, reply)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("plaintext request saved files: %v", entries)
	}

	// 5. The legacy multipart door is closed as well.
	multipartReq, _ := http.NewRequest(http.MethodPost, receiverHTTP.URL+"/api/beam/offer/"+offerID+"/files", bytes.NewReader([]byte("plain")))
	multipartReq.Header.Set("X-Beam-Token", token)
	multipartResp, err := http.DefaultClient.Do(multipartReq)
	if err != nil {
		t.Fatalf("legacy door: %v", err)
	}
	multipartResp.Body.Close()
	if multipartResp.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("legacy multipart door = %d, want 426", multipartResp.StatusCode)
	}
}

// An old HandDrop must never receive the file in clear text: the new sender
// refuses to upload when the receiver does not confirm the encrypted protocol,
// and the new receiver refuses an offer from an old sender.
func TestBeamRefusesIncompatiblePeers(t *testing.T) {
	// New sender -> old receiver stub that answers the offer without e2e.
	var legacyFileUploads atomic.Int32
	legacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/beam/offer":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "id": "legacy-offer", "accepted": true, "uploadToken": "legacy-token",
			})
		case strings.Contains(r.URL.Path, "/file/"):
			legacyFileUploads.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer legacy.Close()

	sender := newHarness(t)
	sender.server.SetPeers([]discovery.Service{{Name: "Old PC", URL: legacy.URL, ID: "old-pc", Beam: true}})
	dropID := createDrop(t, sender, "nao-em-claro.txt", []byte("this must never travel in clear text"))
	request, _ := json.Marshal(map[string]string{"dropId": dropID, "peerId": "old-pc"})
	rec := sender.local(http.MethodPost, "/api/beam", request, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beam send: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the incompatibility failure", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "failed"
	})
	_, message := outboundState(t, sender, dropID)
	if !strings.Contains(strings.ToLower(message), "encrypt") {
		t.Fatalf("error message is not clear about encryption: %q", message)
	}
	if legacyFileUploads.Load() != 0 {
		t.Fatalf("the sender uploaded to an old peer: %d file requests", legacyFileUploads.Load())
	}

	// Old sender -> new receiver: an offer without e2e is refused up front.
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	oldOffer, _ := json.Marshal(map[string]any{
		"fromId": "old-sender", "fromName": "Old Sender",
		"files": []map[string]any{{"name": "plain.txt", "size": 5, "type": "text/plain"}},
	})
	oldResp, err := http.Post(receiverHTTP.URL+"/api/beam/offer", "application/json", bytes.NewReader(oldOffer))
	if err != nil {
		t.Fatalf("old offer: %v", err)
	}
	var refused struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	decodeErr := json.NewDecoder(oldResp.Body).Decode(&refused)
	oldResp.Body.Close()
	if oldResp.StatusCode != http.StatusUpgradeRequired || refused.OK {
		t.Fatalf("old offer = %d %v, want 426", oldResp.StatusCode, refused)
	}
	if decodeErr != nil || !strings.Contains(strings.ToLower(refused.Error), "encrypt") {
		t.Fatalf("old offer error = %q (%v)", refused.Error, decodeErr)
	}
	if offers := receiver.server.beam.Open(); len(offers) != 0 {
		t.Fatalf("an old sender created an offer: %+v", offers)
	}
}
