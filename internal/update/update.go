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

// ApplyUpdateArg starts the detached helper that waits for the running app to
// exit before it starts the installer. It is a hidden command, not a feature.
const ApplyUpdateArg = "_apply-update"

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
	Local       bool      `json:"local,omitempty"`
}

// Progress is the coarse state of a prepared update. The window polls it while
// the installer downloads; it is intentionally small and JSON-friendly.
type Progress struct {
	Stage      string `json:"stage"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
}

const (
	StageChecking    = "checking"
	StageDownloading = "downloading"
	StageVerifying   = "verifying"
	StageReady       = "ready"
	StageFailed      = "failed"
	StageRestarting  = "restarting"
)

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
	published, err := fetchRelease(ctx, client, apiURL)
	if err != nil {
		return nil, err
	}
	if published == nil {
		return &Info{Current: normalize(current)}, nil
	}
	version := normalize(published.TagName)
	if version == "" {
		return &Info{Current: normalize(current)}, nil
	}
	// A release with a lower number can still be the newest one when the
	// project deliberately moves to another version line. GitHub's "latest"
	// endpoint is the owner's choice; the publication date breaks the tie
	// without inventing an order between 1.3.3 and 0.1.4. Higher numbers never
	// pay for this lookup, so ordinary updates keep one request.
	if Compare(version, current) == 0 {
		return &Info{Current: normalize(current)}, nil
	}
	if Compare(version, current) < 0 && !publishedAfterCurrent(ctx, client, apiURL, current, published.PublishedAt) {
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

// fetchRelease reads one release endpoint. A missing release is not an error:
// a local build can carry a fourth number that has no tag, and the updater
// must then fall back to the ordinary number comparison.
func fetchRelease(ctx context.Context, client *http.Client, endpoint string) (*release, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check returned %s", response.Status)
	}
	var published release
	if err := json.NewDecoder(io.LimitReader(response.Body, maxRelease)).Decode(&published); err != nil {
		return nil, err
	}
	return &published, nil
}

// publishedAfterCurrent reports whether the latest release was published after
// the release the running build came from. It is only consulted when the
// latest tag is numerically lower, so a normal upgrade never makes the extra
// request. Any failure is quiet: the safer answer is "no override".
func publishedAfterCurrent(ctx context.Context, client *http.Client, apiURL, current string, latest time.Time) bool {
	current = normalize(current)
	if current == "" || latest.IsZero() {
		return false
	}
	endpoint := strings.TrimSuffix(apiURL, "/latest") + "/tags/v" + url.PathEscape(current)
	published, err := fetchRelease(ctx, client, endpoint)
	if err != nil || published == nil || published.PublishedAt.IsZero() {
		return false
	}
	return latest.After(published.PublishedAt)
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

// InstallerName is the single Windows setup asset the release workflow builds.
// It carries both the x64 and the ARM64 build and picks one during install, so
// the name no longer depends on the architecture. The arch parameter stays so
// callers and tests keep their shape.
func InstallerName(version, arch string) string {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	return "handdrop-setup_" + version + "_windows.exe"
}

func trimNotes(body string) string {
	body = strings.TrimSpace(body)
	if len(body) > 1600 {
		body = body[:1600]
	}
	return body
}

// Prepare downloads and verifies the installer, reporting coarse progress. It
// deliberately does not launch it: the window decides when to restart, after
// the progress UI has shown the verified file.
func Prepare(ctx context.Context, client *http.Client, info *Info, directory string, report func(Progress)) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("automatic updates are only available on Windows")
	}
	if info == nil || !info.Available || !info.CanInstall {
		return "", errors.New("this release has no installer ready yet")
	}
	if report == nil {
		report = func(Progress) {}
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}

	report(Progress{Stage: StageChecking})
	checksumBody, err := download(ctx, client, info.ChecksumURL, 256<<10)
	if err != nil {
		return "", fmt.Errorf("download checksum: %w", err)
	}
	expected := checksumFor(checksumBody, info.AssetName)
	if expected == "" {
		return "", errors.New("the release checksum is not available")
	}

	name := filepath.Base(info.AssetName)
	if name == "" || name == "." || name == string(filepath.Separator) || strings.ContainsAny(name, `/\`) {
		return "", errors.New("the release has an invalid installer name")
	}
	target := filepath.Join(directory, name)
	report(Progress{Stage: StageDownloading})
	installer, err := downloadFile(ctx, client, info.AssetURL, target, maxAsset, func(done, total int64) {
		report(Progress{Stage: StageDownloading, Downloaded: done, Total: total})
	})
	if err != nil {
		return "", fmt.Errorf("download installer: %w", err)
	}

	total := int64(0)
	if stat, statErr := os.Stat(installer); statErr == nil {
		total = stat.Size()
	}
	report(Progress{Stage: StageVerifying, Downloaded: total, Total: total})
	file, err := os.Open(installer)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		os.Remove(installer)
		return "", errors.New("the installer checksum does not match")
	}
	return installer, nil
}

// Apply is the old one-call path: prepare the installer and start it. The
// desktop update flow uses Prepare and Launch separately so it can show
// progress and let the user choose when to restart.
func Apply(ctx context.Context, client *http.Client, info *Info, directory string) error {
	installer, err := Prepare(ctx, client, info, directory, nil)
	if err != nil {
		return err
	}
	return Launch(installer)
}

// signatureCheck is a variable so a test can prove the policy without a
// signed installer on disk.
var signatureCheck = signatureState

// checkInstallerSignature refuses a file whose signature exists but does not
// verify. An unsigned build passes: the published builds are unsigned today
// and the checksum from the release is the documented guarantee, as
// SECURITY.md states. A signed build gets the second answer for free.
func checkInstallerSignature(path string) error {
	if err := signatureCheck(path); err != nil {
		return fmt.Errorf("the installer signature is not valid: %w", err)
	}
	return nil
}

// Launch starts a detached helper copy of HandDrop, which waits for this
// process to exit and then starts the verified installer in silent restart
// mode. The installer copies handdrop.exe without any HandDrop process in the
// way, and its /RELAUNCH opens the new build in a clean process.
func Launch(installer string) error {
	if strings.TrimSpace(installer) == "" {
		return errors.New("there is no prepared installer")
	}
	if _, err := os.Stat(installer); err != nil {
		return fmt.Errorf("the prepared installer is missing: %w", err)
	}
	if err := checkInstallerSignature(installer); err != nil {
		return err
	}
	if err := startUpdateHelper(installer); err == nil {
		return nil
	}
	return startInstaller(installer)
}

// startUpdateHelper copies the running executable beside the installer and
// starts it with ApplyUpdateArg. The helper is outside the install folder, so
// Setup can replace handdrop.exe while the helper is still alive.
func startUpdateHelper(installer string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(installer)
	helper := filepath.Join(dir, "handdrop-update-helper.exe")
	if err := copyUpdateHelper(self, helper); err != nil {
		return err
	}
	command := exec.Command(helper, ApplyUpdateArg, installer, strconv.Itoa(os.Getpid()))
	command.Dir = dir
	return command.Start()
}

func copyUpdateHelper(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func startInstaller(installer string) error {
	command := exec.Command(installer,
		"/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS", "/RELAUNCH")
	command.Dir = filepath.Dir(installer)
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
			if isDigest(fields[0]) {
				return strings.ToLower(fields[0])
			}
			return ""
		}
	}
	return ""
}

// isDigest rejects anything that is not 64 hexadecimal characters. A line with
// a stray character used to be accepted by length alone, which turned a
// malformed release file into "the installer checksum does not match" — a
// message pointing at the download when the list itself was wrong.
func isDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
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

func downloadFile(ctx context.Context, client *http.Client, raw, target string, limit int64, progress func(done, total int64)) (string, error) {
	response, err := get(ctx, client, raw)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.ContentLength > limit {
		return "", errors.New("installer is too large")
	}
	total := response.ContentLength
	if total < 0 {
		total = 0
	}
	if progress != nil {
		progress(0, total)
	}
	part := target + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	writer := &progressWriter{dst: out, total: total, report: progress}
	written, copyErr := io.Copy(writer, io.LimitReader(response.Body, limit+1))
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
	if progress != nil {
		progress(written, total)
	}
	if err := os.Rename(part, target); err != nil {
		os.Remove(part)
		return "", err
	}
	return target, nil
}

type progressWriter struct {
	dst    io.Writer
	done   int64
	total  int64
	report func(done, total int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	w.done += int64(n)
	done := w.done
	if w.total > 0 && done > w.total {
		done = w.total
	}
	if w.report != nil {
		w.report(done, w.total)
	}
	return n, err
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
