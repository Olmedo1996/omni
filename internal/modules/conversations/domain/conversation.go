// Package domain holds the rules of conversations that need no infrastructure: statuses,
// transitions and errors (spec 0011).
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Status of a conversation.
type Status string

// The statuses. Pending and snoozed are set by later specs (0024); they already count as
// active for the one-active-conversation rule (ADR-0029).
const (
	StatusOpen     Status = "open"
	StatusPending  Status = "pending"
	StatusSnoozed  Status = "snoozed"
	StatusResolved Status = "resolved"
)

// Active reports whether the status counts for the one-active-conversation rule.
func (s Status) Active() bool { return s == StatusOpen || s == StatusPending || s == StatusSnoozed }

// Valid reports whether s is a known status.
func (s Status) Valid() bool { return s.Active() || s == StatusResolved }

// Conversation is the unit of attention.
type Conversation struct {
	ID, TenantID, InboxID, ContactID uuid.UUID
	Number                           int64
	Status                           Status
	LastSeq, LastIncomingSeq         int64
	Version                          int32
	LastActivityAt                   time.Time
	ResolvedAt                       *time.Time
	CreatedAt, UpdatedAt             time.Time
}

// Actor kinds of a timeline event.
const (
	ActorContact = "contact"
	ActorUser    = "user"
	ActorSystem  = "system"
)

// Event kinds of the timeline.
const (
	EventCreated  = "created"
	EventReopened = "reopened"
	EventResolved = "resolved"
)

// Event is one fact of the timeline of a conversation.
type Event struct {
	ID, ConversationID uuid.UUID
	Kind               string
	ActorType          string
	ActorID            *uuid.UUID
	CreatedAt          time.Time
}

// Errors of the use cases.
var (
	// ErrNotFound: the conversation does not exist for the company, or its inbox is not
	// visible to the person. The two look alike.
	ErrNotFound = errors.New("conversations: not found")
	// ErrVersionConflict: the conversation changed since the version the caller read.
	ErrVersionConflict = errors.New("conversations: version conflict")
	// ErrInvalidTransition: the status change is not allowed from the current status.
	ErrInvalidTransition = errors.New("conversations: invalid status transition")
	// ErrContactBlocked: an agent cannot start a conversation with a blocked contact.
	ErrContactBlocked = errors.New("conversations: the contact is blocked")
	// ErrActiveExists: the pair already has an active conversation (reopening a resolved
	// one while a newer one is active).
	ErrActiveExists = errors.New("conversations: the contact already has an active conversation")
	// ErrJobTenantMismatch: a job ran for another company than its arguments say.
	ErrJobTenantMismatch = errors.New("conversations: job company mismatch")
	// ErrInvalidCursor: a list cursor that is not one of ours.
	ErrInvalidCursor = errors.New("conversations: invalid cursor")
)

// CanResolve reports whether a conversation in status s may be resolved by an agent.
func CanResolve(s Status) bool { return s.Active() }

// CanReopen reports whether a conversation in status s may be reopened by an agent.
func CanReopen(s Status) bool { return s == StatusResolved }
