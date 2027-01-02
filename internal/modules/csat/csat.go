// Package csat is the public API of the satisfaction surveys module (spec 0042): the survey of
// each inbox, sending it when a conversation is resolved, the customer's answer through a
// link and the report. Other modules import only this package.
package csat

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/netip"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	chttp "github.com/Olmedo1996/omni/internal/modules/csat/adapters/http"
	cjobs "github.com/Olmedo1996/omni/internal/modules/csat/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/csat/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/csat/app"
	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = cjobs.Inserter

// Limiter spends one event of value under a policy (the keyed rate limiter).
type Limiter = chttp.Limiter

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// Conversations sends the survey and writes its lines in the history; nil in tests of
	// the settings only.
	Conversations *conversations.Module
	// Jobs queues the survey of each resolution; nil where nothing is resolved.
	Jobs Inserter
	// PublicURL is where the dashboard is served (APP_PUBLIC_URL): the survey's link.
	PublicURL string
	Clock     clock.Clock
}

// Module wires the use cases and adapters of the surveys.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	var conv app.Conversations
	if d.Conversations != nil {
		conv = conversationsAdapter{d.Conversations}
	}
	var enq app.Enqueuer = cjobs.Enqueuer{Jobs: d.Jobs}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Conversations: conv,
		Enqueuer: enq, PublicURL: d.PublicURL, Clock: d.Clock, IDs: id.Random{}, Random: rand.Reader, Logger: d.Logger,
	})}
}

// Mount registers the panel routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		chttp.HandlerWithOptions(chttp.NewStrictHandlerWithOptions(
			chttp.NewServer(m.svc), nil, chttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), chttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// Public returns the routes of the survey page, without a session (spec 0042 §7).
func (m *Module) Public(limiter Limiter, trusted []netip.Prefix) func(chi.Router) {
	p := &chttp.Public{Svc: m.svc, Limiter: limiter, TrustedProxies: trusted, Logger: m.logger}
	return p.Mount
}

// RateLimits are the policies of the public routes.
func RateLimits() map[string]ratelimit.Limit { return chttp.Limits() }

// AddWorkers registers the jobs: the survey of each resolution and the purge.
func (m *Module) AddWorkers(ws *jobs.Workers) { cjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the daily purge of unanswered surveys.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{cjobs.PurgePeriodicJob()} }

// Webhooks is the outgoing webhooks module (spec 0043): it hears the ratings.
type Webhooks = app.Webhooks

// UseWebhooks connects the outgoing webhooks module; call it before serving.
func (m *Module) UseWebhooks(w Webhooks) { m.svc.UseWebhooks(w) }

// Widget is what the web widget needs to show a survey as a card in the chat and take its
// answer there (spec 0079).
func (m *Module) Widget() webchat.Surveys { return widgetAdapter{m.svc} }

type widgetAdapter struct{ svc *app.Service }

var _ webchat.Surveys = widgetAdapter{}

func toWidgetSurvey(s app.WidgetSurvey) webchat.Survey {
	out := webchat.Survey{ID: s.ID, Open: s.Open, ExpiresAt: s.ExpiresAt}
	if r := s.Response; r != nil {
		rating := r.Rating
		out.Rating, out.Comment = &rating, r.Comment
	}
	return out
}

func (a widgetAdapter) Surveys(ctx context.Context, conversation uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]webchat.Survey, error) {
	got, err := a.svc.WidgetSurveys(ctx, conversation, ids)
	out := make(map[uuid.UUID]webchat.Survey, len(got))
	for id, s := range got {
		out[id] = toWidgetSurvey(s)
	}
	return out, err
}

func (a widgetAdapter) Answer(ctx context.Context, conversation, survey uuid.UUID, rating int, comment string) (webchat.Survey, error) {
	s, err := a.svc.AnswerInWidget(ctx, conversation, survey, domain.Answer{Rating: rating, Comment: comment})
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return webchat.Survey{}, webchat.ErrNotFound
	case errors.Is(err, domain.ErrClosed):
		return webchat.Survey{}, webchat.ErrSurveyClosed
	case err != nil:
		var ve *domain.ValidationError
		if errors.As(err, &ve) && len(ve.Fields) > 0 {
			return webchat.Survey{}, webchat.Invalid(ve.Fields[0].Field, ve.Fields[0].Code)
		}
		return webchat.Survey{}, err
	}
	return toWidgetSurvey(s), nil
}

// Send decides and sends the survey of a resolution now (tests; the job does it otherwise).
func (m *Module) Send(ctx context.Context, tenant, conversation, event uuid.UUID) error {
	return m.svc.Send(ctx, app.SendJob{TenantID: tenant, ConversationID: conversation, EventID: event})
}

// Automator wraps the automator of the conversations module: a resolution also queues its
// survey, in the transaction of the change, before the rules hear it.
func (m *Module) Automator(next conversations.Automator) conversations.Automator {
	return automator{svc: m.svc, next: next}
}

type automator struct {
	svc  *app.Service
	next conversations.Automator
}

func (a automator) Trigger(ctx context.Context, e conversations.AutomationEvent) error {
	if e.Kind == conversations.TriggerConversationResolved {
		if err := a.svc.Resolved(ctx, e.ConversationID, e.EventID); err != nil {
			return err
		}
	}
	if a.next == nil {
		return nil
	}
	return a.next.Trigger(ctx, e)
}

// conversationsAdapter sends surveys and writes their lines with the conversations module.
type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func (a conversationsAdapter) Send(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	ok, problem, err := a.m.SendSurvey(ctx, conversation, text, clientID)
	if errors.Is(err, conversations.ErrNotFound) {
		return false, "", domain.ErrNotFound
	}
	return ok, problem, err
}

func (a conversationsAdapter) Line(ctx context.Context, l app.Line) error {
	return a.m.CSATEvent(ctx, conversations.CSATLine{Conversation: l.Conversation, Kind: l.Kind, Survey: l.Survey,
		Reason: l.Reason, Rating: l.Rating, At: l.At})
}

func (a conversationsAdapter) CanSee(ctx context.Context, conversation uuid.UUID) (bool, error) {
	return a.m.CanSee(ctx, conversation)
}

// authAdapter checks the permissions of spec 0042 §3.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

func (a authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermInboxesManage)
}
func (a authAdapter) Reports(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermReportsRead)
}
func (a authAdapter) Member(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermTenantRead)
}
