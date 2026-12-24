package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestCompareDottedVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"v0.1.1", "0.1.0", 1},
		{"0.1.0", "0.2.0", -1},
		{"0.1.1.1", "0.1.1", 1},
		{"1.0", "1.0.0", 0},
		{"v2.0.0-beta", "1.9.9", 1},
	}
	for _, item := range cases {
		if got := Compare(item.a, item.b); got != item.want {
			t.Fatalf("Compare(%q, %q)=%d, wanted %d", item.a, item.b, got, item.want)
		}
	}
}

func TestInstallerNameIsOneUniversalSetup(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		if got := InstallerName("v0.2.0", arch); got != "handdrop-setup_0.2.0_windows.exe" {
			t.Fatalf("InstallerName(%q) = %q, want the single Windows setup", arch, got)
		}
	}
}

func TestCheckFindsInstallerAndChecksum(t *testing.T) {
	asset := InstallerName("0.2.0", runtime.GOARCH)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"html_url": "https://github.com/PedroNascimento09/HandDrop/releases/tag/v0.2.0",
			"assets": []map[string]string{
				{"name": asset, "browser_download_url": "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.2.0/" + asset},
				{"name": "installer-checksums.txt", "browser_download_url": "https://github.com/PedroNascimento09/HandDrop/releases/download/v0.2.0/installer-checksums.txt"},
			},
		})
	}))
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "0.1.0", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || !info.CanInstall || info.Version != "0.2.0" {
		t.Fatalf("unexpected update: %+v", info)
	}
	if info.AssetName != asset {
		t.Fatalf("asset %q, wanted %q", info.AssetName, asset)
	}
}

func TestIncompleteReleaseIsNotOffered(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"assets":   []map[string]string{},
		})
	}))
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "0.1.0", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if info.Available || info.CanInstall {
		t.Fatalf("offered an incomplete release: %+v", info)
	}
}

func TestChecksumFor(t *testing.T) {
	body := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  handdrop-setup_0.2.0_windows_amd64.exe\n")
	if got := checksumFor(body, "handdrop-setup_0.2.0_windows_amd64.exe"); len(got) != 64 {
		t.Fatalf("checksum not found: %q", got)
	}
}
