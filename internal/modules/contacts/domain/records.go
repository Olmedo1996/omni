package domain

import (
	"time"

	"github.com/google/uuid"
)

// Identity is how a contact appears on one channel connection: the id the provider uses
// for the sender (a phone, a chat id). Unique per connection (spec 0007 §5.4).
type Identity struct {
	ID           uuid.UUID
	ContactID    uuid.UUID
	ConnectionID uuid.UUID
	ExternalID   string
	CreatedAt    time.Time
	// LastInboundAt is when the contact last wrote from this identity (spec 0020).
	LastInboundAt *time.Time
}

// Note is an internal note on a contact (plain text, never shown to the customer).
type Note struct {
	ID        uuid.UUID
	ContactID uuid.UUID
	AuthorID  uuid.UUID
	Body      string
	EditedAt  *time.Time
	CreatedAt time.Time
}

// HistoryEntry is a stored Event: who did it and when. Fields are names, never values.
type HistoryEntry struct {
	ID        uuid.UUID
	ContactID uuid.UUID
	Kind      EventKind
	Fields    []string
	ActorID   *uuid.UUID // nil: the system (message ingestion)
	// OtherContactID and MergeID say which contact and which merge a merged or unmerged
	// entry is about (spec 0037); nil for the other kinds.
	OtherContactID *uuid.UUID
	MergeID        *uuid.UUID
	CreatedAt      time.Time
}
