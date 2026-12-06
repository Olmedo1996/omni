// Package domain holds the identity entities. No infrastructure imports.
package domain

import (
	"errors"

	"github.com/google/uuid"
)

// ErrUserNotFound means no user has the requested id.
var ErrUserNotFound = errors.New("identity: user not found")

// User is a global person account. It belongs to no tenant: tenant access comes
// from memberships (spec 0004).
type User struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
}
