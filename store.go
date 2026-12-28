package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/agri-e-way-bill-exemption-checker/internal/agriewb"
)

// Store keeps the data in memory and on disk in one plain JSON file. Writes
// go to a temporary file in the same directory and are then renamed over the
// old one, so a crash or a full disk leaves the previous good file intact.
type Store struct {
	mu   sync.RWMutex
	path string
	data *agriewb.Data
}

// OpenStore loads the data file, or starts with the built-in list if there is
// no file yet. It does not create the file until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	fresh, err := agriewb.NewData()
	if err != nil {
		return nil, err
	}
	s := &Store{path: absolute, data: fresh}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		// An empty file is a cut-off one, not a new start. Opening it as new would hide the loss.
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start again", absolute)
	}
	loaded := &agriewb.Data{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (cut off or damaged?): %w; put your backup copy in its place", absolute, err)
	}
	if len(loaded.Entries) == 0 {
		return nil, fmt.Errorf("the data file %s holds no exemption list: an empty list would make every farm good look taxable; restore your backup", absolute)
	}
	if err := loaded.Params.Validate(); err != nil {
		return nil, fmt.Errorf("the data file %s has unusable figures: %w", absolute, err)
	}
	// An entry the engine cannot read safely (a mistyped de-oiled cake setting, no start date) or a key held twice
	// would silently change verdicts, so the file is refused rather than half-read.
	seen := map[string]bool{}
	for _, e := range loaded.Entries {
		if err := e.Validate(); err != nil {
			return nil, fmt.Errorf("the data file %s has a damaged exemption entry %q: %w; correct it or restore your backup", absolute, e.Key, err)
		}
		if seen[e.Key] {
			return nil, fmt.Errorf("the data file %s holds exemption entry %q twice; restore your backup", absolute, e.Key)
		}
		seen[e.Key] = true
	}
	loaded.Normalise()
	s.data = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn under a read lock. fn must not keep the pointer.
func (s *Store) Read(fn func(d *agriewb.Data)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.data)
}

// Write runs fn against a copy, saves the copy, and only then makes it the
// data. If fn or the save fails, memory and disk both keep what they had.
func (s *Store) Write(fn func(d *agriewb.Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.data)
	if err != nil {
		return fmt.Errorf("could not copy the data: %w", err)
	}
	next := &agriewb.Data{}
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the data: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *Store) save(d *agriewb.Data) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the data: %w", err)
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
	defer os.Remove(tmpName) // harmless once the rename has happened
	// The file holds GSTINs, addresses and trade values: owner-only.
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
