// Package update checks the public GitHub releases and installs a newer
// Windows build when the user asks for it. It deliberately has no background
// updater of its own: the server decides when to check, and the window decides
// when to install.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Repository is the public source of releases. Keeping it here means the
// update client and the release workflow cannot drift apart silently.
const Repository = "PedroNascimento09/HandDrop"

const (
	latestAPI  = "https://api.github.com/repos/" + Repository + "/releases/latest"
	releaseDir = "https://github.com/" + Repository + "/releases/download/"
	maxRelease = 2 << 20
	maxAsset   = 300 << 20
)

// Info is the small, JSON-friendly view the desktop window needs.
type Info struct {
	Available   bool      `json:"available"`
	Current     string    `json:"current"`
	Version     string    `json:"version"`
	URL         string    `json:"url,omitempty"`
	AssetURL    string    `json:"asset_url,omitempty"`
	AssetName   string    `json:"asset_name,omitempty"`
	ChecksumURL string    `json:"checksum_url,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	CanInstall  bool      `json:"can_install"`
}

type release struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Check asks GitHub for the latest release. It is intentionally quiet: a
// missing network is not an update error the user needs to see.
func Check(ctx context.Context, client *http.Client, current string) (*Info, error) {
	return checkAt(ctx, client, current, latestAPI)
}

func checkAt(ctx context.Context, client *http.Client, current, apiURL string) (*Info, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "HandDrop updater")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return &Info{Current: normalize(current)}, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check returned %s", response.Status)
	}

	var published release
	if err := json.NewDecoder(io.LimitReader(response.Body, maxRelease)).Decode(&published); err != nil {
		return nil, err
	}
	version := normalize(published.TagName)
	if version == "" || Compare(version, current) <= 0 {
		return &Info{Current: normalize(current)}, nil
	}

	assetName := InstallerName(version, runtime.GOARCH)
	info := &Info{
		Available:   true,
		Current:     normalize(current),
		Version:     version,
		URL:         published.HTMLURL,
		Notes:       trimNotes(published.Body),
		PublishedAt: published.PublishedAt,
	}
	for _, asset := range published.Assets {
		switch asset.Name {
		case assetName:
			info.AssetURL = asset.URL
			info.AssetName = asset.Name
		case "installer-checksums.txt":
			info.ChecksumURL = asset.URL
		}
	}
	// A release without an installer and its checksum is not actionable yet:
	// the release job publishes the release before its installer job finishes.
	// Do not make the window promise an update it cannot install.
	info.CanInstall = info.AssetURL != "" && info.ChecksumURL != ""
	info.Available = info.CanInstall
	if !info.Available {
		info.Version = ""
	}
	return info, nil
}

// Compare orders dotted numeric versions. A release tag may start with v.
// Prerelease suffixes are ignored here because the public updater only offers
// published, stable releases.
func Compare(a, b string) int {
	left, okLeft := numbers(a)
	right, okRight := numbers(b)
	if !okLeft || !okRight {
		return strings.Compare(a, b)
	}
	length := len(left)
	if len(right) > length {
		length = len(right)
	}
	for i := 0; i < length; i++ {
		var l, r int
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if l > r {
			return 1
		}
		if l < r {
			return -1
		}
	}
	return 0
}

func numbers(value string) ([]int, bool) {
	value = normalize(value)
	if value == "" {
		return nil, false
	}
	parts := strings.Split(value, ".")
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			return nil, false
		}
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return nil, false
		}
		out = append(out, number)
	}
	return out, true
}

func normalize(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V")
	if cut := strings.IndexAny(value, "-+"); cut >= 0 {
		value = value[:cut]
	}
	return value
}

// InstallerName is the asset the release workflow builds for an architecture.
func InstallerName(version, arch string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	return "handdrop-setup_" + version + "_windows_" + arch + ".exe"
}

func trimNotes(body string) string {
	body = strings.TrimSpace(body)
	if len(body) > 1600 {
		body = body[:1600]
	}
	return body
}

// Apply downloads the installer, checks its published SHA-256 and starts it.
// The caller must quit the running app after this returns: the installer uses
// CloseApplications and /RELAUNCH to install over it and start the new build.
func Apply(ctx context.Context, client *http.Client, info *Info, directory string) error {
	if runtime.GOOS != "windows" {
		return errors.New("automatic updates are only available on Windows")
	}
	if info == nil || !info.Available || !info.CanInstall {
		return errors.New("this release has no installer ready yet")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}

	checksumBody, err := download(ctx, client, info.ChecksumURL, 256<<10)
	if err != nil {
		return fmt.Errorf("download checksum: %w", err)
	}
	expected := checksumFor(checksumBody, info.AssetName)
	if expected == "" {
		return errors.New("the release checksum is not available")
	}

	name := filepath.Base(info.AssetName)
	if name == "" || name == "." || name == string(filepath.Separator) || strings.ContainsAny(name, `/\`) {
		return errors.New("the release has an invalid installer name")
	}
	target := filepath.Join(directory, name)
	installer, err := downloadFile(ctx, client, info.AssetURL, target, maxAsset)
	if err != nil {
		return fmt.Errorf("download installer: %w", err)
	}

	file, err := os.Open(installer)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		os.Remove(installer)
		return errors.New("the installer checksum does not match")
	}

	command := exec.Command(installer,
		"/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS", "/RELAUNCH")
	command.Dir = directory
	if err := command.Start(); err != nil {
		return fmt.Errorf("start installer: %w", err)
	}
	return nil
}

func checksumFor(body []byte, asset string) string {
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == asset {
			if len(fields[0]) == 64 {
				return strings.ToLower(fields[0])
			}
			return ""
		}
	}
	return ""
}

func download(ctx context.Context, client *http.Client, raw string, limit int64) ([]byte, error) {
	response, err := get(ctx, client, raw)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("download is too large")
	}
	return body, nil
}

func downloadFile(ctx context.Context, client *http.Client, raw, target string, limit int64) (string, error) {
	response, err := get(ctx, client, raw)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.ContentLength > limit {
		return "", errors.New("installer is too large")
	}
	part := target + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	written, copyErr := io.Copy(out, io.LimitReader(response.Body, limit+1))
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(part)
		return "", copyErr
	}
	if closeErr != nil {
		os.Remove(part)
		return "", closeErr
	}
	if written > limit {
		os.Remove(part)
		return "", errors.New("installer is too large")
	}
	if err := os.Rename(part, target); err != nil {
		os.Remove(part)
		return "", err
	}
	return target, nil
}

func get(ctx context.Context, client *http.Client, raw string) (*http.Response, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "https" {
		return nil, errors.New("update downloads must use https")
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "github.com" && host != "objects.githubusercontent.com" && host != "release-assets.githubusercontent.com" {
		return nil, errors.New("unexpected update host")
	}
	if host == "github.com" && !strings.HasPrefix(parsed.Path, "/"+Repository+"/releases/download/") {
		return nil, errors.New("unexpected update path")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "HandDrop updater")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("download returned %s", response.Status)
	}
	return response, nil
}
