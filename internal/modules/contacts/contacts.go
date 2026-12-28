// Package contacts is the public API of the contacts module (spec 0007): the customers of a
// company, their identities per channel connection, notes, blocking and history. Other
// modules import only this package.
package contacts

import (
	"log/slog"
	"time"

	"context"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	contactshttp "github.com/Olmedo1996/omni/internal/modules/contacts/adapters/http"
	contactsjobs "github.com/Olmedo1996/omni/internal/modules/contacts/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// ConnectionInfo is the provider and label of a channel connection.
type ConnectionInfo = app.ConnectionInfo

// ConnectionLookup resolves connections for the identities of a contact. The module that
// owns connections is not imported here: bootstrap implements it (plan §6).
type ConnectionLookup = app.ConnectionLookup

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// Types other modules use.
type (
	// Contact is a customer of a company.
	Contact = domain.Contact
	// ResolveInput is a sender seen by message ingestion.
	ResolveInput = app.ResolveInput
	// ResolveResult is the contact of a sender and what happened to it.
	ResolveResult = app.ResolveResult
	// Identity is how a contact is known on a connection.
	Identity = domain.Identity
	// Memory is a fact the AI remembers of a contact (spec 0064).
	Memory = domain.Memory
	// MemoryChange is what the AI changes in a contact's memories after a conversation.
	MemoryChange = domain.MemoryChange
	// MemoryEdit is one of the AI's memories at the version it read.
	MemoryEdit = domain.MemoryEdit
)

// Sources of a memory and how many the AI keeps for a contact.
const (
	MemoryAI     = domain.MemoryAI
	MemoryPerson = domain.MemoryPerson
	MaxMemories  = domain.MaxMemories
)

// Errors other modules can test for.
var (
	// ErrNotFound means the contact does not exist for the company.
	ErrNotFound = domain.ErrNotFound
	// ErrInvalidExternalID means the sender id cannot be stored (1-255 characters, no control characters).
	ErrInvalidExternalID = domain.ErrInvalidExternalID
	// ErrConnectionNotInTenant means the connection is not one of the company.
	ErrConnectionNotInTenant = domain.ErrConnectionNotInTenant
	// ErrConflictUnresolved means a race could not be resolved: retry the message.
	ErrConflictUnresolved = domain.ErrConflictUnresolved
)

// ValidationError lists the invalid fields of a request.
type ValidationError = domain.ValidationError

// Deps are what the module needs.
type Deps struct {
	Pool        *pgxpool.Pool
	Logger      *slog.Logger
	Identity    *identity.Module
	Connections ConnectionLookup
	Limiter     RateLimiter
	Clock       clock.Clock
	// CursorSecret is AUTH_SECRET: list cursors are signed with a key derived from it.
	CursorSecret []byte
}

// Module wires the contacts use cases and adapters.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
	tx     *tx.Runner
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	runner := tx.NewRunner(d.Pool, d.Logger)
	return &Module{logger: d.Logger, tx: runner, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: runner, Repo: postgres.Repo{}, Users: usersAdapter{d.Identity},
		Connections: d.Connections, Limiter: d.Limiter, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger, CursorSecret: d.CursorSecret,
	})}
}

// The methods below are for other modules. They run in the transaction of ctx, are scoped
// to its company and check no permission.

// ResolveByIdentity returns the contact of a sender, creating it when it is new. Message
// ingestion calls it inside its own transaction (tx.WithTenant) and discards the message
// when the result is Blocked. Safe to call concurrently for the same sender.
func (m *Module) ResolveByIdentity(ctx context.Context, in ResolveInput) (ResolveResult, error) {
	return m.svc.ResolveByIdentity(ctx, in)
}

// ReplyIdentity is the identity to answer the contact on a connection (the one it wrote
// from last) with when it last wrote, in the transaction of ctx. ErrNotFound when none.
func (m *Module) ReplyIdentity(ctx context.Context, contactID, connectionID uuid.UUID) (Identity, error) {
	return m.svc.ReplyIdentity(ctx, contactID, connectionID)
}

// IsBlocked reports whether the contact is blocked. A conversation or an agent that wants to
// write to a contact asks it first.
func (m *Module) IsBlocked(ctx context.Context, id uuid.UUID) (bool, error) {
	return m.svc.IsBlocked(ctx, id)
}

// AIMemories are the memories of a contact for the AI, in the transaction of ctx: none for
// a deleted or erased contact (spec 0064).
func (m *Module) AIMemories(ctx context.Context, id uuid.UUID) ([]Memory, error) {
	return m.svc.AIMemories(ctx, id)
}

// ApplyAIMemories stores what the AI learned of a contact, in the transaction of ctx: only
// the AI's own memories change, at the versions it read.
func (m *Module) ApplyAIMemories(ctx context.Context, id uuid.UUID, ch MemoryChange) (int, error) {
	return m.svc.ApplyAIMemories(ctx, id, ch)
}

// Get returns a contact in any state (deleted and erased included).
func (m *Module) Get(ctx context.Context, id uuid.UUID) (Contact, error) {
	return m.svc.GetContact(ctx, id)
}

// SetChannelFields fills name, email and phone that a contact gave through a channel (the
// web widget form). Empty values leave a field as it is; a value another contact holds is
// skipped, never joined. A blocked, deleted or erased contact is returned untouched.
// Invalid values are a *ValidationError.
func (m *Module) SetChannelFields(ctx context.Context, id uuid.UUID, name, email, phone string) (Contact, error) {
	return m.svc.SetChannelFields(ctx, id, name, email, phone)
}

// LinkIdentity gives the contact another identity on a connection. When the identity
// already belongs to a contact, that contact is returned and nothing changes.
func (m *Module) LinkIdentity(ctx context.Context, contactID, connectionID uuid.UUID, externalID string) (Contact, error) {
	return m.svc.LinkIdentity(ctx, contactID, connectionID, externalID)
}

// RateLimits are the rate limit policies of the module (spec 0007 §7): creating contacts
// and writing notes, 60 per minute and person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		app.PolicyCreate: {Rate: 60, Period: time.Minute},
		app.PolicyNote:   {Rate: 60, Period: time.Minute},
		app.PolicyMerge:  {Rate: 20, Period: time.Minute},
		// Spec 0065: listing and dismissing possible duplicates.
		app.PolicyDuplicates: {Rate: 60, Period: time.Minute},
	}
}

// Mount registers the contacts HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(contactshttp.BodyLimit)
		contactshttp.HandlerWithOptions(contactshttp.NewStrictHandlerWithOptions(
			contactshttp.NewServer(m.svc), nil, contactshttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), contactshttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// MergeConversations is what a merge needs from the conversations module (spec 0037);
// bootstrap implements it.
type MergeConversations = app.MergeConversations

// InboxRef is an inbox named in a merge conflict.
type InboxRef = app.InboxRef

// MergeVisitors is what a merge needs from the web widget (spec 0037); bootstrap implements it.
type MergeVisitors = app.MergeVisitors

// UseMergeParts installs the modules whose rows a merge moves (spec 0037). Without it merging
// answers 503. v may be nil.
func (m *Module) UseMergeParts(c MergeConversations, v MergeVisitors) { m.svc.UseMergeParts(c, v) }

// PurgeMergeUndo empties the undo data of merges older than 7 days in every company and
// returns how many it emptied (the daily job calls it).
func (m *Module) PurgeMergeUndo(ctx context.Context) (int64, error) {
	return m.svc.PurgeMergeUndo(ctx, m.tx)
}

// AddWorkers registers the daily purge of merge undo data (spec 0037) and the merges omni
// makes on its own (spec 0065).
func (m *Module) AddWorkers(ws *jobs.Workers) {
	contactsjobs.AddPurgeWorker(ws, m, m.logger)
	contactsjobs.AddAutoMergeWorker(ws, m.svc)
}

// UseJobs installs the queue of the merges omni makes on its own (spec 0065). Without it,
// pairs only wait in the list.
func (m *Module) UseJobs(j contactsjobs.Inserter) {
	m.svc.UseJobs(contactsjobs.AutoMergeEnqueuer{Jobs: j})
}

// Redactor hides sensitive data before a text is stored (spec 0066).
type Redactor = app.Redactor

// UseRedactor sets the rules that hide sensitive data in the contact's memories (spec 0066).
func (m *Module) UseRedactor(r Redactor) { m.svc.UseRedactor(r) }

// ChannelFields are the fields a contact gave through a channel with their source (spec 0065).
type ChannelFields = app.ChannelFields

// The sources of a possible duplicate and who proves a value (spec 0065).
const (
	SourceChannel    = domain.SourceChannel
	SourceAI         = domain.SourceAI
	SourceWidget     = domain.SourceWidget
	ProvedBySite     = domain.ProvedBySite
	ProvedByWhatsApp = domain.ProvedByWhatsApp
)

// SetChannelFieldsFrom fills the fields a contact gave through a channel; a value another
// contact holds is skipped and the two become a possible duplicate.
func (m *Module) SetChannelFieldsFrom(ctx context.Context, id uuid.UUID, cf ChannelFields) (Contact, error) {
	return m.svc.SetChannelFieldsFrom(ctx, id, cf)
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of merge undo data.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{contactsjobs.PurgePeriodicJob()}
}

// UseAttributes installs the check of custom attribute values and the list of the defined ones
// (spec 0038). Bootstrap calls it once the attributes module exists.
func (m *Module) UseAttributes(c customattrs.Checker, t customattrs.Types) { m.svc.UseAttributes(c, t) }

// Webhooks is the outgoing webhooks module (spec 0043): it hears created and changed contacts.
type Webhooks = app.Webhooks

// UseWebhooks connects the outgoing webhooks module; call it before serving.
func (m *Module) UseWebhooks(w Webhooks) { m.svc.UseWebhooks(w) }

// CountAttributeTx counts the rows of the company with a value for a custom attribute, in the
// transaction of ctx (spec 0038).
func (m *Module) CountAttributeTx(ctx context.Context, key string) (int64, error) {
	return m.svc.CountAttributeTx(ctx, key)
}

// CountAttributeOptionsTx counts the rows whose value of a list attribute is one of options.
func (m *Module) CountAttributeOptionsTx(ctx context.Context, key string, options []string) (int64, error) {
	return m.svc.CountAttributeOptionsTx(ctx, key, options)
}

// PurgeAttributeTx removes a deleted attribute from up to limit rows and says how many changed.
func (m *Module) PurgeAttributeTx(ctx context.Context, key string, limit int) (int64, error) {
	return m.svc.PurgeAttributeTx(ctx, key, limit)
}

// Spec 0059: what the campaigns module needs of contacts.

// AudienceContact is a contact as a campaign sends to it.
type AudienceContact = app.AudienceContact

// AudienceCounts are how the contacts of a filter stand for a campaign.
type AudienceCounts = app.AudienceCounts

// The consent values and the sources of a change without a person.
const (
	ConsentUnknown     = app.ConsentUnknown
	ConsentGranted     = app.ConsentGranted
	ConsentRevoked     = app.ConsentRevoked
	ConsentFromKeyword = app.ConsentFromKeyword
	ConsentFromLink    = app.ConsentFromLink
)

// Audience returns up to limit contacts of the filter after the id given, in id order, in the
// transaction of ctx.
func (m *Module) Audience(ctx context.Context, f listfilter.Filter, after uuid.UUID, limit int) ([]AudienceContact, error) {
	return m.svc.Audience(ctx, f, after, limit)
}

// CountAudience counts the contacts of the filter, in the transaction of ctx.
func (m *Module) CountAudience(ctx context.Context, f listfilter.Filter) (AudienceCounts, error) {
	return m.svc.CountAudience(ctx, f)
}

// ContactForCampaign reads one contact right before a campaign sends to it, in the
// transaction of ctx; false when it is gone.
func (m *Module) ContactForCampaign(ctx context.Context, id uuid.UUID) (AudienceContact, bool, error) {
	return m.svc.ContactForCampaign(ctx, id)
}

// SystemConsent changes a contact's consent without a person (a keyword or an unsubscribe
// link), in the transaction of ctx; it reports whether something changed.
func (m *Module) SystemConsent(ctx context.Context, id uuid.UUID, status, source string) (bool, error) {
	return m.svc.SystemConsent(ctx, id, status, source)
}
