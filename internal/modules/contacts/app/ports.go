// Package app holds the contact use cases (spec 0007). It knows no infrastructure:
// repositories, the other modules, rate limits and transactions are ports implemented in
// adapters/ and wired in module.go.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0007 §3.
const (
	PermRead   Perm = iota // contacts.read
	PermWrite              // contacts.write
	PermBlock              // contacts.block
	PermDelete             // contacts.delete
	PermErase              // contacts.erase
)

// Actor is the person of the request in their active company. CanSeeDeleted is true when
// the role has contacts.delete: deleted contacts and their notes exist for them.
type Actor struct {
	TenantID      uuid.UUID
	UserID        uuid.UUID
	CanSeeDeleted bool
}

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// User is a person as shown next to a note, an event or a block.
type User struct{ DisplayName string }

// Users is what the module needs from identity: names for authors, in the transaction of ctx.
type Users interface {
	UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
}

// ConnectionInfo is what a contact's identity shows about the connection it came from.
type ConnectionInfo struct {
	Provider string
	Label    string
}

// ConnectionLookup tells the provider and a label of channel connections. contacts does
// not import the module that owns them (spec 0008); bootstrap implements this port.
// Connections that are not found (or belong to another company) are absent from the map.
type ConnectionLookup interface {
	Connections(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ConnectionInfo, error)
}

// RateLimiter spends one event of a policy for a value (the person).
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}
