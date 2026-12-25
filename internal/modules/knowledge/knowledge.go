// Package knowledge is the public API of the knowledge base module (spec 0041): articles
// written in omni, questions with their answers and web pages, cut into pieces that agents
// search and that the AI reads to suggest replies. Other modules import only this package.
package knowledge

import (
	"context"
	"log/slog"
	"net/netip"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/fetch"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/helpweb"
	knowledgehttp "github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/http"
	knowledgejobs "github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/jobs"
	kbpdf "github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/pdf"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// ErrNotFound is what a port answers for something of no company of ctx.
var ErrNotFound = domain.ErrNotFound

// Inserter queues jobs in the transaction of the context (*jobs.Client).
type Inserter = knowledgejobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// AI makes the embeddings (*ai.Module).
	AI app.Embedder
	// Jobs queues the module's jobs in the transaction of a change (*jobs.Client).
	Jobs Inserter
	// AllowPrivateNetwork reads pages in a private network (AI_ALLOW_PRIVATE_NETWORK).
	AllowPrivateNetwork bool
	// Fetcher replaces the page reader (tests); nil uses the real one.
	Fetcher app.Fetcher
	// ReaderKey keys the hash that counts a help center reader once a day (RATE_LIMIT_KEY).
	ReaderKey []byte
	Clock     clock.Clock
}

// Module wires the use cases and adapters of the knowledge base.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Fetcher == nil {
		d.Fetcher = fetch.New(fetch.Options{AllowPrivate: d.AllowPrivateNetwork})
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Embedder: d.AI, Fetcher: d.Fetcher,
		PDF:      kbpdf.Reader{},
		Enqueuer: knowledgejobs.Enqueuer{Jobs: d.Jobs}, Publisher: publisher{}, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
		ReaderKey: d.ReaderKey,
	})}
}

// Mount registers the knowledge HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(knowledgehttp.BodyLimit)
		knowledgehttp.HandlerWithOptions(knowledgehttp.NewStrictHandlerWithOptions(
			knowledgehttp.NewServer(m.svc, m.svc), nil, knowledgehttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), knowledgehttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the workers of the module.
func (m *Module) AddWorkers(ws *jobs.Workers) { knowledgejobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the module's scheduled jobs: the hourly embedding sweep and the daily
// cleanup of the help center.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{knowledgejobs.SweepPeriodicJob(), knowledgejobs.PurgeHelpPeriodicJob()}
}

// Limiter spends one event of value under a policy (the API's rate limiter).
type Limiter = helpweb.Limiter

// PublicOptions configure the public pages of the help center.
type PublicOptions struct {
	Limiter        Limiter
	TrustedProxies []netip.Prefix
	// PublicURL is the panel's origin (APP_PUBLIC_URL); WidgetOrigin serves the web chat.
	PublicURL, WidgetOrigin string
}

// Public registers the pages of the help center (/help/{slug}/...), without a session.
func (m *Module) Public(o PublicOptions) func(chi.Router) {
	h := &helpweb.Handler{
		Svc: m.svc, Limiter: o.Limiter, TrustedProxies: o.TrustedProxies, Logger: m.logger, PublicURL: o.PublicURL,
		WidgetOrigin: o.WidgetOrigin,
	}
	return h.Mount
}

// RateLimits are the policies of the public pages.
func RateLimits() map[string]ratelimit.Limit { return helpweb.Limits() }

// Widgets is the web chat module: the key «Escribinos» opens the chat with.
type Widgets = app.Widgets

// UseWidgets connects the web chat module; call it before serving.
func (m *Module) UseWidgets(w Widgets) { m.svc.UseWidgets(w) }

// PurgeHelp runs the daily cleanup of the help center (tests run it without River).
func (m *Module) PurgeHelp(ctx context.Context) (int64, error) { return m.svc.PurgeHelp(ctx) }

// Index cuts a source into chunks at its version; it and Fetch, Embed and Sweep run the
// module's jobs (tests run them without River).
func (m *Module) Index(ctx context.Context, tenant, source uuid.UUID, version int32) error {
	return m.svc.Index(ctx, tenant, source, version)
}

// Fetch reads a page at its version.
func (m *Module) Fetch(ctx context.Context, tenant, source uuid.UUID, version int32) error {
	return m.svc.Fetch(ctx, tenant, source, version)
}

// Embed embeds the pending chunks of a company.
func (m *Module) Embed(ctx context.Context, tenant uuid.UUID) error { return m.svc.Embed(ctx, tenant) }

// Sweep queues the embedding of every company with chunks.
func (m *Module) Sweep(ctx context.Context) (int, error) { return m.svc.Sweep(ctx) }

// ForAI is the knowledge base as the AI module reads it (ai.Module.UseKnowledge).
func (m *Module) ForAI() ai.Knowledge { return aiAdapter{svc: m.svc} }

type aiAdapter struct{ svc *app.Service }

func (a aiAdapter) Retrieve(ctx context.Context, text, key string) ([]ai.Source, error) {
	found, err := a.svc.Retrieve(ctx, text, key)
	if err != nil {
		return nil, err
	}
	out := make([]ai.Source, len(found))
	for i, f := range found {
		out[i] = ai.Source{ID: f.SourceID, Kind: string(f.Kind), Title: f.Title, URL: f.URL, Content: f.Content}
	}
	return out, nil
}

// authAdapter: every member reads what is live (conversations.read); writing needs
// knowledge.manage (admins and supervisors).
type authAdapter struct{}

func (authAdapter) Member(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Manage: m.Role.Can(tenancy.PermKnowledgeManage)}, nil
}

func (authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermKnowledgeManage)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Manage: true}, nil
}

// publisher announces knowledge.changed to every member of the company of ctx at commit.
type publisher struct{}

func (publisher) SourceChanged(ctx context.Context, _ uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{Type: realtime.KnowledgeChanged, TenantID: tenant})
}
