package server

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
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
func encryptBeamForTest(t *testing.T, sessionKey []byte, offerID string, fileIndex int, startChunk uint64, plain []byte) []byte {
	t.Helper()
	aead, err := newBeamAEAD(sessionKey)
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

// trafficLog records every request and response body that crosses the
// wrapped handler, both directions, so a test can inspect the whole wire.
type trafficLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *trafficLog) add(data []byte) {
	l.mu.Lock()
	l.buf.Write(data)
	l.buf.WriteByte('\n')
	l.mu.Unlock()
}

func (l *trafficLog) bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.buf.Bytes()...)
}

type captureWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *captureWriter) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}

func (c *captureWriter) Write(p []byte) (int, error) {
	c.body.Write(p)
	return c.ResponseWriter.Write(p)
}

// wireCapture sits in front of the receiver's handler. It records every
// request line, request body, status and response body, and collects offer ids
// from successful offer responses.
type wireCapture struct {
	mu       sync.Mutex
	log      *trafficLog
	offerIDs []string
}

func captureTraffic(next http.Handler) (http.Handler, *wireCapture) {
	wire := &wireCapture{log: &trafficLog{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "capture failed", http.StatusBadRequest)
			return
		}
		r.Body.Close()
		wire.log.add([]byte("REQ " + r.Method + " " + r.URL.RequestURI()))
		if len(body) > 0 {
			wire.log.add(body)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		cw := &captureWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(cw, r)

		wire.log.add([]byte("RESP " + strconv.Itoa(cw.status)))
		if cw.body.Len() > 0 {
			wire.log.add(cw.body.Bytes())
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/beam/offer" && cw.status == http.StatusOK {
			var created struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(cw.body.Bytes(), &created) == nil && created.ID != "" {
				wire.mu.Lock()
				wire.offerIDs = append(wire.offerIDs, created.ID)
				wire.mu.Unlock()
			}
		}
	}), wire
}

func (w *wireCapture) bytes() []byte { return w.log.bytes() }

func (w *wireCapture) offers() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.offerIDs...)
}

// A complete Beam transfer between two Servers must deliver the original byte
// for byte while the file content and every value that could derive the key
// stay off the wire. Two transfers must use different session keys.
func TestBeamTransferEncryptsContentEndToEnd(t *testing.T) {
	sender := newHarness(t)
	receiver := newHarness(t)

	wrapped, wire := captureTraffic(receiver.server.Handler())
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

	// The sender stored the raw pairing token; a passive observer must never
	// see it, the session key or any plaintext.
	known, ok := sender.server.beam.Known(receiver.server.BeamID())
	if !ok || known.Token == "" {
		t.Fatalf("pairing token missing after accept: %+v ok=%v", known, ok)
	}
	offerIDs := wire.offers()
	if len(offerIDs) != 1 {
		t.Fatalf("captured offer ids = %v", offerIDs)
	}
	keyOne, haveKey := receiver.server.beam.SessionKey(offerIDs[0])
	if !haveKey || len(keyOne) != 32 {
		t.Fatalf("receiver has no session key for the first offer")
	}

	captured := wire.bytes()
	if !bytes.Contains(captured, []byte("/api/beam/offer/")) {
		t.Fatalf("the traffic capture missed the transfer (%d bytes)", len(captured))
	}
	if bytes.Contains(captured, marker) {
		t.Fatal("plaintext marker appeared on the wire")
	}
	if bytes.Contains(captured, []byte(known.Token)) {
		t.Fatal("the raw pairing token appeared on the wire")
	}
	if bytes.Contains(captured, []byte(`"uploadToken"`)) || bytes.Contains(captured, []byte(`"pairToken"`)) {
		t.Fatal("a legacy token field appeared on the wire")
	}
	for _, form := range [][]byte{keyOne, []byte(base64.RawURLEncoding.EncodeToString(keyOne)), []byte(hex.EncodeToString(keyOne))} {
		if bytes.Contains(captured, form) {
			t.Fatal("session key material appeared on the wire")
		}
	}
	// Authenticated frames add a header and a tag per chunk, so the captured
	// upload must be larger than the plaintext itself.
	if len(captured) <= len(original) {
		t.Fatalf("captured traffic is too small (%d bytes) to carry %d encrypted bytes", len(captured), len(original))
	}

	// The second batch uses the pairing from the first: no Accept click, no
	// new manual step, a fresh session key, and encrypted the same way.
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
	offerIDs = wire.offers()
	if len(offerIDs) != 2 {
		t.Fatalf("captured offer ids after the second transfer = %v", offerIDs)
	}
	keyTwo, haveSecond := receiver.server.beam.SessionKey(offerIDs[1])
	if !haveSecond || len(keyTwo) != 32 {
		t.Fatal("receiver has no session key for the second offer")
	}
	if bytes.Equal(keyOne, keyTwo) {
		t.Fatal("both transfers reused the same session key")
	}
	captured = wire.bytes()
	if bytes.Contains(captured, secondMarker) {
		t.Fatal("second plaintext marker appeared on the wire")
	}
	for _, form := range [][]byte{keyTwo, []byte(base64.RawURLEncoding.EncodeToString(keyTwo)), []byte(hex.EncodeToString(keyTwo))} {
		if bytes.Contains(captured, form) {
			t.Fatal("second session key material appeared on the wire")
		}
	}
}

// newTestOffer runs the sender half of the v2 key exchange against a fresh
// receiver, accepts on the receiver and returns the derived values.
func newTestOffer(t *testing.T, receiver *harness, baseURL, name string, size int) (string, []byte, string) {
	t.Helper()
	priv, eph, nonce, err := newBeamEphemeral()
	if err != nil {
		t.Fatalf("ephemeral: %v", err)
	}
	offerBody, _ := json.Marshal(map[string]any{
		"fromId": "sender-pc", "fromName": "Sender", "e2e": beamE2EVersion,
		"eph": eph, "nonce": nonce,
		"files": []map[string]any{{"name": name, "size": size, "type": "application/octet-stream"}},
	})
	resp, err := http.Post(baseURL+"/api/beam/offer", "application/json", bytes.NewReader(offerBody))
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	var created struct {
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		E2E   string `json:"e2e"`
		Eph   string `json:"eph"`
		Nonce string `json:"nonce"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if decodeErr != nil || !created.OK || created.ID == "" || created.E2E != beamE2EVersion {
		t.Fatalf("offer was not created: %+v %v", created, decodeErr)
	}
	if !validBeamPublicKey(created.Eph) || !validBeamNonce(created.Nonce) {
		t.Fatalf("offer answer has no valid key exchange: %+v", created)
	}
	transcript := beamSessionTranscript(created.ID, "sender-pc", receiver.server.BeamID(), eph, created.Eph, nonce, created.Nonce)
	sessionKey, err := beamSessionKey(priv, created.Eph, transcript)
	if err != nil {
		t.Fatalf("session key: %v", err)
	}
	if rec := receiver.local(http.MethodPost, "/api/beam/offers/"+created.ID+"/accept", nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body.String())
	}
	return created.ID, sessionKey, beamUploadToken(sessionKey, transcript)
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

// A frame altered on the way, a reordered frame, a wrong key or a missing
// encryption header must all be rejected, and no plaintext may be saved.
func TestBeamRejectsTamperedFramesAndPlaintext(t *testing.T) {
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()

	size := int(beamChunkSize + 100_000) // two chunks, so tampering can hit the first or the second
	plain := bytes.Repeat([]byte("tamper-me-please-"), size/16+1)[:size]

	// 1. A tampered frame with the right token is refused.
	offerID, sessionKey, token := newTestOffer(t, receiver, receiverHTTP.URL, "tamper.bin", size)
	frames := encryptBeamForTest(t, sessionKey, offerID, 0, 0, plain)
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

	// 2. Reordered frames fail authentication: the second frame carries the
	// first frame's chunk index, so the GCM check rejects it.
	offerID, sessionKey, token = newTestOffer(t, receiver, receiverHTTP.URL, "reorder.bin", size)
	frames = encryptBeamForTest(t, sessionKey, offerID, 0, 0, plain)
	firstFrameLen := beamFrameHeader + beamChunkSize + beamFrameTag
	swapped := append(append([]byte{}, frames[firstFrameLen:]...), frames[:firstFrameLen]...)
	resp, reply = postBeamFrames(t, receiverHTTP.URL, offerID, token, beamE2EVersion, 0, 0, swapped)
	if resp.StatusCode == http.StatusOK || reply["error"] != errBeamTampered.Error() {
		t.Fatalf("reordered frames = %d %v", resp.StatusCode, reply)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("reordered transfer saved files: %v", entries)
	}

	// 3. Frames sealed under a different key are refused the same way.
	offerID, _, token = newTestOffer(t, receiver, receiverHTTP.URL, "wrong-key.bin", size)
	wrongKey := make([]byte, 32)
	for i := range wrongKey {
		wrongKey[i] = byte(i + 1)
	}
	wrongFrames := encryptBeamForTest(t, wrongKey, offerID, 0, 0, plain)
	resp, reply = postBeamFrames(t, receiverHTTP.URL, offerID, token, beamE2EVersion, 0, 0, wrongFrames)
	if resp.StatusCode == http.StatusOK || reply["error"] != errBeamTampered.Error() {
		t.Fatalf("wrong-key frame = %d %v", resp.StatusCode, reply)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("wrong-key transfer saved files: %v", entries)
	}

	// 4. A wrong token or an unauthenticated caller is refused before any
	// frame is looked at.
	offerID, sessionKey, token = newTestOffer(t, receiver, receiverHTTP.URL, "no-token.bin", size)
	good := encryptBeamForTest(t, sessionKey, offerID, 0, 0, plain)
	if resp, _ := postBeamFrames(t, receiverHTTP.URL, offerID, "not-the-token", beamE2EVersion, 0, 0, good); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token = %d, want 403", resp.StatusCode)
	}

	// 5. Clear bytes with a valid token and no encryption header are refused.
	resp, reply = postBeamFrames(t, receiverHTTP.URL, offerID, token, "", 0, 0, plain)
	if resp.StatusCode != http.StatusUpgradeRequired || !strings.Contains(strings.ToLower(reply["error"].(string)), "encrypt") {
		t.Fatalf("plaintext frame = %d %v, want 426", resp.StatusCode, reply)
	}
	if entries, _ := os.ReadDir(receiver.store.Root()); len(entries) != 0 {
		t.Fatalf("plaintext request saved files: %v", entries)
	}

	// 6. The legacy multipart door is closed as well.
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

// The offer handshake is tied to the pairing identity: a valid pair key
// authenticates the sender, a wrong key is refused, and the receiver proves
// the pairing back to the sender.
func TestBeamHandshakeAuthenticatesPairing(t *testing.T) {
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()

	token, err := receiver.server.beam.Issue("sender-pc", "Sender")
	if err != nil {
		t.Fatalf("issue pairing: %v", err)
	}
	pairKey := beamPairKeyFromToken(token)
	files := []beam.File{{Name: "nota.txt", Size: 12, Type: "text/plain"}}
	priv, eph, nonce, err := newBeamEphemeral()
	if err != nil {
		t.Fatalf("ephemeral: %v", err)
	}
	offerTranscript := beamOfferTranscript("sender-pc", receiver.server.BeamID(), eph, nonce, beamFilesDigest(files))

	postOffer := func(auth, otherNonce string, otherFiles []beam.File) (int, map[string]any) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{
			"fromId": "sender-pc", "fromName": "Sender", "e2e": beamE2EVersion,
			"eph": eph, "nonce": otherNonce, "auth": auth, "files": otherFiles,
		})
		resp, err := http.Post(receiverHTTP.URL+"/api/beam/offer", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("offer: %v", err)
		}
		defer resp.Body.Close()
		var reply map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
			t.Fatalf("offer reply: %v", err)
		}
		return resp.StatusCode, reply
	}

	// A forged authenticator is refused with a clear message and no offer.
	status, reply := postOffer("AAAA", nonce, files)
	if status != http.StatusUnauthorized || !strings.Contains(strings.ToLower(reply["error"].(string)), "pair") {
		t.Fatalf("forged auth = %d %v", status, reply)
	}
	// An authenticator over a different file list is refused too.
	changed := []beam.File{{Name: "nota.txt", Size: 12}, {Name: "extra.bin", Size: 99}}
	// Recompute the transcript with the changed list but keep the old MAC.
	status, reply = postOffer(beamMAC(pairKey, "offer", offerTranscript), nonce, changed)
	if status != http.StatusUnauthorized {
		t.Fatalf("auth bound to another file list = %d %v", status, reply)
	}
	if offers := receiver.server.beam.Open(); len(offers) != 0 {
		t.Fatalf("rejected handshakes created offers: %+v", offers)
	}

	// A correct authenticator is auto-accepted (no click) and the receiver
	// proves the pairing back.
	status, reply = postOffer(beamMAC(pairKey, "offer", offerTranscript), nonce, files)
	if status != http.StatusOK || reply["ok"] != true || reply["accepted"] != true {
		t.Fatalf("valid auth = %d %v", status, reply)
	}
	offerID, _ := reply["id"].(string)
	receiverEph, _ := reply["eph"].(string)
	receiverNonce, _ := reply["nonce"].(string)
	ack, _ := reply["authAck"].(string)
	if offerID == "" || !validBeamPublicKey(receiverEph) || !validBeamNonce(receiverNonce) || ack == "" {
		t.Fatalf("receiver answer incomplete: %v", reply)
	}
	transcript := beamSessionTranscript(offerID, "sender-pc", receiver.server.BeamID(), eph, receiverEph, nonce, receiverNonce)
	if !beamMACMatches(pairKey, "accept", transcript, ack) {
		t.Fatal("receiver authAck did not verify with the pair key")
	}
	senderKey, err := beamSessionKey(priv, receiverEph, transcript)
	if err != nil {
		t.Fatalf("sender session key: %v", err)
	}
	receiverKey, ok := receiver.server.beam.SessionKey(offerID)
	if !ok || !bytes.Equal(senderKey, receiverKey) {
		t.Fatal("sender and receiver derived different session keys")
	}
}

// A sender paired with an identity that cannot prove the pairing (an
// impostor answering with the wrong ack) must refuse before sending a byte.
func TestBeamRefusesUnprovenReceiver(t *testing.T) {
	_, rogueEph, rogueNonce, err := newBeamEphemeral()
	if err != nil {
		t.Fatalf("ephemeral: %v", err)
	}
	var uploads atomic.Int32
	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/beam/offer" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "id": "rogue-offer", "accepted": true, "e2e": beamE2EVersion,
				"eph": rogueEph, "nonce": rogueNonce, "authAck": "AAAA",
			})
			return
		}
		if strings.Contains(r.URL.Path, "/file/") {
			uploads.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer rogue.Close()

	sender := newHarness(t)
	if err := sender.server.beam.Remember("rogue-pc", "Rogue PC", rogue.URL, "my-pairing-token"); err != nil {
		t.Fatalf("remember: %v", err)
	}
	sender.server.SetPeers([]discovery.Service{{Name: "Rogue PC", URL: rogue.URL, ID: "rogue-pc", Beam: true}})
	dropID := createDrop(t, sender, "confidencial.txt", []byte("only for the real PC"))
	request, _ := json.Marshal(map[string]string{"dropId": dropID, "peerId": "rogue-pc"})
	rec := sender.local(http.MethodPost, "/api/beam", request, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beam send: %d %s", rec.Code, rec.Body.String())
	}
	waitFor(t, "the unproven receiver failure", 10*time.Second, func() bool {
		state, _ := outboundState(t, sender, dropID)
		return state == "failed"
	})
	_, message := outboundState(t, sender, dropID)
	if !strings.Contains(strings.ToLower(message), "pair") {
		t.Fatalf("error message does not mention the pairing: %q", message)
	}
	if uploads.Load() != 0 {
		t.Fatalf("the sender uploaded to an unproven receiver: %d file requests", uploads.Load())
	}
}

// An old HandDrop must never receive the file in clear text: the new sender
// refuses to upload when the receiver does not confirm the encrypted protocol,
// and the new receiver refuses an offer from an old sender.
func TestBeamRefusesIncompatiblePeers(t *testing.T) {
	// New sender -> old receiver stub that answers the offer without v2.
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

	// Old sender -> new receiver: offers without e2e, or with the old v1
	// version, are refused up front with a clear message.
	receiver := newHarness(t)
	receiverHTTP := httptest.NewServer(receiver.server.Handler())
	defer receiverHTTP.Close()
	for _, version := range []string{"", "v1"} {
		oldOffer, _ := json.Marshal(map[string]any{
			"fromId": "old-sender", "fromName": "Old Sender", "e2e": version,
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
			t.Fatalf("offer e2e=%q = %d %v, want 426", version, oldResp.StatusCode, refused)
		}
		if decodeErr != nil || !strings.Contains(strings.ToLower(refused.Error), "encrypt") {
			t.Fatalf("offer e2e=%q error = %q (%v)", version, refused.Error, decodeErr)
		}
	}
	if offers := receiver.server.beam.Open(); len(offers) != 0 {
		t.Fatalf("an old sender created an offer: %+v", offers)
	}
}
