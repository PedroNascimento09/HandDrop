package update

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"
)

func releaseFixture(tag string, published time.Time) map[string]any {
	asset := InstallerName(normalize(tag), runtime.GOARCH)
	return map[string]any{
		"tag_name":     tag,
		"html_url":     "https://github.com/PedroNascimento09/HandDrop/releases/tag/" + tag,
		"published_at": published.UTC().Format(time.RFC3339),
		"assets": []map[string]string{
			{"name": asset, "browser_download_url": "https://github.com/PedroNascimento09/HandDrop/releases/download/" + tag + "/" + asset},
			{"name": "installer-checksums.txt", "browser_download_url": "https://github.com/PedroNascimento09/HandDrop/releases/download/" + tag + "/installer-checksums.txt"},
		},
	}
}

func newestServer(t *testing.T, latest map[string]any, current map[string]any, tagHits *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(latest)
		case "/releases/tags/v1.3.3":
			*tagHits++
			if current == nil {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(current)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestCheckAcceptsALowerNumberWhenItsReleaseIsNewer(t *testing.T) {
	currentAt := time.Date(2026, 12, 1, 21, 1, 0, 0, time.UTC)
	latestAt := time.Date(2026, 12, 2, 20, 18, 0, 0, time.UTC)
	tagHits := 0
	server := newestServer(t, releaseFixture("v0.1.4", latestAt), releaseFixture("v1.3.3", currentAt), &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "1.3.3", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || !info.CanInstall || info.Version != "0.1.4" {
		t.Fatalf("the release published after 1.3.3 was not offered: %+v", info)
	}
	if info.AssetName != InstallerName("0.1.4", runtime.GOARCH) {
		t.Fatalf("asset %q", info.AssetName)
	}
	if tagHits != 1 {
		t.Fatalf("current release looked up %d times, wanted 1", tagHits)
	}
}

func TestCheckKeepsTheNumberOrderWhenTheLowerReleaseIsOlder(t *testing.T) {
	currentAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	latestAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tagHits := 0
	server := newestServer(t, releaseFixture("v0.1.4", latestAt), releaseFixture("v1.3.3", currentAt), &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "1.3.3", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if info.Available {
		t.Fatalf("an older publication was offered as an update: %+v", info)
	}
	if tagHits != 1 {
		t.Fatalf("current release looked up %d times, wanted 1", tagHits)
	}
}

func TestCheckDoesNotLookUpTheTagForANormalUpgrade(t *testing.T) {
	tagHits := 0
	server := newestServer(t, releaseFixture("v1.3.5", time.Now()), nil, &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "1.3.3", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.Version != "1.3.5" {
		t.Fatalf("normal upgrade not offered: %+v", info)
	}
	if tagHits != 0 {
		t.Fatalf("normal upgrade still looked up the current tag %d times", tagHits)
	}
}

func TestCheckKeepsWorkingAfterTheLineSwitch(t *testing.T) {
	tagHits := 0
	server := newestServer(t, releaseFixture("v1.3.5", time.Now()), nil, &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "0.1.4", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.Version != "1.3.5" {
		t.Fatalf("a future release after 0.1.4 was not offered: %+v", info)
	}
	if tagHits != 0 {
		t.Fatalf("future release looked up the current tag %d times", tagHits)
	}
}

func TestCheckDoesNotDowngradeWhenTheCurrentReleaseIsUnknown(t *testing.T) {
	tagHits := 0
	server := newestServer(t, releaseFixture("v0.1.4", time.Now()), nil, &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "1.3.3.1", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if info.Available {
		t.Fatalf("a local build with no release was downgraded: %+v", info)
	}
	if tagHits != 0 {
		t.Fatalf("unknown current version reached the tag endpoint %d times", tagHits)
	}
}

func TestCheckDoesNotLookUpTheTagWhenAlreadyOnTheLatest(t *testing.T) {
	tagHits := 0
	server := newestServer(t, releaseFixture("v0.1.4", time.Now()), nil, &tagHits)
	defer server.Close()

	info, err := checkAt(context.Background(), server.Client(), "0.1.4", server.URL+"/releases/latest")
	if err != nil {
		t.Fatal(err)
	}
	if info.Available {
		t.Fatalf("the installed release was offered again: %+v", info)
	}
	if tagHits != 0 {
		t.Fatalf("same release looked up the tag %d times", tagHits)
	}
}
