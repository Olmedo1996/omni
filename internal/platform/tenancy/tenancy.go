// Package tenancy carries the tenant (the client company) of a request or job in its
// context.Context. Only validated code sets it: the session middleware (spec 0004) and
// the jobs middleware. It never comes from a request payload.
package tenancy

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// ErrNoTenant means the context has no tenant (or uuid.Nil).
var ErrNoTenant = errors.New("tenancy: no tenant in context")

type tenantKey struct{}

// WithTenantID returns a context that carries the tenant id. Call it only from code
// that validated the id (session or job metadata), never with a value from a payload.
func WithTenantID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, tenantKey{}, id)
}

// TenantID returns the tenant of ctx. ok is false when there is none or it is uuid.Nil.
func TenantID(ctx context.Context) (id uuid.UUID, ok bool) {
	id, _ = ctx.Value(tenantKey{}).(uuid.UUID)
	return id, id != uuid.Nil
}
