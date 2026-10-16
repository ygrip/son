// Package configstore holds an immutable, generation-stamped snapshot of
// Son's global org configuration for long-running processes (`son mcp`).
// A request that captures a *Snapshot keeps seeing that exact configuration
// for its entire lifetime, even if Reload swaps in a new one concurrently.
package configstore

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/ygrip/son/internal/orgconfig"
)

// Snapshot is one immutable generation of the global org configuration.
type Snapshot struct {
	Generation uint64
	File       orgconfig.File
	LoadedAt   time.Time
}

// Store holds the current Snapshot behind a lock-free atomic pointer, so
// Current() never blocks on a concurrent Reload.
type Store struct {
	path    string
	current atomic.Pointer[Snapshot]
}

// New loads path (via orgconfig.LoadFrom) and returns a Store seeded at
// generation 1.
func New(path string) (*Store, error) {
	file, err := orgconfig.LoadFrom(path)
	if err != nil {
		return nil, err
	}
	store := &Store{path: path}
	store.current.Store(&Snapshot{Generation: 1, File: file, LoadedAt: time.Now()})
	return store, nil
}

// Current returns the presently active Snapshot. Safe for concurrent use;
// the returned pointer is never mutated in place.
func (s *Store) Current() *Snapshot {
	return s.current.Load()
}

// Path returns the config file path this Store reloads from.
func (s *Store) Path() string {
	return s.path
}

// Reload re-reads and validates the config file. On success it swaps in a
// new Snapshot with Generation+1; on failure the current Snapshot is left
// untouched so in-flight and future requests keep serving the last-known-
// good configuration.
func (s *Store) Reload(_ context.Context) error {
	file, err := orgconfig.LoadFrom(s.path)
	if err != nil {
		return err
	}
	previous := s.current.Load()
	generation := uint64(1)
	if previous != nil {
		generation = previous.Generation + 1
	}
	s.current.Store(&Snapshot{Generation: generation, File: file, LoadedAt: time.Now()})
	return nil
}
