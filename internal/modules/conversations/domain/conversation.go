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
	AssigneeID                       *uuid.UUID // the owner (ADR-0030); nil = in the queue
	AssignedAt                       *time.Time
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
	// Ownership (spec 0014). Transferred is an assignment when someone already owned it.
	EventClaimed     = "claimed"
	EventAssigned    = "assigned"
	EventTransferred = "transferred"
	EventUnassigned  = "unassigned"
)

// Event is one fact of the timeline of a conversation.
type Event struct {
	ID, ConversationID uuid.UUID
	Kind               string
	ActorType          string
	ActorID            *uuid.UUID
	TargetID           *uuid.UUID // who it was assigned or transferred to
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
	// ErrAlreadyClaimed: someone took the conversation first (the UI shows who).
	ErrAlreadyClaimed = errors.New("conversations: already claimed")
	// ErrNotAssignable: the person is not a member of the inbox, so cannot own its conversations.
	ErrNotAssignable = errors.New("conversations: the person cannot be assigned in this inbox")
	// ErrForbidden: only the owner, a supervisor or an administrator may do this.
	ErrForbidden = errors.New("conversations: not allowed on this conversation")
	// ErrNotAssignee: the inbox only lets the assignee answer the contact (assignee_only).
	ErrNotAssignee = errors.New("conversations: only the assignee may answer")
	// ErrNewMessages: the contact wrote after what the agent had seen; they must read first.
	ErrNewMessages = errors.New("conversations: new messages since the last one seen")
	// ErrJobTenantMismatch: a job ran for another company than its arguments say.
	ErrJobTenantMismatch = errors.New("conversations: job company mismatch")
	// ErrInvalidCursor: a list cursor that is not one of ours.
	ErrInvalidCursor = errors.New("conversations: invalid cursor")
)

// CanResolve reports whether a conversation in status s may be resolved by an agent.
func CanResolve(s Status) bool { return s.Active() }

// CanReopen reports whether a conversation in status s may be reopened by an agent.
func CanReopen(s Status) bool { return s == StatusResolved }
