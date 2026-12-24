package packaging

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/server"
)

var mainCategories = map[string]bool{
	"AudioVideo":  true,
	"Audio":       true,
	"Video":       true,
	"Development": true,
	"Education":   true,
	"Game":        true,
	"Graphics":    true,
	"Network":     true,
	"Office":      true,
	"Science":     true,
	"Settings":    true,
	"System":      true,
	"Utility":     true,
}

var additionalCategories = map[string]bool{
	"Building":               true,
	"Debugger":               true,
	"IDE":                    true,
	"GUIDesigner":            true,
	"Profiling":              true,
	"RevisionControl":        true,
	"Translation":            true,
	"Calendar":               true,
	"ContactManagement":      true,
	"Database":               true,
	"Dictionary":             true,
	"Chart":                  true,
	"Email":                  true,
	"Finance":                true,
	"FlowChart":              true,
	"PDA":                    true,
	"ProjectManagement":      true,
	"Presentation":           true,
	"Spreadsheet":            true,
	"WordProcessor":          true,
	"2DGraphics":             true,
	"VectorGraphics":         true,
	"RasterGraphics":         true,
	"3DGraphics":             true,
	"Scanning":               true,
	"OCR":                    true,
	"Photography":            true,
	"Publishing":             true,
	"Viewer":                 true,
	"TextTools":              true,
	"DesktopSettings":        true,
	"HardwareSettings":       true,
	"Printing":               true,
	"PackageManager":         true,
	"Dialup":                 true,
	"InstantMessaging":       true,
	"Chat":                   true,
	"IRCClient":              true,
	"Feed":                   true,
	"FileTransfer":           true,
	"HamRadio":               true,
	"News":                   true,
	"P2P":                    true,
	"RemoteAccess":           true,
	"Telephony":              true,
	"VideoConference":        true,
	"WebBrowser":             true,
	"WebDevelopment":         true,
	"Midi":                   true,
	"Mixer":                  true,
	"Sequencer":              true,
	"Tuner":                  true,
	"TV":                     true,
	"AudioVideoEditing":      true,
	"Player":                 true,
	"Recorder":               true,
	"DiscBurning":            true,
	"ActionGame":             true,
	"AdventureGame":          true,
	"ArcadeGame":             true,
	"BoardGame":              true,
	"BlocksGame":             true,
	"CardGame":               true,
	"KidsGame":               true,
	"LogicGame":              true,
	"RolePlaying":            true,
	"Shooter":                true,
	"Simulation":             true,
	"SportsGame":             true,
	"StrategyGame":           true,
	"Art":                    true,
	"Construction":           true,
	"Music":                  true,
	"Languages":              true,
	"ArtificialIntelligence": true,
	"Astronomy":              true,
	"Biology":                true,
	"Chemistry":              true,
	"ComputerScience":        true,
	"DataVisualization":      true,
	"Economy":                true,
	"Electricity":            true,
	"Geography":              true,
	"Geology":                true,
	"Geoscience":             true,
	"History":                true,
	"Humanities":             true,
	"ImageProcessing":        true,
	"Literature":             true,
	"Maps":                   true,
	"Math":                   true,
	"MedicalSoftware":        true,
	"NumericalAnalysis":      true,
	"ParallelComputing":      true,
	"Physics":                true,
	"Robotics":               true,
	"Spirituality":           true,
	"Amusement":              true,
	"Archiving":              true,
	"Compression":            true,
	"Electronics":            true,
	"Emulator":               true,
	"Engineering":            true,
	"FileTools":              true,
	"FileManager":            true,
	"TerminalEmulator":       true,
	"Filesystem":             true,
	"Monitor":                true,
	"Security":               true,
	"Accessibility":          true,
	"Calculator":             true,
	"Clock":                  true,
	"TextEditor":             true,
	"Documentation":          true,
	"Adult":                  true,
	"Core":                   true,
	"KDE":                    true,
	"GNOME":                  true,
	"GTK":                    true,
	"Qt":                     true,
	"Motif":                  true,
	"Java":                   true,
	"ConsoleOnly":            true,
}

type desktopEntry struct {
	path  string
	keys  map[string]string
	lines []string
}

type appStream struct {
	XMLName   xml.Name `xml:"component"`
	Type      string   `xml:"type,attr"`
	ID        string   `xml:"id"`
	Name      string   `xml:"name"`
	Summary   string   `xml:"summary"`
	Metadata  string   `xml:"metadata_license"`
	Project   string   `xml:"project_license"`
	Developer *struct {
		ID   string `xml:"id,attr"`
		Name string `xml:"name"`
	} `xml:"developer"`
	DeveloperOld string `xml:"developer_name"`
	Launchable   *struct {
		Type  string `xml:"type,attr"`
		Value string `xml:",chardata"`
	} `xml:"launchable"`
	Releases []struct {
		Version string `xml:"version,attr"`
		Date    string `xml:"date,attr"`
	} `xml:"releases>release"`
	Description struct {
		Paragraphs []string `xml:"p"`
	} `xml:"description"`
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file on disk")
	}
	return filepath.Dir(filepath.Dir(file))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

func TestInstallerResolvesTheAppFolderOnlyAtInstallTime(t *testing.T) {
	root := repositoryRoot(t)
	script := readFile(t, filepath.Join(root, "packaging", "windows", "handdrop.iss"))

	if setup := pascalFunction(script, "function InitializeSetup(): Boolean;"); strings.Contains(setup, "{app}") {
		t.Fatal("InitializeSetup expands {app} before Setup has resolved the folder")
	}
	prepare := pascalFunction(script, "function PrepareToInstall(var NeedsRestart: Boolean): String;")
	if prepare == "" {
		t.Fatal("handdrop.iss has no PrepareToInstall to check {app} after it is resolved")
	}
	if !strings.Contains(prepare, "ExpandConstant('{app}\\local-build.txt')") {
		t.Fatal("PrepareToInstall does not check the local-build marker")
	}
	if !strings.Contains(prepare, "Sleep(") {
		t.Fatal("PrepareToInstall does not give the closing app time to exit before writing files")
	}
}

func pascalFunction(script, header string) string {
	start := strings.Index(script, header)
	if start < 0 {
		return ""
	}
	rest := script[start:]
	end := strings.Index(rest, "\nend;")
	if end < 0 {
		return rest
	}
	return rest[:end+len("\nend;")]
}

func loadDesktop(t *testing.T, root string) desktopEntry {
	t.Helper()
	path := filepath.Join(root, "packaging", "flatpak", "org.handdrop.HandDrop.desktop")

	content := readFile(t, path)

	entry := desktopEntry{path: path, keys: map[string]string{}}
	inEntry := false

	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inEntry = trimmed == "[Desktop Entry]"
			continue
		}
		if !inEntry || trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		key, value, found := strings.Cut(trimmed, "=")
		if !found {
			continue
		}
		entry.keys[key] = value
		entry.lines = append(entry.lines, line)
	}

	if len(entry.keys) == 0 {
		t.Fatalf("%s has no [Desktop Entry] keys", entry.path)
	}

	return entry
}

func flatpakManifest(t *testing.T, root string) string {
	t.Helper()
	return readFile(t, filepath.Join(root, "packaging", "flatpak", "org.handdrop.HandDrop.yml"))
}

func yamlValue(manifest, key string) string {
	pattern := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:\s*(\S+)\s*$`)
	if match := pattern.FindStringSubmatch(manifest); match != nil {
		return match[1]
	}
	return ""
}

func TestDesktopEntryIsWellFormed(t *testing.T) {
	entry := loadDesktop(t, repositoryRoot(t))

	required := []string{"Type", "Name", "Exec", "Icon", "Categories", "Terminal"}

	for _, key := range required {
		if strings.TrimSpace(entry.keys[key]) == "" {
			t.Errorf("%s: missing required key %q", entry.path, key)
		}
	}

	if entry.keys["Type"] != "Application" {
		t.Errorf("%s: Type is %q, want Application", entry.path, entry.keys["Type"])
	}

	if !strings.HasSuffix(entry.keys["Categories"], ";") {
		t.Errorf("%s: Categories %q must end with a semicolon", entry.path, entry.keys["Categories"])
	}

	if entry.keys["Terminal"] != "true" && entry.keys["Terminal"] != "false" {
		t.Errorf("%s: Terminal is %q, want true or false", entry.path, entry.keys["Terminal"])
	}
}

func TestDesktopEntryDeclaresOneMainCategory(t *testing.T) {
	entry := loadDesktop(t, repositoryRoot(t))

	var main []string

	for _, raw := range strings.Split(entry.keys["Categories"], ";") {
		category := strings.TrimSpace(raw)
		if category == "" {
			continue
		}
		switch {
		case mainCategories[category]:
			main = append(main, category)
		case additionalCategories[category]:
		default:
			t.Errorf("%s: unregistered category %q", entry.path, category)
		}
	}

	if len(main) != 1 {
		t.Errorf("%s: Categories has %d main categories (%s), want exactly one", entry.path, len(main), strings.Join(main, ", "))
	}
}

func TestDesktopEntryTargetsTheBinaryTheBuildProduces(t *testing.T) {
	root := repositoryRoot(t)
	entry := loadDesktop(t, root)
	manifest := flatpakManifest(t, root)
	build := onlyBuild(t, root)

	if build.Binary == "" {
		t.Fatal(".goreleaser.yaml: the build has no binary: name, so the archive output is undefined")
	}

	mainPath := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(build.Main, "./")))
	entries, err := os.ReadDir(mainPath)
	if err != nil {
		t.Fatalf(".goreleaser.yaml builds main %q but %s cannot be read: %v", build.Main, mainPath, err)
	}

	mainPackage := false
	for _, item := range entries {
		if item.IsDir() || filepath.Ext(item.Name()) != ".go" || strings.HasSuffix(item.Name(), "_test.go") {
			continue
		}
		if strings.Contains(readFile(t, filepath.Join(mainPath, item.Name())), "package main") {
			mainPackage = true
		}
	}

	if !mainPackage {
		t.Errorf(".goreleaser.yaml builds main %q but no file there declares package main", build.Main)
	}

	exec := strings.Fields(strings.TrimSpace(entry.keys["Exec"]))
	if len(exec) == 0 {
		t.Fatalf("%s: Exec is empty", entry.path)
	}

	if exec[0] != build.Binary {
		t.Errorf("%s: Exec runs %q but .goreleaser.yaml builds %q (id %q, main %q)", entry.path, exec[0], build.Binary, build.ID, build.Main)
	}

	command := yamlValue(manifest, "command")
	if command == "" {
		t.Fatal("flatpak manifest has no command: line")
	}

	if command != build.Binary {
		t.Errorf("flatpak manifest runs %q but .goreleaser.yaml builds %q", command, build.Binary)
	}

	installed := regexp.MustCompile(`install -Dm755\s+(\S+)\s+/app/bin/(\S+)`).FindStringSubmatch(manifest)
	if installed == nil {
		t.Fatal("flatpak manifest has no install -Dm755 line for the binary")
	}

	if base := filepath.Base(installed[1]); base != build.Binary {
		t.Errorf("flatpak installs %q but .goreleaser.yaml builds %q", base, build.Binary)
	}

	if installed[2] != build.Binary {
		t.Errorf("flatpak installs the binary as /app/bin/%s but .goreleaser.yaml builds %q", installed[2], build.Binary)
	}

	archives, err := filepath.Glob(filepath.Join(root, "dist", "*"))
	if err != nil {
		t.Fatalf("looking for release archives: %v", err)
	}

	checked := 0
	for _, path := range archives {
		if !strings.HasSuffix(path, ".zip") && !strings.HasSuffix(path, ".tar.gz") {
			continue
		}
		checked++

		names, err := archiveNames(path)
		if err != nil {
			t.Errorf("reading %s: %v", path, err)
			continue
		}

		want := build.Binary
		if strings.HasSuffix(path, ".zip") {
			want += ".exe"
		}

		found := false
		for _, name := range names {
			if name == want {
				found = true
			}
			if strings.Contains(name, "/") {
				t.Errorf("%s nests %q in a directory; install -Dm755 and RelativeFilePath expect the binary at the archive root", filepath.Base(path), name)
			}
		}

		if !found {
			t.Errorf("%s does not contain %q, the binary .goreleaser.yaml declares: has %s", filepath.Base(path), want, strings.Join(names, ", "))
		}
	}

	if checked == 0 {
		t.Log("dist/ has no release archives, so the archive contents are not checked; .goreleaser.yaml and the sources are")
	}
}

type goReleaserBuild struct {
	ID     string
	Main   string
	Binary string
}

func onlyBuild(t *testing.T, root string) goReleaserBuild {
	t.Helper()
	config := readFile(t, filepath.Join(root, ".goreleaser.yaml"))

	builds := buildEntries(t, filepath.Join(root, ".goreleaser.yaml"), config)
	if len(builds) != 1 {
		t.Fatalf(".goreleaser.yaml declares %d builds, want exactly one so the packaging has a single binary to agree with", len(builds))
	}

	return builds[0]
}

func buildEntries(t *testing.T, path, config string) []goReleaserBuild {
	t.Helper()

	inBuilds := false
	var builds []goReleaserBuild

	for _, line := range strings.Split(config, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		if line == "builds:" {
			inBuilds = true
			continue
		}

		if !inBuilds {
			continue
		}

		if !strings.HasPrefix(line, " ") {
			break
		}

		switch {
		case strings.HasPrefix(line, "  - "):
			builds = append(builds, goReleaserBuild{})
			fields := strings.SplitN(strings.TrimPrefix(line, "  - "), ":", 2)
			if len(fields) == 2 {
				setBuildField(&builds[len(builds)-1], fields[0], strings.TrimSpace(fields[1]))
			}
		case strings.HasPrefix(line, "    ") && len(builds) > 0:
			fields := strings.SplitN(strings.TrimSpace(line), ":", 2)
			if len(fields) == 2 {
				setBuildField(&builds[len(builds)-1], fields[0], strings.TrimSpace(fields[1]))
			}
		}
	}

	if !inBuilds {
		t.Fatalf("%s has no builds: section; the packaging cannot know which binary the release ships", path)
	}

	return builds
}

func setBuildField(build *goReleaserBuild, key, value string) {
	switch key {
	case "id":
		build.ID = value
	case "main":
		build.Main = value
	case "binary":
		build.Binary = value
	}
}

func archiveNames(path string) ([]string, error) {
	if strings.HasSuffix(path, ".zip") {
		reader, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer reader.Close()

		names := make([]string, 0, len(reader.File))
		for _, file := range reader.File {
			names = append(names, file.Name)
		}
		return names, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	compressed, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer compressed.Close()

	var names []string
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if err == nil {
			names = append(names, header.Name)
			continue
		}
		if err == io.EOF {
			break
		}
		return names, err
	}

	return names, nil
}

func TestMetainfoDescribesTheProject(t *testing.T) {
	root := repositoryRoot(t)
	path := filepath.Join(root, "packaging", "flatpak", "org.handdrop.HandDrop.metainfo.xml")

	var component appStream
	if err := xml.Unmarshal([]byte(readFile(t, path)), &component); err != nil {
		t.Fatalf("%s is not valid XML: %v", path, err)
	}

	if component.Type != "desktop-application" {
		t.Errorf("%s: component type is %q, want desktop-application", path, component.Type)
	}

	for name, value := range map[string]string{
		"id":               component.ID,
		"name":             component.Name,
		"summary":          component.Summary,
		"metadata_license": component.Metadata,
		"project_license":  component.Project,
	} {
		if strings.TrimSpace(value) == "" {
			t.Errorf("%s: %s is empty", path, name)
		}
	}

	license := strings.TrimSpace(strings.SplitN(readFile(t, filepath.Join(root, "LICENSE")), "\n", 2)[0])
	license = strings.TrimSuffix(license, " License")

	if component.Project != license {
		t.Errorf("%s: project_license is %q but LICENSE says %q", path, component.Project, license)
	}

	if component.Metadata == "" {
		t.Errorf("%s: metadata_license is empty", path)
	}

	body := strings.TrimSpace(strings.Join(component.Description.Paragraphs, " "))
	if len(body) < 40 {
		t.Errorf("%s: description is too short to describe the project (%q)", path, body)
	}

	if component.DeveloperOld != "" {
		t.Errorf("%s: uses the deprecated developer_name element; use <developer>", path)
	}

	if component.Developer == nil || strings.TrimSpace(component.Developer.Name) == "" {
		t.Errorf("%s: missing <developer> with a <name>", path)
	}

	if component.Developer != nil && component.Developer.ID != component.ID {
		t.Errorf("%s: developer id %q does not match the component id %q", path, component.Developer.ID, component.ID)
	}

	if component.Launchable == nil {
		t.Fatalf("%s: missing <launchable>", path)
	}

	if component.Launchable.Type != "desktop-id" {
		t.Errorf("%s: launchable type is %q, want desktop-id", path, component.Launchable.Type)
	}

	want := component.ID + ".desktop"
	if got := strings.TrimSpace(component.Launchable.Value); got != want {
		t.Errorf("%s: launchable is %q, want %q (the desktop file name)", path, got, want)
	}

	if filepath.Base(loadDesktop(t, root).path) != want {
		t.Errorf("desktop file is %s but the metainfo launchable expects %s", filepath.Base(loadDesktop(t, root).path), want)
	}

	if len(component.Releases) == 0 {
		t.Fatalf("%s: missing <releases>", path)
	}

	if component.Releases[0].Version != server.Version {
		t.Errorf("%s: newest release is %q, want %q", path, component.Releases[0].Version, server.Version)
	}

	if matched, _ := regexp.MatchString(`^\d{4}-\d{2}-\d{2}$`, component.Releases[0].Date); !matched {
		t.Errorf("%s: release date %q is not YYYY-MM-DD", path, component.Releases[0].Date)
	}
}

func TestIconMatchesDesktopEntryAndMetainfo(t *testing.T) {
	root := repositoryRoot(t)
	entry := loadDesktop(t, root)
	manifest := flatpakManifest(t, root)

	path := filepath.Join(root, "packaging", "flatpak", "org.handdrop.HandDrop.svg")
	var svg struct {
		XMLName xml.Name
		ViewBox string `xml:"viewBox,attr"`
	}
	if err := xml.Unmarshal([]byte(readFile(t, path)), &svg); err != nil {
		t.Fatalf("%s is not valid XML: %v", path, err)
	}

	if svg.XMLName.Local != "svg" {
		t.Errorf("%s: root element is <%s>, want <svg>", path, svg.XMLName.Local)
	}

	if svg.ViewBox == "" {
		t.Errorf("%s: missing viewBox, the icon cannot scale", path)
	}

	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	if entry.keys["Icon"] != base {
		t.Errorf("%s: Icon is %q but the file is %q", entry.path, entry.keys["Icon"], base)
	}

	var component appStream
	if err := xml.Unmarshal([]byte(readFile(t, filepath.Join(root, "packaging", "flatpak", "org.handdrop.HandDrop.metainfo.xml"))), &component); err != nil {
		t.Fatalf("metainfo is not valid XML: %v", err)
	}

	if component.ID != base {
		t.Errorf("metainfo id is %q but the icon is %q; Flatpak matches them by name", component.ID, base)
	}

	install := "/app/share/icons/hicolor/scalable/apps/" + base + ".svg"
	if !strings.Contains(manifest, install) {
		t.Errorf("flatpak manifest does not install the icon at %s", install)
	}
}

func TestFlatpakManifestInstallsTheDesktopExtras(t *testing.T) {
	root := repositoryRoot(t)
	manifest := flatpakManifest(t, root)

	extras := map[string]string{
		"org.handdrop.HandDrop.desktop":      "/app/share/applications/org.handdrop.HandDrop.desktop",
		"org.handdrop.HandDrop.metainfo.xml": "/app/share/metainfo/org.handdrop.HandDrop.metainfo.xml",
		"org.handdrop.HandDrop.svg":          "/app/share/icons/hicolor/scalable/apps/org.handdrop.HandDrop.svg",
	}

	for name, target := range extras {
		if _, err := os.Stat(filepath.Join(root, "packaging", "flatpak", name)); err != nil {
			t.Errorf("missing packaging file %s: %v", name, err)
		}

		if !strings.Contains(manifest, "path: "+name) {
			t.Errorf("flatpak manifest does not list %s as a source", name)
		}

		if !strings.Contains(manifest, target) {
			t.Errorf("flatpak manifest does not install %s to %s", name, target)
		}
	}

	if yamlValue(manifest, "app-id") != "org.handdrop.HandDrop" {
		t.Errorf("app-id is %q, want org.handdrop.HandDrop", yamlValue(manifest, "app-id"))
	}
}

type artifact struct {
	url  string
	hash string
}

func homebrewArtifacts(t *testing.T, root string) []artifact {
	t.Helper()
	formula := readFile(t, filepath.Join(root, "packaging", "homebrew", "Formula", "handdrop.rb"))

	urls := regexp.MustCompile(`url "([^"]+)"`).FindAllStringSubmatch(formula, -1)
	hashes := regexp.MustCompile(`sha256 "([0-9a-f]{64})"`).FindAllStringSubmatch(formula, -1)

	if len(urls) != len(hashes) {
		t.Fatalf("homebrew formula has %d urls and %d hashes", len(urls), len(hashes))
	}

	out := make([]artifact, 0, len(urls))
	for i := range urls {
		out = append(out, artifact{url: urls[i][1], hash: hashes[i][1]})
	}
	return out
}

func wingetArtifacts(t *testing.T, root string) []artifact {
	t.Helper()
	installer := readFile(t, filepath.Join(root, "packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", server.Version, "HandDrop.HandDrop.installer.yaml"))

	urls := regexp.MustCompile(`InstallerUrl: (\S+)`).FindAllStringSubmatch(installer, -1)
	hashes := regexp.MustCompile(`InstallerSha256: ([0-9a-f]{64})`).FindAllStringSubmatch(installer, -1)

	if len(urls) != len(hashes) {
		t.Fatalf("winget installer has %d urls and %d hashes", len(urls), len(hashes))
	}

	out := make([]artifact, 0, len(urls))
	for i := range urls {
		out = append(out, artifact{url: urls[i][1], hash: hashes[i][1]})
	}
	return out
}

func flatpakArtifacts(t *testing.T, root string) []artifact {
	t.Helper()
	manifest := flatpakManifest(t, root)

	urls := regexp.MustCompile(`url: (\S+)`).FindAllStringSubmatch(manifest, -1)
	hashes := regexp.MustCompile(`sha256: ([0-9a-f]{64})`).FindAllStringSubmatch(manifest, -1)

	if len(urls) != len(hashes) {
		t.Fatalf("flatpak manifest has %d urls and %d hashes", len(urls), len(hashes))
	}

	out := make([]artifact, 0, len(urls))
	for i := range urls {
		out = append(out, artifact{url: urls[i][1], hash: hashes[i][1]})
	}
	return out
}

func TestManifestsAgreeOnVersionBinariesAndHashes(t *testing.T) {
	root := repositoryRoot(t)
	version := server.Version
	base := "https://github.com/PedroNascimento09/HandDrop/releases/download/v" + version + "/"

	name := regexp.MustCompile(`^handdrop_` + regexp.QuoteMeta(version) + `_(windows|darwin|linux)_(amd64|arm64)\.(zip|tar\.gz)$`)
	// New releases carry one universal setup; 0.1.5 and earlier manifests
	// still list the per-architecture names.
	setup := regexp.MustCompile(`^handdrop-setup_` + regexp.QuoteMeta(version) + `_windows(_(amd64|arm64))?\.exe$`)
	universalSetup := "handdrop-setup_" + version + "_windows.exe"

	seen := map[string]string{}
	byArtifact := map[string]string{}

	for _, group := range [][]artifact{homebrewArtifacts(t, root), wingetArtifacts(t, root), flatpakArtifacts(t, root)} {
		for _, item := range group {
			if !strings.HasPrefix(item.url, base) {
				t.Errorf("artifact %s is not under %s", item.url, base)
			}

			file := filepath.Base(item.url)
			if setup.MatchString(file) {
				byArtifact[file] = item.hash
				if previous, ok := seen[file]; ok && previous != item.hash {
					t.Errorf("%s has two different hashes: %s and %s", file, previous, item.hash)
				}
				seen[file] = item.hash
				continue
			}

			match := name.FindStringSubmatch(file)
			if match == nil {
				t.Errorf("artifact %s does not follow handdrop_%s_<os>_<arch>.<ext>", item.url, version)
				continue
			}

			if match[3] == "zip" && match[1] != "windows" {
				t.Errorf("artifact %s is a zip outside windows", file)
			}
			if match[3] == "tar.gz" && match[1] == "windows" {
				t.Errorf("artifact %s is a tar.gz for windows", file)
			}

			byArtifact[file] = item.hash

			if previous, ok := seen[file]; ok && previous != item.hash {
				t.Errorf("%s has two different hashes: %s and %s", file, previous, item.hash)
			}
			seen[file] = item.hash
		}
	}

	setups := 0
	for file := range byArtifact {
		if setup.MatchString(file) {
			setups++
		}
	}
	if setups != 1 && setups != 2 {
		t.Errorf("manifests reference %d Windows setups, want one universal or both per-architecture setups: %v", setups, sortedKeys(byArtifact))
	}
	if len(byArtifact) != 4+setups {
		t.Errorf("manifests reference %d distinct artifacts, want %d: %v", len(byArtifact), 4+setups, sortedKeys(byArtifact))
	}

	want := []string{
		"handdrop_" + version + "_darwin_amd64.tar.gz",
		"handdrop_" + version + "_darwin_arm64.tar.gz",
		"handdrop_" + version + "_linux_amd64.tar.gz",
		"handdrop_" + version + "_linux_arm64.tar.gz",
	}
	if setups == 1 {
		want = append(want, universalSetup)
	} else {
		want = append(want,
			"handdrop-setup_"+version+"_windows_amd64.exe",
			"handdrop-setup_"+version+"_windows_arm64.exe",
		)
	}

	for _, file := range want {
		if _, ok := byArtifact[file]; !ok {
			t.Errorf("no manifest references %s", file)
		}
	}

	homebrew := readFile(t, filepath.Join(root, "packaging", "homebrew", "Formula", "handdrop.rb"))
	if !strings.Contains(homebrew, `version "`+version+`"`) {
		t.Errorf("homebrew formula does not declare version %s", version)
	}
	if !strings.Contains(homebrew, `license "`+strings.TrimSuffix(strings.SplitN(readFile(t, filepath.Join(root, "LICENSE")), "\n", 2)[0], " License")+`"`) {
		t.Errorf("homebrew formula license does not match LICENSE")
	}

	installerPath := filepath.Join(root, "packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version, "HandDrop.HandDrop.installer.yaml")
	installer := readFile(t, installerPath)
	if !strings.Contains(installer, "PackageVersion: "+version) {
		t.Errorf("winget installer does not declare PackageVersion %s", version)
	}
	if !strings.Contains(installer, "InstallerType: inno") {
		t.Errorf("winget installer is not an Inno Setup installer, so winget cannot uninstall it")
	}
	if !strings.Contains(installer, "Scope: user") {
		t.Errorf("winget installer does not declare the per-user scope")
	}
	if strings.Contains(installer, universalSetup) {
		// One universal setup must be offered for both PC families: x64
		// (Intel/AMD) and ARM64.
		if got := strings.Count(installer, "handdrop-setup_"+version+"_windows.exe"); got != 2 {
			t.Errorf("winget installer references the universal setup %d times, want 2 (x64 and arm64)", got)
		}
		for _, arch := range []string{"Architecture: x64", "Architecture: arm64"} {
			if !strings.Contains(installer, arch) {
				t.Errorf("winget installer does not offer the universal setup for %s", arch)
			}
		}
	} else {
		for _, arch := range []string{"amd64", "arm64"} {
			if !strings.Contains(installer, "handdrop-setup_"+version+"_windows_"+arch+".exe") {
				t.Errorf("winget installer does not offer the %s setup", arch)
			}
		}
	}

	if checksums, err := os.ReadFile(filepath.Join(root, "dist", "checksums.txt")); err == nil {
		for _, line := range strings.Split(string(checksums), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				continue
			}
			if hash, ok := byArtifact[fields[1]]; ok && hash != fields[0] {
				t.Errorf("%s: checksums.txt has %s but the manifests have %s", fields[1], fields[0], hash)
			}
		}
	}
}

func sortedKeys(values map[string]string) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func TestFlatpakManifestIsRenderedByTheScript(t *testing.T) {
	root := repositoryRoot(t)
	version := server.Version
	script := filepath.Join(root, "scripts", "update-packaging.sh")

	if _, err := exec.LookPath("bash"); err != nil {
		t.Skipf("bash is not on PATH, so the manifests cannot be re-rendered here: %v", err)
	}

	hashes := map[string]string{}
	for _, group := range [][]artifact{homebrewArtifacts(t, root), wingetArtifacts(t, root), flatpakArtifacts(t, root)} {
		for _, item := range group {
			hashes[filepath.Base(item.url)] = item.hash
		}
	}

	names := sortedKeys(hashes)
	lines := make([]string, 0, len(names)+2)
	for _, name := range names {
		lines = append(lines, hashes[name]+"  "+name)
	}
	// The release checksum list also carries the stable setup copy and the
	// portable tray builds. Neither may leak into the universal setup hash.
	if hash, ok := hashes["handdrop-setup_"+version+"_windows.exe"]; ok {
		lines = append(lines, hash+"  handdrop-setup_windows.exe")
		lines = append(lines, strings.Repeat("a", 64)+"  handdrop-tray_windows_amd64.exe")
	}

	work := t.TempDir()
	for _, dir := range []string{
		filepath.Join("scripts"),
		filepath.Join("dist"),
		filepath.Join("packaging", "flatpak"),
		filepath.Join("packaging", "homebrew", "Formula"),
		filepath.Join("packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version),
	} {
		if err := os.MkdirAll(filepath.Join(work, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}

	body, err := os.ReadFile(script)
	if err != nil {
		t.Fatalf("reading the packaging script: %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, "scripts", "update-packaging.sh"), body, 0o755); err != nil {
		t.Fatalf("copying the packaging script: %v", err)
	}

	if err := os.WriteFile(filepath.Join(work, "dist", "checksums.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("writing checksums: %v", err)
	}

	// The committed manifest carries the release date. Pinning RELEASE_DATE to
	// it keeps the comparison about the rendering, not about the day the test
	// happens to run.
	installerPath := filepath.Join(root, "packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version, "HandDrop.HandDrop.installer.yaml")
	releaseDate := "2026-12-15"
	if match := regexp.MustCompile(`(?m)^ReleaseDate: (\d{4}-\d{2}-\d{2})$`).FindStringSubmatch(readFile(t, installerPath)); match != nil {
		releaseDate = match[1]
	}

	cmd := exec.Command("bash", "scripts/update-packaging.sh", version, "dist/checksums.txt")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "RELEASE_DATE="+releaseDate)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rendering the manifests failed: %v\n%s", err, output)
	}

	compared := 0

	err = filepath.Walk(filepath.Join(work, "packaging"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		relative, err := filepath.Rel(work, path)
		if err != nil {
			return err
		}

		rendered, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		committed, err := os.ReadFile(filepath.Join(root, relative))
		if err != nil {
			return fmt.Errorf("%s is rendered by the script but not committed: %w", relative, err)
		}

		if string(rendered) != string(committed) {
			line, want, got := firstDifference(string(committed), string(rendered))
			return fmt.Errorf("%s differs from the script output at line %d: committed %q, rendered %q", relative, line, want, got)
		}

		compared++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if compared != 5 {
		t.Errorf("the script rendered %d files, want 5 (homebrew, three winget manifests and flatpak)", compared)
	}

	committed := []string{
		filepath.Join("packaging", "homebrew", "Formula", "handdrop.rb"),
		filepath.Join("packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version, "HandDrop.HandDrop.yaml"),
		filepath.Join("packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version, "HandDrop.HandDrop.locale.en-US.yaml"),
		filepath.Join("packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", version, "HandDrop.HandDrop.installer.yaml"),
		filepath.Join("packaging", "flatpak", "org.handdrop.HandDrop.yml"),
	}

	for _, path := range committed {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Errorf("missing committed manifest %s: %v", path, err)
		}
	}
}

func firstDifference(want, got string) (int, string, string) {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")

	for i := 0; i < len(wantLines) && i < len(gotLines); i++ {
		if wantLines[i] != gotLines[i] {
			return i + 1, wantLines[i], gotLines[i]
		}
	}

	if len(wantLines) == len(gotLines) {
		return 0, "", ""
	}

	if len(wantLines) > len(gotLines) {
		return len(gotLines) + 1, wantLines[len(gotLines)], "<eof>"
	}

	return len(wantLines) + 1, "<eof>", gotLines[len(wantLines)]
}

func TestReleaseVersionMatchesTheTag(t *testing.T) {
	root := repositoryRoot(t)

	if _, err := exec.LookPath("git"); err != nil {
		t.Log("git is not available, skipping the tag check")
		return
	}

	known := exec.Command("git", "tag", "--list")
	known.Dir = root

	all, err := known.Output()
	if err != nil {
		t.Logf("git tag lookup failed, skipping: %v", err)
		return
	}

	if strings.TrimSpace(string(all)) == "" {
		t.Log("this clone carries no tags (shallow checkout), skipping the tag check")
		return
	}

	cmd := exec.Command("git", "tag", "--list", "v"+server.Version)
	cmd.Dir = root

	output, err := cmd.Output()
	if err != nil {
		t.Logf("git tag lookup failed, skipping: %v", err)
		return
	}

	if strings.TrimSpace(string(output)) != "v"+server.Version {
		t.Errorf("no tag v%s exists; the manifests and the code advertise that version", server.Version)
	}
}
