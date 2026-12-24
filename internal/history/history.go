// Package history remembers what HandDrop received, on disk, so the list is
// the same after a restart and does not depend on a process's memory.
package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is one received file. Path is the absolute destination; Rel is the
// folder-relative path when the phone sent a folder.
type Entry struct {
	At     time.Time `json:"at"`
	Name   string    `json:"name"`
	Rel    string    `json:"rel,omitempty"`
	Path   string    `json:"path"`
	Size   int64     `json:"size"`
	Type   string    `json:"type,omitempty"`
	Source string    `json:"source,omitempty"`
	Folder string    `json:"folder,omitempty"`
}

// Store appends JSON lines to one file. An empty path keeps it in memory for
// a caller that has no config directory; List still works.
type Store struct {
	mu    sync.Mutex
	path  string
	limit int
	kept  []Entry
}

func New(path string) *Store {
	return &Store{path: path, limit: 2000}
}

// Add records a successful save. A zero time is filled with now so a caller
// cannot write an entry the page will place in 0001.
func (s *Store) Add(entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	now := time.Now()
	fresh := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Path == "" {
			continue
		}
		if entry.At.IsZero() {
			entry.At = now
		}
		if entry.Name == "" {
			entry.Name = filepath.Base(entry.Path)
		}
		fresh = append(fresh, entry)
	}
	if len(fresh) == 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		s.kept = append(s.kept, fresh...)
		if len(s.kept) > s.limit {
			s.kept = s.kept[len(s.kept)-s.limit:]
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	writeErr := func() error {
		for _, entry := range fresh {
			line, err := json.Marshal(entry)
			if err != nil {
				return err
			}
			if _, err := file.Write(append(line, '\n')); err != nil {
				return err
			}
		}
		return file.Sync()
	}()
	if closeErr := file.Close(); writeErr == nil {
		return closeErr
	}
	return writeErr
}

// Remove forgets every entry recorded for one path. The file on disk is not
// touched: history remembers what arrived, it is not a file manager.
func (s *Store) Remove(path string) (int, error) {
	if path == "" {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.loadLocked()
	if err != nil {
		return 0, err
	}
	kept := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Path != path {
			kept = append(kept, entry)
		}
	}
	removed := len(entries) - len(kept)
	if removed == 0 {
		return 0, nil
	}
	if err := s.rewriteLocked(kept); err != nil {
		return 0, err
	}
	return removed, nil
}

// Clear forgets the whole list. Files already saved stay where they are.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept = nil
	if s.path == "" {
		return nil
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// loadLocked returns the entries in the order they were recorded, oldest
// first. A line cut short by a crash is ignored instead of discarding the
// whole history.
func (s *Store) loadLocked() ([]Entry, error) {
	entries := append([]Entry(nil), s.kept...)
	if s.path == "" {
		return entries, nil
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return entries, nil
		}
		return nil, err
	}
	for _, line := range splitLines(raw) {
		var entry Entry
		if err := json.Unmarshal(line, &entry); err != nil || entry.Path == "" {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// rewriteLocked replaces the history file with the given entries, oldest
// first. It writes a sibling temporary file and renames it over the list, so
// a crash halfway through never leaves half a history behind.
func (s *Store) rewriteLocked(entries []Entry) error {
	if s.path == "" {
		s.kept = entries
		return nil
	}
	if len(entries) == 0 {
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "history-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(name)
	}
	for _, entry := range entries {
		line, err := json.Marshal(entry)
		if err != nil {
			cleanup()
			return err
		}
		if _, err := tmp.Write(append(line, '\n')); err != nil {
			cleanup()
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// List returns the newest entries first. A line cut short by a crash is
// ignored instead of discarding the whole history.
func (s *Store) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	entries = newestFirst(entries)
	if len(entries) > s.limit {
		entries = entries[:s.limit]
	}
	return entries, nil
}

func splitLines(raw []byte) [][]byte {
	out := make([][]byte, 0, len(raw)/80)
	start := 0
	for index, value := range raw {
		if value == '\n' {
			if index > start {
				out = append(out, raw[start:index])
			}
			start = index + 1
		}
	}
	if start < len(raw) {
		// A final line without a newline is a write that did not finish.
		// It is skipped rather than trusted.
		_ = start
	}
	return out
}

func newestFirst(entries []Entry) []Entry {
	for left, right := 0, len(entries)-1; left < right; left, right = left+1, right-1 {
		entries[left], entries[right] = entries[right], entries[left]
	}
	return entries
}
