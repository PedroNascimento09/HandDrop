// End-to-end encryption for Beam file transfers.
//
// The file key is never derived from a value that travels in clear. Each
// transfer runs an authenticated ephemeral X25519 key exchange:
//
//   - Both sides derive a pair authentication key from the pairing material
//     Beam already stores: K_pair = HKDF-SHA256(sha256(pairing token)).
//     The receiver keeps sha256(token) on disk; the sender keeps the raw token
//     it got when the pair was accepted. The raw token is never sent again.
//   - The sender offers an ephemeral public key and a nonce, plus an HMAC
//     with K_pair over the offer transcript (sender id, receiver id, key,
//     nonce, file list digest). The receiver verifies it before auto-accepting.
//   - The receiver answers with its own ephemeral public key, a nonce and an
//     HMAC with K_pair over the full transcript. The sender verifies it before
//     sending a byte.
//   - The session key is HKDF-SHA256(X25519(ephemeral keys), transcript hash).
//     A passive observer sees only public keys, nonces and MACs.
//   - On the first Accept the receiver sends the new pairing token encrypted
//     under a key derived from the session key, so it also stays off the wire.
//
// Every file then travels as a sequence of authenticated frames:
//
//	[4-byte big-endian ciphertext length][ciphertext + 16-byte GCM tag]
//
// The nonce binds the frame to its file index and chunk number, the key is
// unique per transfer session, and the additional authenticated data binds it
// to the offer id. A flipped byte, a reordered frame, a frame from another
// offer or a wrong key all fail the GCM check before a single plaintext byte
// is written to disk.

package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/PedroNascimento09/handdrop/internal/beam"
)

const (
	// beamE2EVersion is announced in offers and required on every file part.
	// A peer that does not announce it is refused instead of receiving
	// plaintext.
	beamE2EVersion = "v2"

	// beamChunkSize is the plaintext size of one authenticated frame. One
	// mebibyte keeps syscalls and framing cheap on a fast link; a dropped
	// Wi-Fi resends at most this frame when it resumes.
	beamChunkSize = 1 << 20

	beamFrameHeader = 4
	beamFrameTag    = 16
)

var errBeamTampered = errors.New("encrypted frame failed authentication")

// ----------------------------------------------------------------- handshake

// beamPairKeyFromHash derives the pair authentication key from the stored
// hex hash of the pairing token (receiver side).
func beamPairKeyFromHash(hashHex string) ([]byte, error) {
	raw, err := hex.DecodeString(hashHex)
	if err != nil || len(raw) != sha256.Size {
		return nil, errors.New("invalid pairing identity")
	}
	return hkdf.Key(sha256.New, raw, []byte("handdrop-beam-pair-v1"), "pair auth key", 32)
}

// beamPairKeyFromToken derives the same key from the raw pairing token the
// sender stored when the pair was accepted.
func beamPairKeyFromToken(token string) []byte {
	if token == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(token))
	key, err := beamPairKeyFromHash(hex.EncodeToString(sum[:]))
	if err != nil {
		return nil
	}
	return key
}

func beamFilesDigest(files []beam.File) string {
	h := sha256.New()
	for _, file := range files {
		fmt.Fprintf(h, "%s\x00%d\x00%s\x00", file.Name, file.Size, file.Rel)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// beamOfferTranscript binds the offer to both identities, the file list and
// the sender's fresh key material.
func beamOfferTranscript(fromID, toID, senderEph, senderNonce, filesDigest string) []byte {
	return []byte(strings.Join([]string{
		"handdrop-beam-v2-offer", fromID, toID, senderEph, senderNonce, filesDigest,
	}, "\x00"))
}

// beamSessionTranscript binds the session key to the offer id and both halves
// of the key exchange.
func beamSessionTranscript(offerID, fromID, toID, senderEph, receiverEph, senderNonce, receiverNonce string) []byte {
	return []byte(strings.Join([]string{
		"handdrop-beam-v2-session", offerID, fromID, toID, senderEph, receiverEph, senderNonce, receiverNonce,
	}, "\x00"))
}

func beamMAC(key []byte, label string, transcript []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(label))
	mac.Write([]byte{0})
	mac.Write(transcript)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func beamMACMatches(key []byte, label string, transcript []byte, got string) bool {
	if len(key) == 0 || got == "" {
		return false
	}
	want := beamMAC(key, label, transcript)
	return hmac.Equal([]byte(want), []byte(got))
}

// newBeamEphemeral creates one fresh X25519 key pair and a random nonce for a
// single transfer.
func newBeamEphemeral() (*ecdh.PrivateKey, string, string, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", "", err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", "", err
	}
	return priv, base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(nonce), nil
}

func validBeamPublicKey(value string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(raw) == 32
}

func validBeamNonce(value string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(raw) == 16
}

func beamSessionKey(priv *ecdh.PrivateKey, peerEph string, transcript []byte) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(peerEph)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("invalid peer key")
	}
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, errors.New("invalid peer key")
	}
	shared, err := priv.ECDH(pub)
	if err != nil {
		return nil, errors.New("invalid peer key")
	}
	salt := sha256.Sum256(transcript)
	key, err := hkdf.Key(sha256.New, shared, salt[:], "handdrop-beam-v2 session key", 32)
	if err != nil || len(key) != 32 {
		return nil, errors.New("could not derive the session key")
	}
	return key, nil
}

// beamUploadToken derives the bearer token that authorises upload requests
// from the session key. It is one-way: a bearer token on the wire cannot be
// turned back into the session key, and every transfer gets a different one.
func beamUploadToken(sessionKey, transcript []byte) string {
	salt := sha256.Sum256(transcript)
	token, err := hkdf.Key(sha256.New, sessionKey, salt[:], "handdrop-beam-v2 upload token", 32)
	if err != nil || len(token) != 32 {
		// HKDF only fails on an invalid length, which cannot happen here.
		return base64.RawURLEncoding.EncodeToString(sessionKey)
	}
	return base64.RawURLEncoding.EncodeToString(token)
}

// encryptBeamGrant seals the new pairing token so only the sender holding the
// session key can read it.
func encryptBeamGrant(sessionKey []byte, token string) (string, error) {
	aead, err := newBeamAEAD(sessionKey)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, []byte(token), []byte("handdrop-beam-v2-pair-grant"))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func decryptBeamGrant(sessionKey []byte, grant string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(grant)
	if err != nil || len(raw) < 12+16 {
		return "", errors.New("invalid pairing grant")
	}
	aead, err := newBeamAEAD(sessionKey)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, raw[:12], raw[12:], []byte("handdrop-beam-v2-pair-grant"))
	if err != nil {
		return "", errors.New("invalid pairing grant")
	}
	return string(plain), nil
}

// ------------------------------------------------------------- frame crypto

func newBeamAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// beamNonce is unique per (session, file index, chunk number): the key is
// unique per session, and the nonce carries the file index and chunk number.
func beamNonce(fileIndex int, chunk uint64) []byte {
	nonce := make([]byte, 12)
	if fileIndex < 0 || fileIndex > math.MaxUint32 {
		fileIndex = 0
	}
	binary.BigEndian.PutUint32(nonce[0:4], uint32(fileIndex))
	binary.BigEndian.PutUint64(nonce[4:12], chunk)
	return nonce
}

// beamAAD ties a frame to this offer and this file, so frames cannot be
// replayed into another transfer.
func beamAAD(offerID string, fileIndex int) []byte {
	return []byte(fmt.Sprintf("handdrop-beam-v2|%s|%d", offerID, fileIndex))
}

// beamEncryptedSize is the exact wire length of the encrypted form of plain
// plaintext bytes. It lets the sender set a correct Content-Length.
func beamEncryptedSize(plain int64) int64 {
	if plain <= 0 {
		return 0
	}
	chunks := (plain + beamChunkSize - 1) / beamChunkSize
	return plain + chunks*(beamFrameHeader+beamFrameTag)
}

// beamEncryptReader turns plaintext into authenticated frames on the fly, so
// a large file never has to fit in memory.
type beamEncryptReader struct {
	aead       cipher.AEAD
	src        io.Reader
	aad        []byte
	fileIndex  int
	chunk      uint64
	plain      []byte
	frame      []byte
	pending    []byte
	done       bool
	plainSent  int64
	report     func(int64)
	lastReport int64
}

func newBeamEncryptReader(aead cipher.AEAD, src io.Reader, offerID string, fileIndex int, startChunk uint64, report func(int64)) *beamEncryptReader {
	return &beamEncryptReader{
		aead:      aead,
		src:       src,
		aad:       beamAAD(offerID, fileIndex),
		fileIndex: fileIndex,
		chunk:     startChunk,
		plain:     make([]byte, beamChunkSize),
		frame:     make([]byte, beamFrameHeader+beamChunkSize+beamFrameTag),
		report:    report,
	}
}

func (r *beamEncryptReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.done {
			return 0, io.EOF
		}
		n, err := io.ReadFull(r.src, r.plain)
		if err == io.EOF {
			r.done = true
			return 0, io.EOF
		}
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return 0, err
		}
		if n == 0 {
			r.done = true
			return 0, io.EOF
		}
		if err != nil {
			// io.ErrUnexpectedEOF: the final, shorter chunk.
			r.done = true
		}
		// Seal straight into the reusable frame buffer. Each file part sends
		// many 1 MiB frames, so allocating two buffers per frame made the GC
		// work harder than the encryption itself.
		sealed := r.aead.Seal(r.frame[beamFrameHeader:beamFrameHeader], beamNonce(r.fileIndex, r.chunk), r.plain[:n], r.aad)
		binary.BigEndian.PutUint32(r.frame[:beamFrameHeader], uint32(len(sealed)))
		r.pending = r.frame[:beamFrameHeader+len(sealed)]
		r.chunk++
		r.plainSent += int64(n)
		if r.report != nil && r.plainSent > r.lastReport {
			r.lastReport = r.plainSent
			r.report(r.plainSent)
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

// decryptBeamFrames reads authenticated frames from src and writes plaintext
// to dst. It stops after expected bytes. A frame that fails authentication
// returns errBeamTampered; a cut connection returns the transport error.
func decryptBeamFrames(aead cipher.AEAD, src io.Reader, dst io.Writer, offerID string, fileIndex int, chunkStart uint64, expected int64) (int64, error) {
	var written int64
	chunk := chunkStart
	header := make([]byte, beamFrameHeader)
	aad := beamAAD(offerID, fileIndex)
	// One ciphertext buffer and one plaintext buffer serve the whole part;
	// reusing them avoids 1 MiB allocations for every frame received.
	frame := make([]byte, beamChunkSize+beamFrameTag)
	plainBuf := make([]byte, 0, beamChunkSize)

	for written < expected {
		if _, err := io.ReadFull(src, header); err != nil {
			return written, err
		}
		length := int(binary.BigEndian.Uint32(header))
		if length <= beamFrameTag || length > beamChunkSize+beamFrameTag {
			return written, errBeamTampered
		}
		if _, err := io.ReadFull(src, frame[:length]); err != nil {
			return written, err
		}
		plain, err := aead.Open(plainBuf[:0], beamNonce(fileIndex, chunk), frame[:length], aad)
		if err != nil {
			return written, errBeamTampered
		}
		if int64(len(plain)) > expected-written {
			return written, errBeamTampered
		}
		if _, err := dst.Write(plain); err != nil {
			return written, err
		}
		written += int64(len(plain))
		chunk++
	}
	return written, nil
}
