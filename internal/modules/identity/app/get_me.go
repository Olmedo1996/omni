package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// GetMe returns the authenticated user.
type GetMe struct {
	users Users
}

// NewGetMe returns the use case.
func NewGetMe(users Users) *GetMe { return &GetMe{users: users} }

// Execute returns the user with userID, or domain.ErrUserNotFound.
func (uc *GetMe) Execute(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	return uc.users.GetByID(ctx, userID)
}
