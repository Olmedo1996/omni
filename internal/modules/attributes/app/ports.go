// Package app holds the use cases of custom attribute definitions (spec 0038). It knows no
// infrastructure: persistence, jobs, realtime and the modules that store the values are ports
// implemented in adapters/ and wired in the module and bootstrap.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0038 §3.
const (
	PermRead   Perm = iota // every member reads the definitions (contacts.read)
	PermManage             // attributes.manage: create, change and delete them
)

// Actor is the person of the request in their active company.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy.
type Tenants interface {
	// LockTenantTx takes the company row lock until the transaction ends.
	LockTenantTx(ctx context.Context) error
}

// Repository is the persistence of the definitions. Every method runs in the transaction of
// ctx, which belongs to one company.
type Repository interface {
	List(ctx context.Context, tenant uuid.UUID, model *domain.Model) ([]domain.Definition, error)
	// OfModelForShare reads the definitions of a model FOR SHARE.
	OfModelForShare(ctx context.Context, tenant uuid.UUID, model domain.Model) ([]domain.Definition, error)
	Get(ctx context.Context, tenant, id uuid.UUID) (domain.Definition, error)
	GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.Definition, error)
	Count(ctx context.Context, tenant uuid.UUID, model domain.Model) (int, error)
	// Insert returns domain.ErrDuplicateKey when the model already has the key.
	Insert(ctx context.Context, d domain.Definition, now time.Time) (domain.Definition, error)
	// Update returns domain.ErrVersionConflict when the row moved on.
	Update(ctx context.Context, d domain.Definition, version int32, now time.Time) (domain.Definition, error)
	Delete(ctx context.Context, tenant, id uuid.UUID) error
	// ExistsKey reports whether the model has a definition with the key.
	ExistsKey(ctx context.Context, tenant uuid.UUID, model domain.Model, key string) (bool, error)
}

// Values reads and cleans the stored values (bootstrap implements it over contacts and
// conversations), in the transaction of ctx.
type Values interface {
	// Count says how many rows of the model have a value for key.
	Count(ctx context.Context, model domain.Model, key string) (int64, error)
	// CountOptions says how many rows of the model hold one of the option ids under key.
	CountOptions(ctx context.Context, model domain.Model, key string, options []string) (int64, error)
	// Purge removes key from up to limit rows of the model and says how many it changed.
	Purge(ctx context.Context, model domain.Model, key string, limit int) (int64, error)
	// InboxExists reports whether the inbox belongs to the company of ctx (spec 0053).
	InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error)
}

// Enqueuer enqueues the purge of the values of a deleted definition in the transaction of ctx.
type Enqueuer interface {
	EnqueuePurge(ctx context.Context, p Purge) error
}

// Purge is the cleaning of the values of a deleted definition.
type Purge struct {
	TenantID uuid.UUID
	Model    domain.Model
	Key      string
}

// Publisher announces in the transaction of ctx that the definitions of the company changed.
type Publisher interface {
	AttributesChanged(ctx context.Context) error
}

// Deps are the ports every use case shares.
type Deps struct {
	Auth      Authorizer
	Tx        TxRunner
	Repo      Repository
	Tenants   Tenants
	Values    Values
	Enqueuer  Enqueuer
	Publisher Publisher
	Clock     clock.Clock
	IDs       id.Generator
	Logger    *slog.Logger
}

// Service holds the use cases.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

// securityEvent writes a line of the security log of the company: ids and the action, never a
// value (spec 0038 §10).
func (s *Service) securityEvent(ctx context.Context, action string, a Actor, d domain.Definition) {
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "attributes event",
		slog.String("action", action), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("attribute_id", d.ID.String()), slog.String("model", string(d.Model)))
}
