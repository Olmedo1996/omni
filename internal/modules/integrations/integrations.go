// Package integrations is the public API of the integrations module (spec 0008): the
// provider registry and the connections of a company to the channels it uses. It is a
// leaf: it does not know about inboxes. Other modules import only this package.
package integrations

import (
	"context"
	"crypto/rand"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	intjobs "github.com/Olmedo1996/omni/internal/modules/integrations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/integrations/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types and errors other modules (and providers) use. They are aliases, so the same
// type has one name inside the module and another outside it.
type (
	// Provider is what a channel implements.
	Provider = domain.Provider
	// Field describes one value a provider needs.
	Field = domain.Field
	// Kind is where a Field value goes.
	Kind = domain.Kind
	// Account is a provider account after normalisation.
	Account = domain.Account
	// Connection is an account connected for a company; it carries no secret.
	Connection = domain.Connection
	// Status is the state of a Connection.
	Status = domain.Status
	// ValidationError lists invalid provider fields.
	ValidationError = domain.ValidationError
	// FieldError is one invalid field.
	FieldError = domain.FieldError
	// AccountInUseError says who holds an account that is already connected.
	AccountInUseError = domain.AccountInUseError
	// RejectedError is a rejection with a code (see domain.RejectedError).
	RejectedError = domain.RejectedError
	// Describer is the optional provider interface that describes an account.
	Describer = domain.Describer
	// Capable is a provider with capabilities.
	Capable = domain.Capable
	// Details is a connection with its configuration and webhook URL (administrators).
	Details = domain.Details
	// ProviderInfo is a provider as the API lists it.
	ProviderInfo = app.Info
	// Prepared is an account whose fields were validated; Verify and ConnectTx take it.
	Prepared = app.Prepared
	// Capabilities are what a channel supports (spec 0020).
	Capabilities = domain.Capabilities
	// Sending is an active connection with its decrypted credentials (spec 0020).
	Sending = app.Sending
	// CredentialsState is whether the provider accepted the credentials when last used.
	CredentialsState = domain.CredentialsState
	// Template is a message template approved at the provider (spec 0020).
	Template = domain.Template
	// TemplatePage is one page of the templates of a connection.
	TemplatePage = domain.TemplatePage
	// TemplateSource is a provider that sends approved templates.
	TemplateSource = domain.TemplateSource
	// Cache keeps provider answers for a short time.
	Cache = app.Cache
	// WebhookRegistrar is a provider whose webhook omni registers itself (spec 0021).
	WebhookRegistrar = domain.WebhookRegistrar
	// WebhookRegistration is the result of the last registration of a webhook.
	WebhookRegistration = domain.WebhookRegistration
	// WebhookState is the state of a WebhookRegistration.
	WebhookState = domain.WebhookState
	// HealthState is the health of a connection (spec 0023).
	HealthState = domain.HealthState
	// HealthReason is one active reason of a health state and since when.
	HealthReason = domain.Reason
	// HealthView is the stored health of a connection with its receipt counters.
	HealthView = app.HealthView
	// HealthSignals reads what an evaluation needs of inboxes and channels (bootstrap).
	HealthSignals = app.HealthSignals
	// HealthSignalValues are the values HealthSignals returns.
	HealthSignalValues = app.Signals
	// ReceiptSignals are the receipt counters an evaluation uses.
	ReceiptSignals = domain.ReceiptSignals
	// HealthAlerts announces a change of health in the transaction of ctx (bootstrap).
	HealthAlerts = app.HealthAlerts
	// HealthAlert is a change of health to announce.
	HealthAlert = app.Alert
	// HealthEmail is which email a change sends to the administrators.
	HealthEmail = domain.HealthEmail
	// CheckTooSoonError is a "check now" asked less than a minute after the previous one.
	CheckTooSoonError = app.CheckTooSoonError
	// Rotated is the result of a rotation of the webhook token.
	Rotated = app.Rotated
	// JobInserter enqueues jobs in the transaction of the context (*jobs.Client).
	JobInserter = intjobs.Inserter
	// HealthReport is what a provider says of an account when checked (spec 0023).
	HealthReport = domain.HealthReport
	// HealthChecker is implemented by a provider that can tell how an account is doing.
	HealthChecker = domain.HealthChecker
	// RetryAfterError is a provider that asked to wait.
	RetryAfterError = domain.RetryAfterError
)

// Health states and emails (spec 0023).
const (
	HealthUnknown        = domain.HealthUnknown
	HealthOK             = domain.HealthOK
	HealthWarning        = domain.HealthWarning
	HealthProblem        = domain.HealthProblem
	HealthEmailNone      = domain.HealthEmailNone
	HealthEmailProblem   = domain.HealthEmailProblem
	HealthEmailRecovered = domain.HealthEmailRecovered
)

// Constants and errors, re-exported.
const (
	KindConfig         = domain.KindConfig
	KindSecret         = domain.KindSecret
	StatusActive       = domain.StatusActive
	StatusDisconnected = domain.StatusDisconnected
	CredentialsOK      = domain.CredentialsOK
	CredentialsInvalid = domain.CredentialsInvalid

	WebhookPending             = domain.WebhookPending
	WebhookRegistered          = domain.WebhookRegistered
	WebhookFailed              = domain.WebhookFailed
	WebhookURLRejected         = domain.WebhookURLRejected
	WebhookCredentialsRejected = domain.WebhookCredentialsRejected
	WebhookUnavailable         = domain.WebhookUnavailable
)

// Errors of the provider contract and the registry, re-exported.
var (
	ErrRejected           = domain.ErrRejected
	ErrUnavailable        = domain.ErrUnavailable
	ErrAccountInUse       = domain.ErrAccountInUse
	ErrNotFound           = domain.ErrNotFound
	ErrDuplicateProvider  = domain.ErrDuplicateProvider
	ErrRegistryFrozen     = domain.ErrRegistryFrozen
	ErrUnknownProvider    = domain.ErrUnknownProvider
	ErrExternalIDMismatch = domain.ErrExternalIDMismatch
	ErrNotDisconnected    = domain.ErrNotDisconnected
	ErrNotActive          = domain.ErrNotActive
	ErrTemplateNotFound   = domain.ErrTemplateNotFound
	ErrUnsupported        = domain.ErrUnsupported
	ErrCredentialsInvalid = domain.ErrCredentialsInvalid
	ErrCheckTooSoon       = domain.ErrCheckTooSoon
	ErrStaleConnection    = domain.ErrStaleConnection
)

// Limits of templates, re-exported.
const (
	MaxTemplateValueLen  = domain.MaxTemplateValueLen
	MaxTemplateVariables = domain.MaxTemplateVariables
)

// BodyVariables returns the variables of a template body in order of first use.
func BodyVariables(body string, named bool) []string { return domain.BodyVariables(body, named) }

// Deps are what the module needs. A zero Deps is enough to register providers (tests).
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Keyring *credcrypt.Keyring
	Clock   clock.Clock
	// PublicURL is APP_PUBLIC_URL: the base of the webhook URLs.
	PublicURL string
	// Cache keeps provider answers, such as templates, for a short time; nil: no cache.
	Cache Cache
	// Jobs enqueues the health checks (spec 0023); nil turns the health checks off.
	Jobs JobInserter
}

// Module is the integrations module.
type Module struct {
	registry *app.Registry
	svc      *app.Service
	logger   *slog.Logger
	jobs     JobInserter
}

// New wires the module. The provider registry starts empty.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	reg := app.NewRegistry()
	return &Module{registry: reg, logger: d.Logger, jobs: d.Jobs, svc: app.NewService(app.Deps{
		Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Registry: reg, Keyring: d.Keyring,
		Clock: d.Clock, IDs: id.Random{}, Random: rand.Reader, Logger: d.Logger,
		PublicURL: strings.TrimRight(d.PublicURL, "/"), Cache: d.Cache, Health: postgres.HealthRepo{},
	})}
}

// UseHealth turns the health checks on (spec 0023) with the ports bootstrap adapts from
// inboxes, channels, realtime and tenancy. Without Deps.Jobs it does nothing. Call it
// while the application starts.
func (m *Module) UseHealth(signals HealthSignals, alerts HealthAlerts) {
	if m.jobs == nil {
		return
	}
	m.svc.UseHealth(app.HealthDeps{Signals: signals, Alerts: alerts, Jobs: intjobs.Enqueuer{Jobs: m.jobs}})
}

// AddWorkers registers the workers of the health checks and the re-encryption.
func (m *Module) AddWorkers(ws *jobs.Workers) { intjobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the hourly scheduler of health checks and the daily re-encryption.
func PeriodicJobs() []*river.PeriodicJob { return intjobs.PeriodicJobs() }

// Health returns the stored health of a connection of the company in the transaction of
// ctx (HealthUnknown before the first evaluation). The caller checks the permission.
func (m *Module) Health(ctx context.Context, id uuid.UUID) (HealthView, error) {
	return m.svc.Health(ctx, id)
}

// HealthStates returns the health of each connection of ids that has one, in the
// transaction of ctx.
func (m *Module) HealthStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]HealthState, error) {
	return m.svc.HealthStates(ctx, ids)
}

// RequestCheckTx makes the next check of an active connection ask the provider and enqueues
// it, in the transaction of ctx. At most once a minute: *CheckTooSoonError.
func (m *Module) RequestCheckTx(ctx context.Context, id uuid.UUID) error {
	return m.svc.RequestCheckTx(ctx, id)
}

// RotateWebhookTokenTx gives an active connection a new webhook token, in the transaction
// of ctx; the previous one keeps working for a day. A provider whose webhook omni
// registers must be registered again after the commit (RegisterWebhook). Errors:
// ErrNotFound, ErrNotActive, ErrStaleConnection.
func (m *Module) RotateWebhookTokenTx(ctx context.Context, id uuid.UUID) (Rotated, error) {
	return m.svc.RotateWebhookTokenTx(ctx, id)
}

// PreviousTokenUntil returns until when the previous webhook token of a connection keeps
// working (nil: none), in the transaction of ctx.
func (m *Module) PreviousTokenUntil(ctx context.Context, id uuid.UUID) (*time.Time, error) {
	return m.svc.PreviousTokenUntil(ctx, id)
}

// CheckConnection runs the health check of one connection now (the job's work; tests).
func (m *Module) CheckConnection(ctx context.Context, tenant, id uuid.UUID) error {
	return m.svc.CheckConnection(ctx, tenant, id)
}

// Reencrypt seals again with the active key every connection sealed with an old one.
func (m *Module) Reencrypt(ctx context.Context) (int, error) { return m.svc.Reencrypt(ctx) }

// Register adds a provider. Call it while the application starts, before Freeze.
func (m *Module) Register(p Provider) error { return m.registry.Register(p) }

// Freeze closes provider registration.
func (m *Module) Freeze() { m.registry.Freeze() }

// Capabilities returns what the provider with key supports (none when unknown).
func (m *Module) Capabilities(provider string) Capabilities { return m.registry.Capabilities(provider) }

// Providers lists the registered providers, sorted by key.
func (m *Module) Providers() []ProviderInfo { return m.registry.List() }

// Prepare validates what a person typed for provider and checks, in a short read of its
// own, that the company has not connected the account yet. No network.
func (m *Module) Prepare(ctx context.Context, provider string, config, credentials map[string]string) (Prepared, error) {
	return m.svc.Prepare(ctx, provider, config, credentials)
}

// Verify asks the provider whether the credentials work and returns p with what the
// provider described of the account (if any) in its config. ctx must have no transaction.
func (m *Module) Verify(ctx context.Context, p Prepared) (Prepared, error) {
	return m.svc.Verify(ctx, p)
}

// ConnectTx stores the account as an active connection in the transaction of ctx. A taken
// account is an *AccountInUseError.
func (m *Module) ConnectTx(ctx context.Context, p Prepared, createdBy uuid.UUID) (Connection, error) {
	return m.svc.ConnectTx(ctx, p, createdBy)
}

// Get returns a connection of the company in the transaction of ctx, without secrets.
func (m *Module) Get(ctx context.Context, id uuid.UUID) (Connection, error) {
	return m.svc.Get(ctx, id)
}

// Record counts a change of a connection that the caller saw fail or succeed
// (action: created|reconnected|credentials_replaced|disconnected|archived; result:
// ok|conflict|rejected|unavailable).
func (m *Module) Record(ctx context.Context, provider, action, result string) {
	m.svc.Record(ctx, provider, action, result)
}

// DisconnectTx disconnects a connection and erases its secrets, in the transaction of ctx.
// It is idempotent.
func (m *Module) DisconnectTx(ctx context.Context, id uuid.UUID) error {
	return m.svc.DisconnectTx(ctx, id)
}

// ReconnectTx reactivates a disconnected connection with new credentials of the same
// account, in the transaction of ctx. A taken account is an *AccountInUseError and the
// caller must roll back.
func (m *Module) ReconnectTx(ctx context.Context, id uuid.UUID, p Prepared) (Connection, error) {
	return m.svc.ReconnectTx(ctx, id, p)
}

// Details returns the connection with its configuration and webhook URL. The caller
// checks that the person is an administrator.
func (m *Module) Details(ctx context.Context, id uuid.UUID) (Details, error) {
	return m.svc.Details(ctx, id)
}

// ResolveWebhook finds the active connection of a webhook token. It opens its own
// transaction for the company inside the token; ctx must have none.
func (m *Module) ResolveWebhook(ctx context.Context, token string) (Connection, error) {
	return m.svc.ResolveWebhook(ctx, token)
}

// ResolveWebhookSecrets is ResolveWebhook plus the decrypted credentials, for the
// receiver of a webhook that must verify a signature. ctx must have no transaction. The
// caller must not log or store the credentials.
func (m *Module) ResolveWebhookSecrets(ctx context.Context, token string) (Connection, map[string]string, error) {
	return m.svc.ResolveWebhookSecrets(ctx, token)
}

// List returns the connections of ids, with their configuration, keyed by id. The caller
// decides who may see the configuration.
func (m *Module) List(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Connection, error) {
	return m.svc.List(ctx, ids)
}

// SendingCredentials returns an active connection with its decrypted credentials, for an
// outbound adapter. It opens its own transaction; ctx must have none. The caller must not
// log or store the credentials.
func (m *Module) SendingCredentials(ctx context.Context, id uuid.UUID) (Sending, error) {
	return m.svc.SendingCredentials(ctx, id)
}

// MarkCredentialsInvalid records that the provider rejected the credentials of version.
// It reports whether this call changed the state. ctx must have no transaction.
func (m *Module) MarkCredentialsInvalid(ctx context.Context, id uuid.UUID, version int32) (bool, error) {
	return m.svc.MarkCredentialsInvalid(ctx, id, version)
}

// RenewCredentials stores renewed OAuth tokens of the same grant (spec 0044 §6); see
// app.Service.RenewCredentials.
func (m *Module) RenewCredentials(ctx context.Context, id uuid.UUID, keep func(stored map[string]string) bool, next map[string]string) (map[string]string, error) {
	return m.svc.RenewCredentials(ctx, id, keep, next)
}

// ReplaceCredentialsTx stores new verified credentials of the same account for an active
// connection, in the transaction of ctx. The webhook token does not change.
func (m *Module) ReplaceCredentialsTx(ctx context.Context, id uuid.UUID, p Prepared) (Connection, error) {
	return m.svc.ReplaceCredentialsTx(ctx, id, p)
}

// PrepareReplacement validates new credentials for an active connection against the
// account it already has, with no network. Verify it, then call ReplaceCredentialsTx.
func (m *Module) PrepareReplacement(ctx context.Context, id uuid.UUID, credentials map[string]string) (Prepared, error) {
	return m.svc.PrepareReplacement(ctx, id, credentials)
}

// Templates returns one page of the approved templates of an active connection (spec
// 0020), from a short cache when there is one. ctx must have no transaction. Errors:
// ErrNotFound, ErrUnsupported, ErrCredentialsInvalid, ErrUnavailable, *ValidationError.
func (m *Module) Templates(ctx context.Context, id uuid.UUID, cursor string) (TemplatePage, error) {
	return m.svc.Templates(ctx, id, cursor)
}

// Template returns the approved template with that name and language; as Templates, plus
// ErrTemplateNotFound.
func (m *Module) Template(ctx context.Context, id uuid.UUID, name, language string) (Template, error) {
	return m.svc.Template(ctx, id, name, language)
}

// RegisterWebhook registers the webhook of an active connection at its provider and
// records the result (spec 0021). ctx must have no transaction. A refusal of the provider
// is the returned registration, not an error. Errors: ErrNotFound, ErrNotActive,
// ErrUnsupported (the provider does not register webhooks).
func (m *Module) RegisterWebhook(ctx context.Context, id uuid.UUID) (WebhookRegistration, error) {
	return m.svc.RegisterWebhook(ctx, id)
}
