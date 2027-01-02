// Package calls is the public API of the calls module (spec 0069): a WhatsApp call rings the
// agents of its inbox who take calls, the first who answers talks from the browser, and the
// call is kept in the conversation. Other modules import only this package.
package calls

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	chttp "github.com/Olmedo1996/omni/internal/modules/calls/adapters/http"
	cjobs "github.com/Olmedo1996/omni/internal/modules/calls/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/calls/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/calls/app"
	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// The ports bootstrap implements over the other modules.
type (
	// Conversations is what calls needs of the conversations module.
	Conversations = app.Conversations
	// ConversationInfo is what calls shows of a conversation.
	ConversationInfo = app.ConversationInfo
	// CallLine is a call event in the history of a conversation.
	CallLine = app.CallLine
	// Inboxes is what calls needs of the inboxes module.
	Inboxes = app.Inboxes
	// Inbox is what calls needs of an inbox.
	Inbox = app.Inbox
	// Actor is the person who asks.
	Actor = app.Actor
	// Presence tells which people have the panel open now.
	Presence = app.Presence
	// Hours reads the business hours of an inbox.
	Hours = app.Hours
	// BusinessHours are the business hours of an inbox.
	BusinessHours = domain.Hours
	// BusinessDay is one day of them.
	BusinessDay = domain.Day
	// Provider talks to WhatsApp.
	Provider = app.Provider
	// ProviderSettings is what the provider must know of an inbox's call settings.
	ProviderSettings = app.ProviderSettings
	// Recordings keeps the recordings of calls in their conversations.
	Recordings = app.Recordings
	// ProviderPermission is the customer's permission to be called, as the provider says it.
	ProviderPermission = app.ProviderPermission
	// Weekly is one day of the call hours WhatsApp keeps.
	Weekly = domain.Weekly
	// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
	Inserter = cjobs.Inserter
)

// ProviderWhatsApp is the provider of the inboxes that take calls.
const ProviderWhatsApp = domain.ProviderWhatsApp

// Errors other modules may see.
var (
	ErrNotFound         = domain.ErrNotFound
	ErrProviderFailed   = domain.ErrProviderFailed
	ErrNoAddress        = domain.ErrNoAddress
	ErrPermissionNeeded = domain.ErrPermissionNeeded
	ErrNotYet           = domain.ErrNotYet
	// ErrRecordingTooLarge and ErrRecordingType are a recording omni cannot keep.
	ErrRecordingTooLarge = domain.ErrRecordingTooLarge
	ErrRecordingType     = domain.ErrRecordingType
)

// The states of the customer's permission to be called.
const (
	PermissionNone      = domain.PermissionNone
	PermissionTemporary = domain.PermissionTemporary
	PermissionPermanent = domain.PermissionPermanent
)

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Clock         clock.Clock
	Conversations Conversations
	Inboxes       Inboxes
	Presence      Presence
	Hours         Hours
	Provider      Provider
	// Recordings keeps the recordings of calls (spec 0069 part 3); nil records none.
	Recordings Recordings
	// Jobs queues the provider actions and the missed-call messages; nil where none are queued.
	Jobs Inserter
}

// Module wires the use cases and adapters of calls.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Conversations: d.Conversations, Inboxes: d.Inboxes, Presence: d.Presence, Hours: d.Hours,
		Provider: d.Provider, Jobs: cjobs.Enqueuer{Jobs: d.Jobs}, Publish: publisher{}, Audit: auditAdapter{},
		Recordings: d.Recordings,
		Clock:      d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		chttp.HandlerWithOptions(chttp.NewStrictHandlerWithOptions(
			chttp.NewServer(m.svc), nil, chttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), chttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the jobs: the provider actions, the missed-call messages and the sweep.
func (m *Module) AddWorkers(ws *jobs.Workers) { cjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the sweep that ends calls nobody answered and
// calls whose agent closed the panel.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{cjobs.SweepPeriodicJob()} }

// Event is a call notice of a provider, in the company of the inbox.
type Event = app.Event

// The kinds of a call notice.
const (
	EventConnect   = "connect"
	EventTerminate = "terminate"
	EventStatus    = "status"
)

// HandleEvent applies a call notice in the transaction of ctx (the channel's receipt): the
// call rings, stops or ends. It is idempotent.
func (m *Module) HandleEvent(ctx context.Context, e Event) error { return m.svc.HandleEvent(ctx, e) }

// Sweep runs the sweep now (tests; the periodic job does it otherwise).
func (m *Module) Sweep(ctx context.Context) error { return m.svc.Sweep(ctx) }

// RunProviderAction runs a queued provider action now (tests; the job does it otherwise).
func (m *Module) RunProviderAction(ctx context.Context, tenant, call uuid.UUID, action string) error {
	return m.svc.RunProviderAction(ctx, tenant, call, action)
}

// JoinRecording joins a queued recording now (tests; the job does it otherwise).
func (m *Module) JoinRecording(ctx context.Context, tenant, call uuid.UUID) error {
	return m.svc.JoinRecording(ctx, tenant, call)
}

// SendMissedMessage sends a queued missed-call message now (tests; the job does it otherwise).
func (m *Module) SendMissedMessage(ctx context.Context, tenant, call uuid.UUID) error {
	return m.svc.SendMissedMessage(ctx, tenant, call)
}

// authAdapter checks the permissions of spec 0069 §10.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role == tenancy.RoleAdmin}, nil
}

func (a authAdapter) Agent(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Writer(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsWrite)
}

func (a authAdapter) ManageInbox(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermInboxesManage)
}

// publisher sends each person a calls.changed event when the transaction commits.
type publisher struct{}

func (publisher) CallsChanged(ctx context.Context, tenant uuid.UUID, users []uuid.UUID) error {
	at := time.Now().UTC()
	for _, u := range users {
		if err := realtime.Publish(ctx, realtime.Event{Type: realtime.CallsChanged, TenantID: tenant, UserID: u, At: at}); err != nil {
			return err
		}
	}
	return nil
}

// auditAdapter records who changed the call settings of an inbox.
type auditAdapter struct{}

func (auditAdapter) CallSettingsChanged(ctx context.Context, inbox uuid.UUID, changes map[string][2]any) error {
	fields := make([]string, 0, len(changes))
	for f := range changes {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	cs := make([]audit.Change, 0, len(fields))
	for _, f := range fields {
		cs = append(cs, audit.Change{Field: f, Old: changes[f][0], New: changes[f][1]})
	}
	return audit.Record(ctx, audit.Event{Action: "inbox.call_settings_changed", TargetType: audit.TargetInbox, TargetID: inbox, Changes: cs})
}
