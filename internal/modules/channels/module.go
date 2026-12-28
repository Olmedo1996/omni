package channels

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	chhttp "github.com/Olmedo1996/omni/internal/modules/channels/adapters/http"
	chjobs "github.com/Olmedo1996/omni/internal/modules/channels/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/channels/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Ports and types other code implements or receives. They are aliases.
type (
	// Adapter is the port of one provider: verify a webhook and parse it.
	Adapter = app.Adapter
	// Handshaker is an optional Adapter part: the provider checks the URL with a GET.
	Handshaker = app.Handshaker
	// Connection is what the receiver needs of a connection.
	Connection = app.Connection
	// Resolver finds a connection and its credentials by webhook token.
	Resolver = app.Resolver
	// Contacts finds or creates the contact of a sender.
	Contacts = app.Contacts
	// ResolveInput is a sender seen by ingestion.
	ResolveInput = app.ResolveInput
	// Resolved is the contact of a sender.
	Resolved = app.Resolved
	// Sink consumes accepted events (conversations, spec 0011).
	Sink = app.Sink
	// Accepted is an event that passed ingestion.
	Accepted = app.Accepted
	// Limiter spends one event of a policy for a value.
	Limiter = app.Limiter
	// Redactor hides sensitive data before a receipt is stored (spec 0066).
	Redactor = app.Redactor
	// Inboxes resolves the connection of an inbox (adapted by bootstrap).
	Inboxes = app.Inboxes
	// JobInserter enqueues jobs in the transaction of the context (*jobs.Client).
	JobInserter = chjobs.Inserter
	// Puller is a provider omni reads from on a schedule (email, spec 0035).
	Puller = app.Puller
	// PullInput is what a Puller gets.
	PullInput = app.PullInput
	// PullResult is what a Puller read.
	PullResult = app.PullResult
	// PullState is where the reading of a mailbox stands.
	PullState = app.PullState
	// PullSource reads a connection's settings for a pull (integrations, via bootstrap).
	PullSource = app.PullSource
	// PullConnection is a connection with its decrypted settings.
	PullConnection = app.PullConnection
	// InboundEmail is what an email event carries beyond its text (spec 0035).
	InboundEmail = domain.InboundEmail
)

// ErrPullLogin is a Puller's error when the provider refused the credentials.
var ErrPullLogin = app.ErrPullLogin

// ErrUnknownWebhook is what a Resolver returns when no active connection matches.
var ErrUnknownWebhook = domain.ErrUnknownWebhook

// ErrNotYet is what a Sink returns for an event about something not stored yet; the
// receipt is tried again for a while (see domain.ErrNotYet).
var ErrNotYet = domain.ErrNotYet

// ErrOwnEcho is what a Sink returns for the echo of a message omni sent; the receipt is
// discarded as its own echo.
var ErrOwnEcho = domain.ErrOwnEcho

// EchoWait is how long an echo waits for omni's send to store its provider id before it is
// taken as a message written outside omni (spec 0051 §5.4).
const EchoWait = domain.EchoWait

// ErrInboxNotFound is what an Inboxes port returns for an inbox the company does not have.
var ErrInboxNotFound = domain.ErrInboxNotFound

// Deps are what the module needs. Sink and Limiter are optional; the rest is required.
type Deps struct {
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	Jobs     JobInserter // nil in processes that never receive webhooks
	Resolver Resolver
	Contacts Contacts
	Sink     Sink
	Limiter  Limiter
	Clock    clock.Clock
	// Inboxes resolves the connection of an inbox for diagnostics (spec 0017); nil disables them.
	Inboxes Inboxes
}

// Module wires receiving and processing of webhooks.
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
		Resolver: d.Resolver, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Enqueuer: chjobs.Enqueuer{Jobs: d.Jobs}, Contacts: d.Contacts, Sink: d.Sink, Limiter: d.Limiter,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
		Auth: manageAuth{}, Inboxes: d.Inboxes, Diag: postgres.Diagnostics{}, Replays: chjobs.Enqueuer{Jobs: d.Jobs},
	})}
}

// ReceiptSummary are the receipt counters of a connection (spec 0017 and 0023).
type ReceiptSummary = app.Summary

// ReceiptSummaryTx returns the receipt counters of a connection of the company, in the
// transaction of ctx (spec 0023). The caller checks who may see them.
func (m *Module) ReceiptSummaryTx(ctx context.Context, connection uuid.UUID) (ReceiptSummary, error) {
	return m.svc.ReceiptSummaryTx(ctx, connection)
}

// UseRedactor sets the rules that hide sensitive data before a receipt is stored (spec 0066).
func (m *Module) UseRedactor(r Redactor) { m.svc.UseRedactor(r) }

// RedactFunc is what the history review of spec 0066 §4.6 passes to hide a batch.
type RedactFunc = app.RedactFunc

// ReviewPage is what one batch of the history review read and changed.
type ReviewPage = app.ReviewPage

// ReviewReceipts hides what the rules find in the next limit receipts after after, in the
// transaction of ctx (spec 0066 §4.6).
func (m *Module) ReviewReceipts(ctx context.Context, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	return m.svc.ReviewReceipts(ctx, after, limit, redact)
}

// ScrubReceipts gives the stored receipts of a provider message a new text and drops their mail
// HTML (spec 0066 §4.5), in the transaction of ctx.
func (m *Module) ScrubReceipts(ctx context.Context, connection uuid.UUID, providerMessageID, text string) error {
	return m.svc.ScrubReceipts(ctx, connection, providerMessageID, text)
}

// RegisterAdapter adds a provider adapter. Call it while the application starts.
func (m *Module) RegisterAdapter(a Adapter) error { return m.svc.RegisterAdapter(a) }

// RegisterPuller adds a provider omni reads from on a schedule (spec 0035).
func (m *Module) RegisterPuller(p Puller) error { return m.svc.RegisterPuller(p) }

// UsePull turns reading on: source reads connections, jobs inserts the pull jobs and
// interval is how often each mailbox is read.
func (m *Module) UsePull(source PullSource, jobs JobInserter, interval time.Duration) {
	m.svc.UsePull(app.PullDeps{Repo: postgres.PullRepo{}, Source: source, Enqueuer: chjobs.Enqueuer{Jobs: jobs}, Interval: interval})
}

// PullPeriodicJob leases due mailboxes every interval (with UsePull).
func PullPeriodicJob(interval time.Duration) *river.PeriodicJob {
	return chjobs.PollPeriodicJob(interval)
}

// Mount registers the public webhook route. It must NOT be behind the session or CSRF
// middlewares: the token and the provider's signature authenticate the request.
func (m *Module) Mount(r chi.Router) { chhttp.Mount(r, m.svc, m.logger) }

// MountAPI registers the diagnostics routes (spec 0017) on the API router, behind the session
// middlewares. Every route needs inboxes.manage.
func (m *Module) MountAPI(r chi.Router) { chhttp.MountAPI(r, m.svc, m.logger) }

// manageAuth is the app.Authorizer over the tenancy module.
type manageAuth struct{}

func (manageAuth) Manage(ctx context.Context) error {
	_, err := tenancy.Authorize(ctx, tenancy.PermInboxesManage) // returns an *httpx.Error as is
	return err
}

// AddWorkers registers the job worker that processes receipts.
func (m *Module) AddWorkers(ws *jobs.Workers) {
	chjobs.AddWorker(ws, m.svc)
	chjobs.AddPurgeWorker(ws, m.svc, m.logger)
	chjobs.AddPullWorkers(ws, m.svc)
}

// PurgeReceipts deletes the finished receipts older than the retention (30 days) of every
// company and returns how many (the daily job calls it).
func (m *Module) PurgeReceipts(ctx context.Context) (int64, error) { return m.svc.PurgeReceipts(ctx) }

// PeriodicJobs are the module's scheduled jobs: the daily retention of finished receipts.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{chjobs.PurgePeriodicJob()} }

// RateLimits are the policies of the module (spec 0010 §7): webhooks per connection.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.PolicyWebhook: {Rate: 3000, Period: time.Minute}}
}
