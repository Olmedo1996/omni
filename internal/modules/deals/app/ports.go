// Package app holds the use cases of the sales pipeline (spec 0060): the pipelines and their
// stages, the board, and deals that are created, edited, moved, won, lost and reopened.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks the permissions of spec 0060 §3.
type Authorizer interface {
	// Read needs deals.read.
	Read(ctx context.Context) (Actor, error)
	// Write needs deals.write.
	Write(ctx context.Context) (Actor, error)
	// Manage needs deals.manage (administrators).
	Manage(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions of the company of ctx.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// IDs makes new ids.
type IDs interface{ New() uuid.UUID }

// Filter narrows the cards of the board.
type Filter struct {
	OwnerID *uuid.UUID
	Q       string
	// ClosedSince: won and lost deals closed before it are not on the board.
	ClosedSince time.Time
}

// Cursor is where a page of a column continues.
type Cursor struct {
	Position float64
	ID       uuid.UUID
}

// StageTotal is how many deals a column holds and their amount, in cents.
type StageTotal struct {
	StageID uuid.UUID
	Count   int64
	Amount  int64
}

// Event is a line of the history of a deal.
type Event struct {
	ID        uuid.UUID
	Kind      string
	FromStage *uuid.UUID
	ToStage   *uuid.UUID
	ActorID   *uuid.UUID
	ActorName string
	At        time.Time
}

// NewEvent is a line to add to the history.
type NewEvent struct {
	ID, DealID         uuid.UUID
	Kind               string
	FromStage, ToStage *uuid.UUID
	ActorID            *uuid.UUID
	At                 time.Time
}

// Move is where a deal goes.
type Move struct {
	StageID    uuid.UUID
	Status     domain.Status
	Position   float64
	LostReason *string
	ClosedAt   *time.Time
}

// Repository stores pipelines and deals in the transaction of ctx.
type Repository interface {
	CountPipelines(ctx context.Context) (int64, error)
	InsertPipeline(ctx context.Context, p domain.Pipeline, now time.Time) (domain.Pipeline, error)
	// InsertDefaultPipeline returns false when another request created it first.
	InsertDefaultPipeline(ctx context.Context, p domain.Pipeline, now time.Time) (domain.Pipeline, bool, error)
	Pipelines(ctx context.Context, withArchived bool) ([]domain.Pipeline, error)
	Pipeline(ctx context.Context, id uuid.UUID, lock bool) (domain.Pipeline, error)
	UpdatePipeline(ctx context.Context, p domain.Pipeline, archivedAt *time.Time, version int, now time.Time) (domain.Pipeline, error)
	TouchPipeline(ctx context.Context, id uuid.UUID, version int, now time.Time) (domain.Pipeline, error)
	InsertStage(ctx context.Context, s domain.Stage, now time.Time) error
	UpdateStage(ctx context.Context, s domain.Stage, now time.Time) (bool, error)
	ArchiveStage(ctx context.Context, id uuid.UUID, now time.Time) error
	DealsInStage(ctx context.Context, stage uuid.UUID) (int64, error)
	Stage(ctx context.Context, id uuid.UUID, lock bool) (domain.Stage, error)

	InsertDeal(ctx context.Context, d domain.Deal, now time.Time) error
	Deal(ctx context.Context, id uuid.UUID) (domain.Deal, error)
	LockDeal(ctx context.Context, id uuid.UUID) (domain.Deal, error)
	UpdateDeal(ctx context.Context, id uuid.UUID, f domain.DealFields, version int, now time.Time) (bool, error)
	MoveDeal(ctx context.Context, id uuid.UUID, m Move, version int, now time.Time) (bool, error)
	DeleteDeal(ctx context.Context, id uuid.UUID, version int) (bool, error)
	// Position of a card of the stage; ErrNotFound when it is not there.
	Position(ctx context.Context, stage, deal uuid.UUID) (float64, error)
	LastPosition(ctx context.Context, stage uuid.UUID) (float64, error)
	// Next is the first position after p in the stage, nil when none; Previous the last before.
	Next(ctx context.Context, stage uuid.UUID, p float64, moving uuid.UUID) (*float64, error)
	Previous(ctx context.Context, stage uuid.UUID, p float64, moving uuid.UUID) (*float64, error)
	Renumber(ctx context.Context, stage uuid.UUID) error
	Totals(ctx context.Context, pipeline uuid.UUID, f Filter) ([]StageTotal, error)
	// Report reads the report of a pipeline since a time (spec 0073).
	Report(ctx context.Context, pipeline uuid.UUID, since time.Time) (ReportData, error)
	StageDeals(ctx context.Context, stage uuid.UUID, f Filter, after Cursor, limit int) ([]domain.Deal, error)
	ContactDeals(ctx context.Context, contact uuid.UUID) ([]domain.Deal, error)
	ConversationDeals(ctx context.Context, conversation uuid.UUID) ([]domain.Deal, error)
	InsertEvent(ctx context.Context, e NewEvent) error
	Events(ctx context.Context, deal uuid.UUID) ([]Event, error)

	ContactExists(ctx context.Context, id uuid.UUID) (bool, error)
	// ConversationContact is the contact of a conversation; ErrNotFound when there is none.
	ConversationContact(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	IsMember(ctx context.Context, user uuid.UUID) (bool, error)
}

// Publisher announces deals.changed to the company at commit.
type Publisher interface {
	DealsChanged(ctx context.Context) error
}

// Deps are what the service needs.
type Deps struct {
	Auth      Authorizer
	Tx        TxRunner
	Repo      Repository
	Publisher Publisher
	Clock     clock.Clock
	IDs       IDs
	Logger    *slog.Logger
	// Locale is the company's language ("es" or "en"): the names of the first pipeline.
	Locale func(ctx context.Context) string
	// Currency is the company's currency for the first pipeline; "" is USD.
	Currency func(ctx context.Context) string
	// Webhooks and Automator are set late (spec 0077); nil tells nobody.
	Webhooks  Webhooks
	Automator Automator
}
