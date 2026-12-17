package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/PedroNascimento09/handdrop/internal/config"
	"github.com/PedroNascimento09/handdrop/internal/drops"
	"github.com/PedroNascimento09/handdrop/internal/pair"
	"github.com/PedroNascimento09/handdrop/internal/session"
	"github.com/PedroNascimento09/handdrop/internal/storage"
	"github.com/PedroNascimento09/handdrop/internal/trust"
)

func newBenchServer(b *testing.B, label string) *Server {
	b.Helper()
	root := b.TempDir()
	b.Setenv("HANDDROP_CONFIG", filepath.Join(root, "config.json"))
	store, err := storage.New(filepath.Join(root, "photos"), nil)
	if err != nil {
		b.Fatalf("store: %v", err)
	}
	cfg := config.Default()
	cfg.DeviceName = label
	sess := session.New(cfg.DeviceName, 10*time.Minute)
	trusted := trust.New(30 * 24 * time.Hour)
	pairs, err := pair.New(filepath.Join(root, "paired.json"), 30*24*time.Hour)
	if err != nil {
		b.Fatalf("pairs: %v", err)
	}
	srv := New(cfg, sess, store, trusted, pairs, "http://192.168.1.45:8778")
	srv.hotspotProbe = nil
	b.Cleanup(func() { srv.Close() })
	return srv
}

// The old phone page sent 1 MiB chunks. The current page sends 4 MiB chunks
// through the same endpoint, so this measures the chunk-size change end to end
// (all chunks, the final commit and the response round trips).
func BenchmarkPhoneChunkOld1MiB(b *testing.B) { benchPhoneChunkUpload(b, 1<<20) }
func BenchmarkPhoneChunkNew4MiB(b *testing.B) { benchPhoneChunkUpload(b, 4<<20) }

func benchPhoneChunkUpload(b *testing.B, chunkSize int) {
	const totalSize = 32 << 20
	payload := make([]byte, totalSize)
	for i := range payload {
		payload[i] = byte((i*29 + 11) % 251)
	}
	srv := newBenchServer(b, "PC")
	token, _, err := srv.pairs.Issue("Bench Phone")
	if err != nil {
		b.Fatalf("pair phone: %v", err)
	}
	httpServer := httptest.NewServer(srv.Handler())
	defer httpServer.Close()
	client := httpServer.Client()

	b.SetBytes(totalSize)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		if err := os.RemoveAll(srv.store.Root()); err != nil {
			b.Fatalf("reset store: %v", err)
		}
		binary.LittleEndian.PutUint64(payload[:8], uint64(i+1))
		id := fmt.Sprintf("bench-upload-%d", i)
		name := fmt.Sprintf("bench-%d.png", i)
		b.StartTimer()
		for offset := 0; offset < totalSize; offset += chunkSize {
			end := offset + chunkSize
			if end > totalSize {
				end = totalSize
			}
			req, err := http.NewRequest(http.MethodPost, httpServer.URL+"/api/phone/chunk", bytes.NewReader(payload[offset:end]))
			if err != nil {
				b.Fatalf("request: %v", err)
			}
			req.AddCookie(&http.Cookie{Name: phoneCookie, Value: token})
			req.Header.Set("X-Upload-Id", id)
			req.Header.Set("X-Upload-Offset", strconv.Itoa(offset))
			req.Header.Set("X-Upload-Size", strconv.Itoa(totalSize))
			req.Header.Set("X-Upload-Name", name)
			resp, err := client.Do(req)
			if err != nil {
				b.Fatalf("chunk %d: %v", offset/chunkSize, err)
			}
			raw, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil || resp.StatusCode != http.StatusOK {
				b.Fatalf("chunk %d = %d %s (%v)", offset/chunkSize, resp.StatusCode, raw, readErr)
			}
		}
	}
	b.StopTimer()
}

func writeBeamBenchFile(b *testing.B, path string, size int64, mark byte) {
	b.Helper()
	f, err := os.Create(path)
	if err != nil {
		b.Fatalf("create %s: %v", path, err)
	}
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = byte((i*17 + int(mark)) % 251)
	}
	written := int64(0)
	for written < size {
		n := int64(len(buf))
		if left := size - written; n > left {
			n = left
		}
		if _, err := f.Write(buf[:n]); err != nil {
			f.Close()
			b.Fatalf("write %s: %v", path, err)
		}
		written += n
	}
	if err := f.Close(); err != nil {
		b.Fatalf("close %s: %v", path, err)
	}
}

func newBenchBeamOffer(b *testing.B, srv *Server, baseURL string, files []drops.File) (string, []byte, string) {
	b.Helper()
	priv, eph, nonce, err := newBeamEphemeral()
	if err != nil {
		b.Fatalf("ephemeral: %v", err)
	}
	list := make([]map[string]any, 0, len(files))
	for _, file := range files {
		list = append(list, map[string]any{"name": file.Name, "size": file.Size, "type": file.Type})
	}
	body, err := json.Marshal(map[string]any{
		"fromId": "sender-pc", "fromName": "Sender", "e2e": beamE2EVersion,
		"eph": eph, "nonce": nonce, "files": list,
	})
	if err != nil {
		b.Fatalf("offer body: %v", err)
	}
	resp, err := http.Post(baseURL+"/api/beam/offer", "application/json", bytes.NewReader(body))
	if err != nil {
		b.Fatalf("offer: %v", err)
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
		b.Fatalf("offer was not created: %+v %v", created, decodeErr)
	}
	transcript := beamSessionTranscript(created.ID, "sender-pc", srv.BeamID(), eph, created.Eph, nonce, created.Nonce)
	sessionKey, err := beamSessionKey(priv, created.Eph, transcript)
	if err != nil {
		b.Fatalf("session key: %v", err)
	}
	if _, ok := srv.beam.Accept(created.ID); !ok {
		b.Fatal("receiver did not accept the benchmark offer")
	}
	return created.ID, sessionKey, beamUploadToken(sessionKey, transcript)
}

// uploadBeamSequential is the sender path before two files travelled at once:
// each file is fully sent and acknowledged before the next one starts.
func uploadBeamSequential(base, offerID, token string, key []byte, drop drops.Drop) error {
	for index, file := range drop.Files {
		var offset int64
		attempts := 0
		for {
			received, retryable, err := sendBeamPart(beamTransferClient, base, offerID, token, key, index, file.Path, file.Size, offset, nil)
			if err == nil {
				break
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
	return finishBeam(beamTransferClient, base, offerID, token)
}

func BenchmarkBeamTwoFilesOldSerial(b *testing.B)   { benchBeamTwoFiles(b, true) }
func BenchmarkBeamTwoFilesNewParallel(b *testing.B) { benchBeamTwoFiles(b, false) }

func benchBeamTwoFiles(b *testing.B, serial bool) {
	const fileSize = 16 << 20
	dir := b.TempDir()
	names := []string{"beam-a.bin", "beam-b.bin"}
	files := make([]drops.File, len(names))
	for i, name := range names {
		path := filepath.Join(dir, name)
		writeBeamBenchFile(b, path, fileSize, byte(i+1))
		files[i] = drops.File{ID: name, Name: name, Path: path, Size: fileSize, Type: "application/octet-stream"}
	}
	receiver := newBenchServer(b, "Receiver PC")
	receiverHTTP := httptest.NewServer(receiver.Handler())
	defer receiverHTTP.Close()
	sender := &Server{}
	drop := drops.Drop{ID: "beam-bench", Files: files}

	b.SetBytes(fileSize * int64(len(files)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		if err := os.RemoveAll(receiver.store.Root()); err != nil {
			b.Fatalf("reset receiver: %v", err)
		}
		for index, file := range files {
			f, err := os.OpenFile(file.Path, os.O_WRONLY, 0o600)
			if err != nil {
				b.Fatalf("open benchmark file: %v", err)
			}
			var mark [2]byte
			mark[0] = byte(i + 1)
			mark[1] = byte(index + 1)
			if _, err := f.WriteAt(mark[:], 0); err != nil {
				f.Close()
				b.Fatalf("mark benchmark file: %v", err)
			}
			f.Close()
		}
		offerID, key, token := newBenchBeamOffer(b, receiver, receiverHTTP.URL, files)
		b.StartTimer()
		var err error
		if serial {
			err = uploadBeamSequential(receiverHTTP.URL, offerID, token, key, drop)
		} else {
			err = sender.uploadBeam(receiverHTTP.URL, offerID, token, key, drop, nil)
		}
		if err != nil {
			b.Fatalf("beam upload: %v", err)
		}
	}
	b.StopTimer()
}
