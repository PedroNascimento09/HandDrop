package packaging

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PedroNascimento09/handdrop/internal/server"
)

var markdownLink = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)

// TestLocalMarkdownLinksResolve keeps the docs from pointing at files that
// were moved or renamed: every relative Markdown link in the project docs must
// land on a real file.
func TestLocalMarkdownLinksResolve(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("project root: %v", err)
	}
	files := []string{"README.md", "CONTRIBUTING.md", "SECURITY.md", "CHANGELOG.md"}
	for _, pattern := range []string{"docs/*.md", "docs/internal/*.md"} {
		found, globErr := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if globErr != nil {
			t.Fatalf("glob %s: %v", pattern, globErr)
		}
		for _, path := range found {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				t.Fatalf("relative path: %v", relErr)
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	for _, rel := range files {
		raw, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if readErr != nil {
			t.Errorf("%s: %v", rel, readErr)
			continue
		}
		base := filepath.Dir(filepath.Join(root, filepath.FromSlash(rel)))
		for _, match := range markdownLink.FindAllStringSubmatch(string(raw), -1) {
			target := strings.TrimSpace(match[1])
			if target == "" || strings.HasPrefix(target, "#") ||
				strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			if i := strings.IndexAny(target, "#?"); i >= 0 {
				target = target[:i]
			}
			if target == "" {
				continue
			}
			destination := filepath.Join(base, filepath.FromSlash(target))
			if _, statErr := os.Stat(destination); statErr != nil {
				t.Errorf("%s links to missing %q", rel, match[1])
			}
		}
	}
}

// TestWingetManifestCoversCurrentVersion ties the displayed build number to
// the packaging metadata that ships beside it.
func TestWingetManifestCoversCurrentVersion(t *testing.T) {
	manifest := filepath.Join("..", "packaging", "winget", "manifests", "h", "HandDrop", "HandDrop", server.Version, "HandDrop.HandDrop.yaml")
	if _, err := os.Stat(manifest); err != nil {
		t.Fatalf("no winget manifest for version %s: %v", server.Version, err)
	}
}
