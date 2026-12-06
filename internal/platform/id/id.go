// Package id generates and parses identifiers. Every primary key is a UUIDv7 created in
// Go (ADR-0018): time-ordered, so B-tree indexes stay compact.
package id

import (
	"fmt"
	"sync"

	"github.com/google/uuid"
)

// New returns a new time-ordered UUIDv7. It only fails if the operating system cannot
// provide randomness, which since Go 1.24 crypto/rand never reports: that would be a
// broken host, so it panics instead of making every caller handle an impossible error.
func New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

// Parse parses the canonical text form of a UUID (36 characters with dashes).
func Parse(s string) (uuid.UUID, error) {
	if len(s) != 36 {
		return uuid.Nil, fmt.Errorf("id: parse: invalid length %d", len(s))
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("id: parse: %w", err)
	}
	return u, nil
}

// Generator creates ids. Use cases receive one so tests can fix the ids they expect.
type Generator interface {
	New() uuid.UUID
}

// Random is the production Generator: every call returns id.New().
type Random struct{}

// New returns id.New().
func (Random) New() uuid.UUID { return New() }

// Fixed returns a Generator for tests that yields ids in order and keeps returning the
// last one once they run out. It is safe for concurrent use.
func Fixed(ids ...uuid.UUID) Generator {
	if len(ids) == 0 {
		panic("id: Fixed needs at least one id")
	}
	return &fixed{ids: ids}
}

type fixed struct {
	mu   sync.Mutex
	ids  []uuid.UUID
	next int
}

func (f *fixed) New() uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.ids[f.next]
	if f.next < len(f.ids)-1 {
		f.next++
	}
	return u
}
