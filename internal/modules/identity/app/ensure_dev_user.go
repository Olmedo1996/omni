package app

import (
	"context"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Development user. It exists only when APP_ENV=development (spec 0001).
const (
	DevUserEmail       = "dev@omni.local"
	DevUserDisplayName = "Dev"
)

// EnsureDevUser creates the development user, or finds it if it already exists.
// Idempotent and safe to run from several processes at once.
type EnsureDevUser struct {
	users Users
	ids   id.Generator
}

// NewEnsureDevUser returns the use case. ids generates the UUIDv7 of a new user.
func NewEnsureDevUser(users Users, ids id.Generator) *EnsureDevUser {
	return &EnsureDevUser{users: users, ids: ids}
}

// Execute returns the development user.
func (uc *EnsureDevUser) Execute(ctx context.Context) (domain.User, error) {
	return uc.users.UpsertDevUser(ctx, domain.User{ID: uc.ids.New(), Email: DevUserEmail, DisplayName: DevUserDisplayName})
}
