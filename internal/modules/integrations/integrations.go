// Package integrations is the public API of the integrations module (spec 0008): the
// provider registry and the connections of a company to the channels it uses. It is a
// leaf: it does not know about inboxes. Other modules import only this package.
package integrations

import (
	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// Types and errors other modules (and providers) use. They are aliases, so the same
// type has one name inside the module and another outside it.
type (
	// Provider is what a channel implements.
	Provider = domain.Provider
	// Field describes one value a provider needs.
	Field = domain.Field
	// Kind is where a Field value goes.
	Kind = domain.Kind
	// Account is a provider account after normalisation.
	Account = domain.Account
	// Connection is an account connected for a company; it carries no secret.
	Connection = domain.Connection
	// Status is the state of a Connection.
	Status = domain.Status
	// ValidationError lists invalid provider fields.
	ValidationError = domain.ValidationError
	// FieldError is one invalid field.
	FieldError = domain.FieldError
	// AccountInUseError says who holds an account that is already connected.
	AccountInUseError = domain.AccountInUseError
	// ProviderInfo is a provider as the API lists it.
	ProviderInfo = app.Info
)

// Constants and errors, re-exported.
const (
	KindConfig         = domain.KindConfig
	KindSecret         = domain.KindSecret
	StatusActive       = domain.StatusActive
	StatusDisconnected = domain.StatusDisconnected
)

// Errors of the provider contract and the registry, re-exported.
var (
	ErrRejected          = domain.ErrRejected
	ErrUnavailable       = domain.ErrUnavailable
	ErrAccountInUse      = domain.ErrAccountInUse
	ErrNotFound          = domain.ErrNotFound
	ErrDuplicateProvider = domain.ErrDuplicateProvider
	ErrRegistryFrozen    = domain.ErrRegistryFrozen
)

// Module is the integrations module.
type Module struct {
	registry *app.Registry
}

// New returns a module with an empty provider registry.
func New() *Module { return &Module{registry: app.NewRegistry()} }

// Register adds a provider. Call it while the application starts, before Freeze.
func (m *Module) Register(p Provider) error { return m.registry.Register(p) }

// Freeze closes provider registration.
func (m *Module) Freeze() { m.registry.Freeze() }

// Providers lists the registered providers, sorted by key.
func (m *Module) Providers() []ProviderInfo { return m.registry.List() }
