// Package app holds the use cases of SLA (spec 0034): policies, applying one to a
// conversation, the check job that finds missed targets, and the report.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks who may do what (§3).
type Authorizer interface {
	// Manage needs sla.manage (administrator).
	Manage(ctx context.Context) (Actor, error)
	// Apply needs sla.apply (administrator and supervisor).
	Apply(ctx context.Context) (Actor, error)
	// Member is any person of the company.
	Member(ctx context.Context) (Actor, error)
	// Reports needs reports.read.
	Reports(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions: of the company of ctx, or global to find the companies.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// BusinessHours gives the clock of an inbox's business hours, in the transaction of ctx (the
// automations module, spec 0031).
type BusinessHours interface {
	BusinessClock(ctx context.Context, inbox uuid.UUID) (add func(from time.Time, seconds float64) (time.Time, bool), between func(from, to time.Time) float64, err error)
}

// Timeline is the conversations module: it writes the SLA lines of a conversation's history
// and announces the change; a missed target also notifies and lets rules react (§7).
type Timeline interface {
	// SLAEvent records kind (sla_applied, sla_removed or sla_missed) in the transaction of ctx.
	// reason is the target of sla_missed. A nil actor is the system; rule names the rule
	// that acted, if one did.
	SLAEvent(ctx context.Context, e TimelineEvent) error
	// CanSee reports whether the person of ctx may see the conversation, in the transaction
	// of ctx.
	CanSee(ctx context.Context, conversation uuid.UUID) (bool, error)
}

// TimelineEvent is an SLA line of a conversation's history.
type TimelineEvent struct {
	Conversation uuid.UUID
	Kind         string
	Policy       uuid.UUID
	Reason       string
	UserID       *uuid.UUID
	RuleID       *uuid.UUID
	RuleName     string
	At           time.Time
}

// Timeline kinds.
const (
	EventApplied = "sla_applied"
	EventRemoved = "sla_removed"
	EventMissed  = "sla_missed"
)

// ConversationState is what applying needs of a conversation.
type ConversationState struct {
	ID                 uuid.UUID
	InboxID            uuid.UUID
	TeamID, AssigneeID *uuid.UUID
	Status             string
	CycleStartedAt     *time.Time
	CycleRepliedAt     *time.Time
	AwaitingReplySince *time.Time
}

// Applied is one cycle of a policy on a conversation, as stored.
type Applied struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	PolicyID       uuid.UUID
	PolicyName     string
	Targets        domain.Targets
	BusinessHours  bool
	InboxID        uuid.UUID
	StartedAt      time.Time
	EndedAt        *time.Time
	EndReason      string
	FirstResponse  domain.Target
	NextResponse   domain.Target
	Resolution     domain.Target
	Outcome        string
}

// NewApplied is a cycle to store.
type NewApplied struct {
	ID, ConversationID, PolicyID, InboxID uuid.UUID
	PolicyName                            string
	Targets                               domain.Targets
	BusinessHours                         bool
	StartedAt                             time.Time
	ByType                                string
	ByID                                  *uuid.UUID
}

// Evaluation is what the check stores of a cycle.
type Evaluation struct {
	ID                                      uuid.UUID
	FirstResponse, NextResponse, Resolution domain.Target
	Outcome                                 string
	NextCheck                               *time.Time
	Now                                     time.Time
}

// MissRow is a missed target to store, with the conversation's dimensions then.
type MissRow struct {
	AppliedID, ConversationID, PolicyID, InboxID uuid.UUID
	TeamID, AssigneeID                           *uuid.UUID
	Miss                                         domain.Miss
}

// Facts is what the check needs of a conversation now.
type Facts struct {
	InboxID            uuid.UUID
	TeamID, AssigneeID *uuid.UUID
	CycleRepliedAt     *time.Time
}

// ReportFilter narrows the report.
type ReportFilter struct {
	From, Until                time.Time
	Policy, Inbox, Team, Agent *uuid.UUID
}

// ReportTotals are the counts of the report.
type ReportTotals struct{ Cycles, Conversations, Hit, Missed, Misses int64 }

// ReportMiss is one line of the list of misses.
type ReportMiss struct {
	Kind               string
	MissedAt, DueAt    time.Time
	ConversationID     uuid.UUID
	ConversationNumber int64
	PolicyID           uuid.UUID
	PolicyName         string
	InboxID            uuid.UUID
	TeamID, AssigneeID *uuid.UUID
	ContactName        string
}

// Repository is the persistence of SLA, in the transaction of ctx.
type Repository interface {
	ListPolicies(ctx context.Context, archived bool) ([]domain.Policy, error)
	GetPolicy(ctx context.Context, id uuid.UUID) (domain.Policy, error)
	InsertPolicy(ctx context.Context, tenant uuid.UUID, p domain.Policy, by uuid.UUID) (domain.Policy, error)
	UpdatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error)
	SetArchived(ctx context.Context, id uuid.UUID, at *time.Time) (domain.Policy, error)

	ConversationState(ctx context.Context, id uuid.UUID) (ConversationState, error)
	ActiveSLA(ctx context.Context, conversation uuid.UUID) (Applied, bool, error)
	EndSLA(ctx context.Context, id uuid.UUID, reason string, at time.Time) error
	InsertSLA(ctx context.Context, tenant uuid.UUID, a NewApplied) error
	CloseIntervals(ctx context.Context, applied uuid.UUID, at time.Time) error
	InsertWait(ctx context.Context, tenant, applied uuid.UUID, at time.Time) error
	InsertPause(ctx context.Context, tenant, applied uuid.UUID, at time.Time) error

	Companies(ctx context.Context) ([]uuid.UUID, error)
	TakeToCheck(ctx context.Context, now time.Time, batch int) ([]Applied, error)
	GetSLA(ctx context.Context, id uuid.UUID) (Applied, error)
	Intervals(ctx context.Context, ids []uuid.UUID) (waits, pauses map[uuid.UUID][]domain.Interval, err error)
	FactsOf(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]Facts, error)
	SaveEvaluation(ctx context.Context, e Evaluation) error
	InsertMiss(ctx context.Context, tenant uuid.UUID, m MissRow) (bool, error)
	CurrentOf(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]Applied, error)
	// AtRisk lists the conversations whose running SLA has a target missed or due before
	// soon that still waits on the company, at most limit.
	AtRisk(ctx context.Context, soon time.Time, limit int) ([]uuid.UUID, error)
	// Breached lists the conversations whose running SLA missed a target (spec 0038).
	Breached(ctx context.Context, limit int) ([]uuid.UUID, error)

	ReportTotals(ctx context.Context, f ReportFilter) (ReportTotals, error)
	ReportMisses(ctx context.Context, f ReportFilter, limit int) ([]ReportMiss, error)
	CompanyTimeZone(ctx context.Context, tenant uuid.UUID) (string, error)
}

// Deps are what the use cases need.
type Deps struct {
	Auth     Authorizer
	Tx       TxRunner
	Repo     Repository
	Hours    BusinessHours // nil: every policy counts the whole day
	Timeline Timeline      // nil in tests of policies only
	Clock    clock.Clock
	IDs      interface{ New() uuid.UUID }
	Logger   *slog.Logger
}

// Service runs the use cases.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}
