// Package app holds the use cases of satisfaction surveys (spec 0042): the survey of each
// inbox, sending one when a conversation is resolved, the customer's answer and the report.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks who may do what (§3).
type Authorizer interface {
	// Manage needs inboxes.manage (administrator).
	Manage(ctx context.Context) (Actor, error)
	// Reports needs reports.read (administrator and supervisor).
	Reports(ctx context.Context) (Actor, error)
	// Member is any person of the company.
	Member(ctx context.Context) (Actor, error)
}

// TxRunner opens transactions: of the company of ctx, or global to find the companies.
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// SurveyRow is a survey as stored, with its answer when it has one.
type SurveyRow = domain.Survey

// NewSurvey is a survey to insert.
type NewSurvey struct {
	ID, ConversationID, InboxID uuid.UUID
	CycleStartedAt              time.Time
	TeamID, AssigneeID          *uuid.UUID
	TokenHash                   []byte
	SentAt, ExpiresAt           time.Time
}

// Filter narrows the report (§9). Empty lists take every value.
type Filter struct {
	Since, Until time.Time
	Inboxes      []uuid.UUID
	Teams        []uuid.UUID
	Agents       []uuid.UUID
	Ratings      []int
}

// Cursor is where a page of responses continues: after this survey.
type Cursor struct {
	SentAt time.Time
	ID     uuid.UUID
}

// ResponseLine is a line of the report's list.
type ResponseLine struct {
	SurveyID       uuid.UUID
	ConversationID uuid.UUID
	Number         int64
	ContactName    string
	InboxID        uuid.UUID
	TeamID         *uuid.UUID
	AssigneeID     *uuid.UUID
	SentAt         time.Time
	Rating         int
	Comment        string
	RespondedAt    time.Time
}

// Repository is the persistence of the module, in the transaction of ctx.
type Repository interface {
	Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error)
	SaveSettings(ctx context.Context, s domain.Settings, by uuid.UUID, now time.Time) (domain.Settings, error)
	AnyEnabled(ctx context.Context) (bool, error)
	InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error)
	// Resolution reads the conversation under its row lock.
	Resolution(ctx context.Context, conversation uuid.UUID) (domain.Resolution, error)
	// InsertSurvey reports false when the cycle already has a survey.
	InsertSurvey(ctx context.Context, s NewSurvey) (bool, error)
	DeleteSurvey(ctx context.Context, id uuid.UUID) error
	SurveyByToken(ctx context.Context, hash []byte) (domain.Survey, error)
	SurveyByID(ctx context.Context, id uuid.UUID) (domain.Survey, error)
	ConversationSurveys(ctx context.Context, conversation uuid.UUID) ([]domain.Survey, error)
	// Answer stores the answer of an open survey; domain.ErrClosed when it is not open.
	Answer(ctx context.Context, survey uuid.UUID, a domain.Answer, now time.Time) (domain.Response, error)
	TenantName(ctx context.Context, tenant uuid.UUID) (string, error)
	TenantLocale(ctx context.Context, tenant uuid.UUID) (string, error)
	TenantTimeZone(ctx context.Context, tenant uuid.UUID) (string, error)
	Figures(ctx context.Context, f Filter) (domain.Figures, error)
	Responses(ctx context.Context, f Filter, after *Cursor, limit int) ([]ResponseLine, error)
	PurgeUnanswered(ctx context.Context, before time.Time) (int64, error)
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// Conversations is the conversations module.
type Conversations interface {
	// Send sends text to the customer as the automatic reply "csat" of the inbox, in the
	// transaction of ctx. sent false with a problem when it cannot go (window closed,
	// blocked contact).
	Send(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error)
	// Line records a csat line of the conversation's history and announces it; csat_received
	// lets rules react (spec 0031).
	Line(ctx context.Context, l Line) error
	// CanSee reports whether the person of ctx may see the conversation.
	CanSee(ctx context.Context, conversation uuid.UUID) (bool, error)
}

// Line is a csat line of a conversation's history.
type Line struct {
	Conversation uuid.UUID
	Kind         string
	Survey       uuid.UUID
	// Reason is why a survey was not sent, or the rating ("1" to "5") received.
	Reason string
	Rating int
	At     time.Time
}

// Timeline kinds of spec 0042.
const (
	LineSent     = "csat_sent"
	LineNotSent  = "csat_not_sent"
	LineReceived = "csat_received"
)

// Enqueuer queues the send job in the transaction of ctx (InsertTx).
type Enqueuer interface {
	EnqueueSend(ctx context.Context, t SendJob) error
}

// SendJob is a resolution to decide a survey for.
type SendJob struct {
	TenantID, ConversationID, EventID uuid.UUID
}

// Deps are what the service needs.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Conversations Conversations
	Enqueuer      Enqueuer
	// PublicURL is where the dashboard is served (APP_PUBLIC_URL), for the survey's link.
	PublicURL string
	Clock     clock.Clock
	IDs       interface{ New() uuid.UUID }
	Random    io.Reader
	Logger    *slog.Logger
}

// Service runs the use cases.
type Service struct {
	d Deps
	// webhooks hears ratings (spec 0043); set with UseWebhooks.
	webhooks Webhooks
}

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

func (s *Service) now() time.Time { return s.d.Clock.Now() }
