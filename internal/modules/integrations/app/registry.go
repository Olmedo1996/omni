// Package app holds the use cases of the integrations module.
package app

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// Info is what the API shows of a provider.
type Info struct {
	Key          string
	Fields       []domain.Field
	Capabilities domain.Capabilities
}

// Registry knows the providers of this process. Providers register while the
// application starts; after Freeze it only reads. The lock is not about correctness of
// data in PostgreSQL (nothing here is stored): it protects an in-memory map shared by
// the goroutines that serve requests.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]domain.Provider
	frozen    bool
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{providers: map[string]domain.Provider{}} }

// Register adds p. It fails for a nil, invalid or duplicated provider, and after Freeze.
func (r *Registry) Register(p domain.Provider) error {
	if p == nil {
		return errors.New("integrations: nil provider")
	}
	if err := domain.ValidateDefinition(p.Key(), p.Fields()); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.frozen:
		return domain.ErrRegistryFrozen
	case r.providers[p.Key()] != nil:
		return fmt.Errorf("%w: %s", domain.ErrDuplicateProvider, p.Key())
	}
	r.providers[p.Key()] = p
	return nil
}

// Freeze closes registration. It is idempotent.
func (r *Registry) Freeze() {
	r.mu.Lock()
	r.frozen = true
	r.mu.Unlock()
}

// Lookup returns the provider with key.
func (r *Registry) Lookup(key string) (domain.Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[key]
	return p, ok
}

// Capabilities returns the capabilities of the provider with key (none for an unknown
// provider, such as one no longer registered).
func (r *Registry) Capabilities(key string) domain.Capabilities {
	if p, ok := r.Lookup(key); ok {
		return domain.CapabilitiesOf(p)
	}
	return domain.Capabilities{}
}

// List returns the providers sorted by key. The fields are copies.
func (r *Registry) List() []Info {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Info, 0, len(r.providers))
	for k, p := range r.providers {
		out = append(out, Info{Key: k, Fields: slices.Clone(p.Fields()), Capabilities: domain.CapabilitiesOf(p)})
	}
	slices.SortFunc(out, func(a, b Info) int {
		switch {
		case a.Key < b.Key:
			return -1
		case a.Key > b.Key:
			return 1
		}
		return 0
	})
	return out
}
