package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// removeInstaller deletes the downloaded fixture before t.TempDir cleans up.
// A freshly written .exe can still be open by Windows Defender for a moment,
// and RemoveAll then fails with "the directory is not empty" — a green test
// reported as a failure. Retrying costs nothing and keeps the run stable.
func removeInstaller(directory, asset string) {
	target := filepath.Join(directory, asset)
	for attempt := 0; attempt < 20; attempt++ {
		if err := os.Remove(target); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestPrepareReportsProgressAndVerifies(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the automatic installer is Windows-only")
	}
	const asset = "handdrop-setup_0.2.0_windows_amd64.exe"
	installer := []byte(strings.Repeat("handdrop-installer", 4096))
	sum := sha256.Sum256(installer)
	assetPath := "/" + Repository + "/releases/download/v0.2.0/" + asset
	checksumPath := "/" + Repository + "/releases/download/v0.2.0/installer-checksums.txt"

	client := &http.Client{Transport: fakeTransport(func(request *http.Request) (*http.Response, error) {
		var body []byte
		switch request.URL.Path {
		case checksumPath:
			body = []byte(hex.EncodeToString(sum[:]) + " *" + asset + "\n")
		case assetPath:
			body = installer
		default:
			t.Fatalf("unexpected update request %s", request.URL)
		}
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
			Header:        make(http.Header),
			Request:       request,
		}, nil
	})}
	info := &Info{
		Available:   true,
		CanInstall:  true,
		Version:     "0.2.0",
		AssetName:   asset,
		AssetURL:    "https://github.com" + assetPath,
		ChecksumURL: "https://github.com" + checksumPath,
	}
	directory := t.TempDir()
	t.Cleanup(func() { removeInstaller(directory, asset) })
	var progress []Progress
	path, err := Prepare(context.Background(), client, info, directory, func(p Progress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(directory, asset) {
		t.Fatalf("installer path %q, wanted %q", path, filepath.Join(directory, asset))
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, installer) {
		t.Fatal("the installer bytes changed")
	}

	var stages []string
	sawBytes := false
	for _, p := range progress {
		stages = append(stages, p.Stage)
		if p.Stage == StageDownloading && p.Downloaded > 0 && p.Downloaded <= p.Total {
			sawBytes = true
		}
	}
	if len(stages) == 0 || stages[0] != StageChecking {
		t.Fatalf("progress did not start with checking: %v", stages)
	}
	if !sawBytes {
		t.Fatalf("progress never reported downloaded bytes: %+v", progress)
	}
	if stages[len(stages)-1] != StageVerifying {
		t.Fatalf("progress ended at %q, wanted verifying before the server marks it ready", stages[len(stages)-1])
	}
	if progress[len(progress)-1].Total != int64(len(installer)) {
		t.Fatalf("final total %d, wanted %d", progress[len(progress)-1].Total, len(installer))
	}
}

func TestPrepareRejectsAWrongChecksum(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the automatic installer is Windows-only")
	}
	const asset = "handdrop-setup_0.2.0_windows_amd64.exe"
	assetPath := "/" + Repository + "/releases/download/v0.2.0/" + asset
	checksumPath := "/" + Repository + "/releases/download/v0.2.0/installer-checksums.txt"
	client := &http.Client{Transport: fakeTransport(func(request *http.Request) (*http.Response, error) {
		var body []byte
		switch request.URL.Path {
		case checksumPath:
			body = []byte(strings.Repeat("0", 64) + " *" + asset + "\n")
		case assetPath:
			body = []byte("not the installer the checksum names")
		default:
			t.Fatalf("unexpected update request %s", request.URL)
		}
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
			Header:        make(http.Header),
			Request:       request,
		}, nil
	})}
	info := &Info{
		Available:   true,
		CanInstall:  true,
		AssetName:   asset,
		AssetURL:    "https://github.com" + assetPath,
		ChecksumURL: "https://github.com" + checksumPath,
	}
	directory := t.TempDir()
	t.Cleanup(func() { removeInstaller(directory, asset) })
	if _, err := Prepare(context.Background(), client, info, directory, nil); err == nil {
		t.Fatal("accepted an installer with the wrong checksum")
	}
	if _, err := os.Stat(filepath.Join(directory, asset)); !os.IsNotExist(err) {
		t.Fatalf("the rejected installer was left behind: %v", err)
	}
}
