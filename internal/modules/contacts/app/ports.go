// Package app holds the contact use cases (spec 0007). It knows no infrastructure:
// repositories, the other modules, rate limits and transactions are ports implemented in
// adapters/ and wired in module.go.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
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

// Lock is the row lock a read of a contact takes (spec 0007 plan §5). Never read with
// LockShare and then write the same row in the same transaction: take LockUpdate.
type Lock int

const (
	// LockNone is a plain read.
	LockNone Lock = iota
	// LockShare is FOR SHARE: for adding children (notes) that must not race an erase.
	// Never for the public IsBlocked and GetContact: their callers may write next.
	LockShare
	// LockUpdate is FOR NO KEY UPDATE: the contact is going to change. Notes, events and
	// identities can still be added meanwhile.
	LockUpdate
)

// NewContact is a contact to insert. A nil CreatedBy means message ingestion.
type NewContact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	CreatedBy          *uuid.UUID
	Now                time.Time
}

// ContactChange replaces name, email and phone (nil clears) of the contact at Version.
type ContactChange struct {
	ID                 uuid.UUID
	Version            int
	Name, Email, Phone *string
	Now                time.Time
}

// NewIdentity is an identity to insert.
type NewIdentity struct {
	ID, ContactID, ConnectionID uuid.UUID
	ExternalID                  string
	Now                         time.Time
}

// NewNote is a note to insert.
type NewNote struct {
	ID, ContactID, AuthorID uuid.UUID
	Body                    string
	Now                     time.Time
}

// NewEvent is a history entry to insert.
type NewEvent struct {
	ID, ContactID uuid.UUID
	domain.Event
	ActorID *uuid.UUID
	Now     time.Time
}

// ListFilter selects a page of contacts. Deleted lists only deleted ones; Blocked, when
// set, only blocked or only not blocked. Search is optional. After is the decoded cursor
// of the previous page (nil for the first) and Limit the rows to read (page size + 1).
type ListFilter struct {
	Deleted bool
	Blocked *bool
	Search  domain.Search
	After   *domain.Cursor
	Limit   int
}

// NamedContact is a contact of a list ordered by name, with the sort key PostgreSQL computed
// for it (the lower-cased name; empty when it has none): the cursor of the next page.
type NamedContact struct {
	domain.Contact
	SortKey string
}

// PageAfter is where a page of notes or history continues: the last row of the previous one.
type PageAfter struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Repository is the persistence of contacts. Every method runs in the transaction of ctx
// (tx.WithTenant) and for the company of ctx; without a transaction it returns tx.ErrNoTx.
// "No row" is domain.ErrNotFound, or false where the method says so.
type Repository interface {
	InsertContact(ctx context.Context, n NewContact) (c domain.Contact, inserted bool, err error)
	GetContact(ctx context.Context, id uuid.UUID, lock Lock) (domain.Contact, error)
	// FindByPhone and FindByEmail include deleted contacts and lock the row (LockUpdate).
	FindByPhone(ctx context.Context, phone string) (domain.Contact, error)
	FindByEmail(ctx context.Context, email string) (domain.Contact, error)
	// LookupByEmail and LookupByPhone read the contact that has the value, deleted or not,
	// without locking it: to say who holds a duplicate without waiting for (or deadlocking
	// with) another transaction.
	LookupByEmail(ctx context.Context, email string) (domain.Contact, error)
	LookupByPhone(ctx context.Context, phone string) (domain.Contact, error)
	// UpdateContact is domain.ErrVersionConflict if the version moved or the contact is
	// deleted, and ErrDuplicateEmail/ErrDuplicatePhone if the value is taken: run it in a
	// Savepoint, the transaction is aborted by the violation otherwise.
	UpdateContact(ctx context.Context, c ContactChange) (domain.Contact, error)
	SetNameIfEmpty(ctx context.Context, id uuid.UUID, name string, now time.Time) error

	// The state changes return false when the row was not in the state they need.
	Block(ctx context.Context, id, by uuid.UUID, reason *string, now time.Time) (domain.Contact, bool, error)
	Unblock(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	SoftDelete(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error)
	Restore(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	RestoreByMessage(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	Erase(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error)

	ListByName(ctx context.Context, f ListFilter) ([]NamedContact, error)
	ListByCreated(ctx context.Context, f ListFilter) ([]domain.Contact, error)

	FindIdentity(ctx context.Context, connectionID uuid.UUID, externalID string) (domain.Identity, error)
	// InsertIdentity is false when the identity already exists. A connection that is not
	// of the company is domain.ErrConnectionNotInTenant.
	InsertIdentity(ctx context.Context, n NewIdentity) (domain.Identity, bool, error)
	ListIdentities(ctx context.Context, contactID uuid.UUID) ([]domain.Identity, error)
	// TouchInbound moves the identity's last_inbound_at forward to at (never back).
	TouchInbound(ctx context.Context, connectionID uuid.UUID, externalID string, at time.Time) error
	// ReplyIdentity is the identity of the contact on the connection it wrote from last
	// (domain.ErrNotFound when it has none).
	ReplyIdentity(ctx context.Context, contactID, connectionID uuid.UUID) (domain.Identity, error)
	DeleteIdentities(ctx context.Context, contactID uuid.UUID) error

	InsertNote(ctx context.Context, n NewNote) (domain.Note, error)
	GetNote(ctx context.Context, contactID, id uuid.UUID) (domain.Note, error)
	ListNotes(ctx context.Context, contactID uuid.UUID, after *PageAfter, limit int) ([]domain.Note, error)
	UpdateNote(ctx context.Context, contactID, id uuid.UUID, body string, now time.Time) (domain.Note, error)
	DeleteNote(ctx context.Context, contactID, id uuid.UUID) (bool, error)
	DeleteNotes(ctx context.Context, contactID uuid.UUID) error

	InsertEvent(ctx context.Context, n NewEvent) error
	ListEvents(ctx context.Context, contactID uuid.UUID, after *PageAfter, limit int) ([]domain.HistoryEntry, error)

	// Savepoint runs fn inside a SAVEPOINT: if fn returns an error everything it did is
	// undone (without any DELETE) and the transaction stays usable; the error is returned.
	Savepoint(ctx context.Context, fn func(ctx context.Context) error) error
}
