// Package id generates identifiers. Every primary key is a UUIDv7 created in Go (ADR-0018).
package id

import (
	"fmt"

	"github.com/google/uuid"
)

// NewV7 returns a new time-ordered UUIDv7.
func NewV7() (uuid.UUID, error) {
	u, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("id: new v7: %w", err)
	}
	return u, nil
}
