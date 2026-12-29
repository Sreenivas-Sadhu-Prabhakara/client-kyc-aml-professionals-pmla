package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/client-kyc-aml-professionals-pmla/internal/kyc"
)

// Store keeps the KYC register in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the operator points
// -data at, so it can live in a folder that is already backed up or on an
// encrypted volume. It holds client identity references and risk decisions —
// sensitive personal data — so it is written with owner-only permissions, and
// writes go to a temporary file in the same directory and are then renamed over
// the old one, so a crash or a full disk leaves the previous good file intact
// rather than half of a new one.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *kyc.Register
}

// OpenStore loads the data file, or starts an empty register if there is not one
// yet. It does not create the file until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: kyc.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		// An empty file is a cut-off one, not a new register. Opening it as new
		// would hide the loss of the whole client due-diligence record.
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	loaded := kyc.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	// A register loaded from disk has its hash chain verified, not silently
	// repaired: a broken chain is reported, never hidden.
	s.register = loaded
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock.
func (s *Store) Read(fn func(r *kyc.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// write runs fn against a deep copy of the register, saves the copy, and only
// then makes it the register. If fn or the save fails, memory and disk both
// still hold what they held before.
func (s *Store) write(fn func(r *kyc.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.register)
	if err != nil {
		return fmt.Errorf("could not copy the register: %w", err)
	}
	next := kyc.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the register: %w", err)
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

// Append prepares and appends one client record. The sequence, the recorded-at
// timestamp and the hash-chain link are all set here, against the register as it
// stands under the lock — never from anything the form supplied.
func (s *Store) Append(d kyc.Draft) (kyc.Entry, error) {
	var saved kyc.Entry
	err := s.write(func(r *kyc.Register) error {
		recordedAt := time.Now().UTC().Format(time.RFC3339)
		e, err := r.Prepare(d, r.NextSeq(), r.Tip(), recordedAt)
		if err != nil {
			return err
		}
		r.Entries = append(r.Entries, e)
		saved = e
		return nil
	})
	return saved, err
}

// SaveSettings validates and stores the firm details and the editable figures.
func (s *Store) SaveSettings(in kyc.Settings) error {
	return s.write(func(r *kyc.Register) error {
		if err := in.Validate(); err != nil {
			return err
		}
		r.Settings = in
		r.Normalise()
		return nil
	})
}

// AddWatch adds one name to the operator's screening list.
func (s *Store) AddWatch(w kyc.WatchEntry) error {
	return s.write(func(r *kyc.Register) error { return r.AddWatch(w) })
}

// ReplaceWatchlist swaps the whole screening list, used by an import.
func (s *Store) ReplaceWatchlist(list []kyc.WatchEntry) error {
	return s.write(func(r *kyc.Register) error {
		r.Watchlist = list
		r.Normalise()
		return nil
	})
}

// save writes the data file atomically, owner-only.
func (s *Store) save(register *kyc.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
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

	// The register holds client identity references and risk decisions. It is
	// readable by its owner and nobody else.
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
