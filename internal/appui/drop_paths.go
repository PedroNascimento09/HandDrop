package appui

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// maxDropFiles mirrors the server's batch ceiling: a folder with thousands of
// files should not turn one drop into a nine-minute upload.
const maxDropFiles = 1000

// expandPaths turns what the user dropped into the files to upload. Explorer
// hands over folders as easily as files, so a folder is walked (recursively)
// and its regular files join the batch; a single file stays a batch of one.
// Paths that no longer exist, or folders with nothing inside, are skipped
// instead of failing the whole drop.
func expandPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))

	add := func(path string) {
		if len(out) >= maxDropFiles {
			return
		}
		clean := filepath.Clean(path)
		if _, ok := seen[clean]; ok {
			return
		}
		info, err := os.Stat(clean)
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}

	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			files := make([]string, 0, 8)
			_ = filepath.WalkDir(path, func(current string, entry fs.DirEntry, err error) error {
				if err != nil {
					// One unreadable subfolder must not lose the rest.
					if entry != nil && entry.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if entry.IsDir() || !entry.Type().IsRegular() {
					return nil
				}
				if strings.HasPrefix(entry.Name(), ".") {
					return nil
				}
				files = append(files, current)
				return nil
			})
			sort.Strings(files)
			for _, file := range files {
				add(file)
			}
			continue
		}
		add(path)
	}
	return out
}
