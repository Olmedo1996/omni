// Package app holds the use cases of reports (spec 0033): live numbers, the summary, series
// and tables of a range from the daily aggregates, and the rollup that recomputes them.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks who may read reports (§3).
type Authorizer interface {
	// Reports needs reports.read (administrator and supervisor).
	Reports(ctx context.Context) (Actor, error)
	// Member is any person of the company, for «Mis métricas».
	Member(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions: of the company of ctx, or global to find the companies with
// work (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// WorkingTime counts the business seconds of a span of an inbox, in the transaction of ctx
// (the automations module, spec 0031).
type WorkingTime interface {
	WorkingTime(ctx context.Context, inbox uuid.UUID) (func(from, to time.Time) float64, error)
}

// RateLimiter spends one event of a policy for a value.
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// PolicyReports is the rate limit policy of reports, per person (§7).
const PolicyReports = "reports"

// Live are the conversations now (§5.5).
type Live struct{ Open, Unattended, Unassigned, Pending, Snoozed int64 }

// AssistantOutcome is how many attentions of the AI assistant ended one way (spec 0048 §9):
// End is assistant_handoff or assistant_stopped with its Reason, or "" when none did.
type AssistantOutcome struct {
	End, Reason string
	Count       int64
}

// ToneRow is a group of conversations by the customer's last tone and urgency (spec 0076).
type ToneRow struct {
	Tone                    string
	Urgent                  bool
	Conversations, Resolved int64
	Replied                 int64
	ReplySeconds            float64
}

// LiveAgent is a member, its presence and its open conversations now.
type LiveAgent struct {
	UserID           uuid.UUID
	Name, Presence   string
	Open, Unattended int64
}

// LiveTeam is a team and its open conversations now.
type LiveTeam struct {
	ID                           uuid.UUID
	Name                         string
	Open, Unattended, Unassigned int64
}

// Fact is a fact not rolled up yet.
type Fact struct {
	Kind       string
	SourceID   uuid.UUID
	Day        time.Time
	InboxID    uuid.UUID
	StartedAt  *time.Time
	OccurredAt time.Time
	Seconds    *float64
}

// Business is the business seconds of a fact.
type Business struct {
	Kind     string
	SourceID uuid.UUID
	Seconds  float64
}

// Named is the name of an agent, team or inbox of a table; Gone says it left the company or
// was archived.
type Named struct {
	Name string
	Gone bool
}

// Medians are the medians of the time metrics, by fact kind.
type Medians map[string]struct{ All, Business float64 }

// Repository reads and writes, in the transaction of ctx. Query errors that are the time
// limit come back as domain.ErrTimeout.
type Repository interface {
	SetTimeout(ctx context.Context, d time.Duration) error
	TimeZone(ctx context.Context, tenant uuid.UUID) (string, error)

	Live(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID) (Live, error)
	LiveAgents(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, staleBefore time.Time) ([]LiveAgent, error)
	LiveTeams(ctx context.Context, tenant uuid.UUID, inbox *uuid.UUID) ([]LiveTeam, error)
	// AssistantOutcomes reads the attentions of the AI assistant that started in [since, until).
	AssistantOutcomes(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) ([]AssistantOutcome, error)
	// ToneRows and TonePriorityRaises read the tone of the conversations created in
	// [since, until) and the priorities the AI raised for it (spec 0076).
	ToneRows(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) ([]ToneRow, error)
	TonePriorityRaises(ctx context.Context, tenant uuid.UUID, team, inbox *uuid.UUID, since, until time.Time) (int64, error)

	// Totals and Series read the daily aggregates for no filter or one, and the facts for
	// more than one.
	Totals(ctx context.Context, tenant uuid.UUID, f domain.Filter, r domain.Range) (map[string]domain.Sums, error)
	Series(ctx context.Context, tenant uuid.UUID, f domain.Filter, fact string, r domain.Range) (map[time.Time]domain.Sums, error)
	Table(ctx context.Context, tenant uuid.UUID, dimension string, r domain.Range) (map[uuid.UUID]map[string]domain.Sums, error)
	Medians(ctx context.Context, tenant uuid.UUID, f domain.Filter, since, until time.Time) (Medians, error)
	LastComputed(ctx context.Context, tenant uuid.UUID, r domain.Range) (*time.Time, error)
	Names(ctx context.Context, tenant uuid.UUID, dimension string, ids []uuid.UUID) (map[uuid.UUID]Named, error)

	// Companies lists every company; it runs without a company, where row level security
	// hides the facts, so each one is looked at in its own transaction.
	Companies(ctx context.Context) ([]uuid.UUID, error)
	LockPendingFacts(ctx context.Context, tenant uuid.UUID, limit int) ([]Fact, error)
	SetBusinessSeconds(ctx context.Context, tenant uuid.UUID, b []Business) error
	// Recompute locks the days, rebuilds their aggregates from the facts and marks the
	// facts rolled up.
	Recompute(ctx context.Context, tenant uuid.UUID, days []time.Time, rolled []Fact, now time.Time) error
}

// Deps are what the use cases need.
type Deps struct {
	Auth    Authorizer
	Tx      TxRunner
	Repo    Repository
	Hours   WorkingTime // nil: every span counts whole
	Limiter RateLimiter
	Clock   clock.Clock
	// Timeout bounds each query of a report; 0 means DefaultTimeout.
	Timeout time.Duration
	Logger  *slog.Logger
}

// DefaultTimeout is the time limit of a report query when Deps.Timeout is 0.
const DefaultTimeout = 5 * time.Second

// PresenceWindow is how long a heartbeat keeps a person online (spec 0027).
const PresenceWindow = 90 * time.Second

// Service implements the use cases.
type Service struct{ d Deps }

// NewService returns the service.
func NewService(d Deps) *Service {
	if d.Timeout <= 0 {
		d.Timeout = DefaultTimeout
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{d: d}
}
