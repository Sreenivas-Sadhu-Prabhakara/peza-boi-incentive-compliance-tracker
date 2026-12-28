package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/peza-boi-incentive-compliance-tracker/internal/incentive"
)

// Store keeps the tracker in memory and on disk in one plain JSON file.
// Writes go to a temporary file in the same directory and are then renamed
// over the old one, so a crash or a full disk leaves the previous good file
// intact rather than half of a new one.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *incentive.Register
}

// OpenStore loads the data file, or starts an empty tracker if there is none
// yet. It does not create the file until something is saved. An empty,
// cut-off or foreign file is refused, never opened as an empty tracker.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: incentive.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new tracker", absolute)
	}
	loaded := &incentive.Register{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (it may be cut off): %w; put your backup copy in its place", absolute, err)
	}
	if err := loaded.Check(); err != nil {
		return nil, fmt.Errorf("the data file %s: %w; point -data at the right file, or move this one away to start a new tracker", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the tracker under a read lock.
func (s *Store) Read(fn func(r *incentive.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against a copy, saves the copy, and only then makes it the
// tracker. If fn or the save fails, memory and disk both keep what they held.
func (s *Store) Write(fn func(r *incentive.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.register)
	if err != nil {
		return fmt.Errorf("could not copy the tracker: %w", err)
	}
	next := &incentive.Register{}
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the tracker: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.register = next
	return nil
}

// save writes the data file atomically, readable by its owner only.
func (s *Store) save(register *incentive.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the tracker: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
