package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/194q-vs-206c-1h-buyer-seller/internal/tds"
)

// Store keeps the ledger log in memory and on disk in one plain JSON file.
// Writes go to a temporary file in the same directory and are then renamed
// over the old one, so a crash leaves the previous good file intact. Memory
// changes only after the file is saved.
type Store struct {
	mu   sync.RWMutex
	path string
	log  tds.Log
}

// OpenStore loads the data file, or starts an empty ledger if there is none.
// An empty, cut-off or unreadable file is refused, never opened as empty.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, log: tds.Log{Version: 1, Entries: []tds.Entry{}}}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new ledger", absolute)
	}
	var loaded tds.Log
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (%v): put your backup copy in its place", absolute, err)
	}
	if loaded.Version != 1 {
		return nil, fmt.Errorf("the data file %s has version %d, which this tool does not read", absolute, loaded.Version)
	}
	// Every entry must pass again the checks it passed when it was recorded, and
	// read back unchanged: a damaged entry (no date, an unknown kind, a negative
	// amount, a party that is not there) is refused, never replayed into a total.
	check := tds.Log{Version: 1, Entries: []tds.Entry{}}
	for i, e := range loaded.Entries {
		if e.Seq != i+1 {
			return nil, fmt.Errorf("the data file %s is damaged: entry %d carries number %d; put your backup copy in its place", absolute, i+1, e.Seq)
		}
		next, err := tds.Append(check, e, e.Recorded, "9999-12-31") // entries were checked against the date they were recorded
		if err == nil && next.Entries[i] != e {
			err = errors.New("it does not read back as it was saved")
		}
		if err != nil {
			return nil, fmt.Errorf("the data file %s is damaged at entry %d (%v): put your backup copy in its place", absolute, i+1, err)
		}
		check = next
	}
	if loaded.Entries == nil {
		loaded.Entries = []tds.Entry{}
	}
	s.log = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Log returns the current log. Callers must not change its entries.
func (s *Store) Log() tds.Log {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.log
}

// Update runs fn on the current log under the write lock; if fn returns a new
// log, it is saved and only then kept.
func (s *Store) Update(fn func(tds.Log) (tds.Log, error)) (tds.Log, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := fn(s.log)
	if err != nil {
		return s.log, err
	}
	if err := s.save(next); err != nil {
		return s.log, err
	}
	s.log = next
	return next, nil
}

func (s *Store) save(l tds.Log) error {
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the ledger: %w", err)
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
	// The ledger holds trading figures with named parties: owner-only.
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
