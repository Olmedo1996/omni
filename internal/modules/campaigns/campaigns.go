// Package campaigns is the public API of the campaigns module (spec 0059): an approved
// WhatsApp template sent to a segment of contacts at a set pace, with marketing consent,
// opt-out and opt-in words and a report. Other modules import only this package.
package campaigns

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	chttp "github.com/Olmedo1996/omni/internal/modules/campaigns/adapters/http"
	cjobs "github.com/Olmedo1996/omni/internal/modules/campaigns/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = cjobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Contacts      *contacts.Module
	Conversations *conversations.Module
	// Jobs queues the advance, the sends and the replies; nil where none are queued.
	Jobs  Inserter
	Clock clock.Clock
}

// Module wires the use cases and adapters of campaigns.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	var ct app.Contacts
	if d.Contacts != nil {
		ct = contactsAdapter{d.Contacts}
	}
	var conv app.Conversations
	if d.Conversations != nil {
		conv = conversationsAdapter{d.Conversations}
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Contacts: ct, Conversations: conv,
		Enqueuer: cjobs.Enqueuer{Jobs: d.Jobs}, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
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

// AddWorkers registers the jobs: the tick, the advance, the sends and the replies.
func (m *Module) AddWorkers(ws *jobs.Workers) { cjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the tick that wakes due campaigns.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{cjobs.TickPeriodicJob()} }

// Consent hears the contact's opt-out and opt-in words; pass it to the conversations module's
// UseConsent.
func (m *Module) Consent() conversations.ConsentListener { return m.svc }

// Advance runs the advance of a campaign now (tests; the job does it otherwise).
func (m *Module) Advance(ctx context.Context, tenant, campaign uuid.UUID) error {
	return m.svc.Advance(ctx, tenant, campaign)
}

// Tick wakes the due campaigns now (tests; the periodic job does it otherwise).
func (m *Module) Tick(ctx context.Context) (int, error) { return m.svc.Tick(ctx) }

// contactsAdapter reads audiences and changes consent with the contacts module.
type contactsAdapter struct{ m *contacts.Module }

var _ app.Contacts = contactsAdapter{}

func audienceOut(c contacts.AudienceContact) app.AudienceContact {
	return app.AudienceContact{ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Consent: c.Consent, Blocked: c.Blocked,
		Attributes: c.CustomAttributes}
}

func (a contactsAdapter) Audience(ctx context.Context, f listfilter.Filter, after uuid.UUID, limit int) ([]app.AudienceContact, error) {
	list, err := a.m.Audience(ctx, f, after, limit)
	if err != nil {
		return nil, err
	}
	out := make([]app.AudienceContact, 0, len(list))
	for _, c := range list {
		out = append(out, audienceOut(c))
	}
	return out, nil
}

func (a contactsAdapter) CountAudience(ctx context.Context, f listfilter.Filter) (app.AudienceCounts, error) {
	n, err := a.m.CountAudience(ctx, f)
	return app.AudienceCounts{Total: n.Total, Blocked: n.Blocked, NoPhone: n.NoPhone, Granted: n.Granted, Unknown: n.Unknown,
		Revoked: n.Revoked, PhoneGranted: n.PhoneGranted, PhoneNotRevoked: n.PhoneNotRevoked}, err
}

func (a contactsAdapter) ContactForCampaign(ctx context.Context, id uuid.UUID) (app.AudienceContact, bool, error) {
	c, ok, err := a.m.ContactForCampaign(ctx, id)
	return audienceOut(c), ok, err
}

func (a contactsAdapter) SystemConsent(ctx context.Context, id uuid.UUID, status, source string) (bool, error) {
	return a.m.SystemConsent(ctx, id, status, source)
}

// conversationsAdapter sends with the conversations module.
type conversationsAdapter struct{ m *conversations.Module }

var _ app.Conversations = conversationsAdapter{}

func (a conversationsAdapter) SendTemplate(ctx context.Context, inbox, contact uuid.UUID, name, lang string, vars map[string]string,
	clientID, campaign string) (app.Sent, string, error) {
	out, problem, err := a.m.SendCampaign(ctx, conversations.CampaignSend{Inbox: inbox, Contact: contact,
		Template: conversations.TemplateRequest{Name: name, Language: lang, Variables: vars}, ClientID: clientID, Name: campaign})
	return app.Sent{ConversationID: out.ConversationID, MessageID: out.MessageID}, problem, err
}

func (a conversationsAdapter) Reply(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	sent, problem, err := a.m.SendConsentReply(ctx, conversation, text, clientID)
	if errors.Is(err, conversations.ErrNotFound) {
		// The conversation was deleted, or is of no company of ctx: nothing to answer, and a retry never will.
		return false, "conversation_gone", nil
	}
	return sent, problem, err
}

// authAdapter checks the permissions of spec 0059 §3.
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
	return a.actor(ctx, tenancy.PermCampaignsManage)
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermCampaignsRead)
}
