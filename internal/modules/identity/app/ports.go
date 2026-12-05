// Package app holds the identity use cases. It knows no infrastructure: repositories are
// ports implemented in adapters/.
package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Users is the user repository port.
type Users interface {
	// GetByID returns domain.ErrUserNotFound when no user has that id.
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	// UpsertDevUser creates or returns the user with u.Email. Development user only.
	UpsertDevUser(ctx context.Context, u domain.User) (domain.User, error)
}
