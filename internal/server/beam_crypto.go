// End-to-end encryption for Beam file transfers.
//
// Both PCs already share a per-offer upload secret: the receiver creates it
// when the offer is accepted and the sender reads the same value as its
// upload token. Each side derives the same AES-256-GCM key from that secret
// with HKDF, so there is no new manual step for the user and no key material
// beyond the existing pairing flow.
//
// Every file travels as a sequence of authenticated frames:
//
//	[4-byte big-endian ciphertext length][ciphertext + 16-byte GCM tag]
//
// The nonce binds the frame to its file index and chunk number, and the
// additional authenticated data binds it to the offer id. A flipped byte, a
// reordered frame, a frame from another offer or a wrong key all fail the GCM
// check before a single plaintext byte is written to disk.

package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	// beamE2EVersion is announced in offers and required on every file part.
	// A peer that does not announce it is refused instead of receiving
	// plaintext.
	beamE2EVersion = "v1"

	// beamChunkSize is the plaintext size of one authenticated frame. Small
	// enough that a dropped Wi-Fi resumes close to the cut, large enough that
	// the framing overhead stays negligible.
	beamChunkSize = 256 << 10

	beamFrameHeader = 4
	beamFrameTag    = 16
)

var errBeamTampered = errors.New("encrypted frame failed authentication")

// beamE2EKey derives the per-offer file key from the shared upload secret.
func beamE2EKey(secret string) []byte {
	key, err := hkdf.Key(sha256.New, []byte(secret), []byte("handdrop-beam-e2e-v1"), "beam file key", 32)
	if err != nil || len(key) != 32 {
		sum := sha256.Sum256([]byte("handdrop-beam-e2e-v1\x00" + secret))
		return sum[:]
	}
	return key
}

func newBeamAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// beamNonce is unique per offer (the key is per offer) and per frame: the
// file index and the chunk number within that file.
func beamNonce(fileIndex int, chunk uint64) []byte {
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint32(nonce[0:4], uint32(fileIndex))
	binary.BigEndian.PutUint64(nonce[4:12], chunk)
	return nonce
}

// beamAAD ties a frame to this offer and this file, so frames cannot be
// replayed into another transfer.
func beamAAD(offerID string, fileIndex int) []byte {
	return []byte(fmt.Sprintf("handdrop-beam-e2e-v1|%s|%d", offerID, fileIndex))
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
		sealed := r.aead.Seal(nil, beamNonce(r.fileIndex, r.chunk), r.plain[:n], r.aad)
		frame := make([]byte, beamFrameHeader+len(sealed))
		binary.BigEndian.PutUint32(frame[:beamFrameHeader], uint32(len(sealed)))
		copy(frame[beamFrameHeader:], sealed)
		r.pending = frame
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

	for written < expected {
		if _, err := io.ReadFull(src, header); err != nil {
			return written, err
		}
		length := int(binary.BigEndian.Uint32(header))
		if length <= beamFrameTag || length > beamChunkSize+beamFrameTag {
			return written, errBeamTampered
		}
		frame := make([]byte, length)
		if _, err := io.ReadFull(src, frame); err != nil {
			return written, err
		}
		plain, err := aead.Open(nil, beamNonce(fileIndex, chunk), frame, aad)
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
