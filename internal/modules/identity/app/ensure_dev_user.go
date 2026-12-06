package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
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
	newID func() (uuid.UUID, error)
}

// NewEnsureDevUser returns the use case. newID generates UUIDv7 ids.
func NewEnsureDevUser(users Users, newID func() (uuid.UUID, error)) *EnsureDevUser {
	return &EnsureDevUser{users: users, newID: newID}
}

// Execute returns the development user.
func (uc *EnsureDevUser) Execute(ctx context.Context) (domain.User, error) {
	uid, err := uc.newID()
	if err != nil {
		return domain.User{}, fmt.Errorf("identity: ensure dev user: %w", err)
	}
	return uc.users.UpsertDevUser(ctx, domain.User{ID: uid, Email: DevUserEmail, DisplayName: DevUserDisplayName})
}
