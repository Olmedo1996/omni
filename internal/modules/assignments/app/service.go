// Package app holds the use cases of automatic assignment (spec 0027). It knows no
// infrastructure: persistence, the other modules, jobs and transactions are ports
// implemented in adapters/ and wired in the root package.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person of a request in their active company.
type Actor struct {
	TenantID, UserID uuid.UUID
	// ManageInboxes: may change inboxes (administrator). Supervisor: may see the queue of
	// the inboxes they belong to.
	ManageInboxes, Supervisor bool
}

// Auth checks the request: any member of the company may see and change their own
// availability.
type Auth interface {
	Member(ctx context.Context) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx, or one without company for the
// sweep that lists the companies (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Inbox is what assignment needs of an inbox.
type Inbox struct {
	AutoAssign bool
	Max        *int
	Archived   bool
}

// Inboxes is what assignment needs of the inboxes module, in the transaction of ctx.
type Inboxes interface {
	// Get returns domain.ErrNotFound when the inbox is not one of the company.
	Get(ctx context.Context, inbox uuid.UUID) (Inbox, error)
	// Lock is Get that also takes the lock the assignments of the inbox take turns on.
	Lock(ctx context.Context, inbox uuid.UUID) (Inbox, error)
	IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error)
	MemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
	// AutoAssignMemberIDs are the members that receive its conversations automatically.
	AutoAssignMemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
	// AutoAssignInboxesOf are the inboxes that assign automatically where the person receives.
	AutoAssignInboxesOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
	// AutoAssignInboxIDs are the inboxes of the company that assign automatically.
	AutoAssignInboxIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Teams is what assignment needs of the teams module, in the transaction of ctx.
type Teams interface {
	// AutoAssign reports whether the team shares its conversations automatically, and its members.
	AutoAssign(ctx context.Context, team uuid.UUID) (bool, []uuid.UUID, error)
}

// Load is how many active conversations a person owns, in the company and in one inbox.
type Load struct{ Total, InInbox int }

// Waiting is a waiting conversation locked by the job.
type Waiting struct {
	ID         uuid.UUID
	TeamID     *uuid.UUID
	ReturnedBy *uuid.UUID
}

// QueueItem is a waiting conversation as the queue screen shows it.
type QueueItem struct {
	ID, ContactID uuid.UUID
	Number        int64
	TeamID        *uuid.UUID
	Priority      string
	WaitingSince  *time.Time
	WaitingReason string
}

// Conversations is what assignment needs of the conversations module, in the transaction
// of ctx.
type Conversations interface {
	WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error)
	MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) error
	LockWaiting(ctx context.Context, id uuid.UUID) (Waiting, bool, error)
	Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]Load, error)
	AutoAssign(ctx context.Context, id, user uuid.UUID, active int) error
	SetWaitingReason(ctx context.Context, id, inbox uuid.UUID, reason string) error
	WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error)
	ReturnToQueue(ctx context.Context, inbox, user uuid.UUID) error
	ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]QueueItem, error)
}

// Repository is the persistence of availability, in the transaction of ctx.
type Repository interface {
	// Get returns the row of the person, or the default (online, never seen) when there is none.
	Get(ctx context.Context, user uuid.UUID) (domain.Availability, error)
	Set(ctx context.Context, user uuid.UUID, s domain.Status, now time.Time) (domain.Availability, error)
	Ensure(ctx context.Context, users []uuid.UUID, now time.Time) error
	// Heartbeat marks the people as seen now and returns the ones that were not connected
	// (seen before staleBefore, or never) and are online.
	Heartbeat(ctx context.Context, users []uuid.UUID, now, staleBefore time.Time) ([]uuid.UUID, error)
	// List returns the rows of the people; people without one are online and never seen.
	List(ctx context.Context, users []uuid.UUID) ([]domain.Availability, error)
	// Lock locks the row of the person (it must exist).
	Lock(ctx context.Context, user uuid.UUID) (domain.Availability, error)
	MarkAutoAssigned(ctx context.Context, user uuid.UUID, now time.Time) error
	// TenantIDs lists the companies (in a transaction without company).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Enqueuer enqueues the assignment job of an inbox in the transaction of ctx. A job already
// waiting for that inbox is not repeated.
type Enqueuer interface {
	AssignInbox(ctx context.Context, tenant, inbox uuid.UUID) error
}

// Deps are what the service needs.
type Deps struct {
	Auth          Auth
	Tx            TxRunner
	Repo          Repository
	Conversations Conversations
	Inboxes       Inboxes
	Teams         Teams
	Enqueuer      Enqueuer
	Clock         clock.Clock
	Logger        *slog.Logger
}

// Service is the automatic assignment use cases.
type Service struct {
	d Deps
	m *metrics
}

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d, m: newMetrics()}
}
