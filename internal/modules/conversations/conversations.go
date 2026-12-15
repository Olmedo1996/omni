// Package conversations is the public API of the conversations module (spec 0011): the
// lifecycle of a conversation (one active per contact and inbox, states, reopening, read
// state and timeline). Other modules import only this package.
package conversations

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	convhttp "github.com/Olmedo1996/omni/internal/modules/conversations/adapters/http"
	cvjobs "github.com/Olmedo1996/omni/internal/modules/conversations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types other modules use.
type (
	// Conversation is the unit of attention.
	Conversation = domain.Conversation
	// Status of a conversation.
	Status = domain.Status
	// Outcome says what FindOrCreate did.
	Outcome = app.Outcome
	// Inboxes is what conversations needs of the inboxes module (bootstrap implements it).
	Inboxes = app.Inboxes
	// Contacts is what conversations needs of the contacts module (bootstrap implements it).
	Contacts = app.Contacts
	// Teams is what conversations needs of the teams module (bootstrap implements it).
	Teams = app.Teams
	// Deliverer sends a message to its provider (bootstrap implements it).
	Deliverer = app.Deliverer
	// Channels is what conversations needs of the providers (spec 0020; bootstrap implements it).
	Channels = app.Channels
	// ChannelCaps are what a channel supports beyond plain text.
	ChannelCaps = app.ChannelCaps
	// TemplateRequest is an approved template an agent wants to send.
	TemplateRequest = domain.TemplateRequest
	// DeliveryRequest is what a provider needs to send one message.
	DeliveryRequest = app.DeliveryRequest
	// TemplateRef is a provider template to send with its variables.
	TemplateRef = app.TemplateRef
	// DeliveryReport is a delivery state a provider reported.
	DeliveryReport = app.DeliveryReport
	// PermanentError is a permanent delivery failure with the provider's code.
	PermanentError = domain.PermanentError
	// Message is an entry of a conversation.
	Message = domain.Message
	// IncomingMessage is a message of a contact accepted by ingestion.
	IncomingMessage = app.IncomingMessage
	// Delivery is the state of an outgoing message at the provider.
	Delivery = domain.Delivery
	// Publisher announces a change in the transaction of ctx.
	Publisher = app.Publisher
	// Notice is what a Publisher announces: ids and positions, never text.
	Notice = app.Notice
	// JobInserter enqueues jobs in the transaction of the context.
	JobInserter = cvjobs.Inserter
	// MacroStep is one action of a macro, already rendered (spec 0024).
	MacroStep = app.Step
	// MacroStepResult is what one step did, or why it cannot be applied.
	MacroStepResult = app.StepResult
	// MacroTarget is what the variables of a macro need from a conversation.
	MacroTarget = app.MacroTarget
	// MacroApplier applies a macro to one conversation for a bulk operation (spec 0026;
	// bootstrap implements it with the replies module).
	MacroApplier = app.MacroApplier
	// MacroOutcome is what applying a macro to one conversation did.
	MacroOutcome = app.MacroOutcome
)

// Errors a MacroApplier returns (spec 0026).
var (
	ErrMacroNotFound      = domain.ErrMacroNotFound
	ErrMacroChanged       = domain.ErrMacroChanged
	ErrMacroNotApplicable = app.ErrMacroNotApplicable
)

// Step kinds of a macro (spec 0024 §5.4).
const (
	StepSendMessage  = app.StepSendMessage
	StepAddNote      = app.StepAddNote
	StepAddTags      = app.StepAddTags
	StepRemoveTags   = app.StepRemoveTags
	StepSetPriority  = app.StepSetPriority
	StepSetTeam      = app.StepSetTeam
	StepAssignMe     = app.StepAssignMe
	StepAssignUser   = app.StepAssignUser
	StepAssignNobody = app.StepAssignNobody
	StepResolve      = app.StepResolve
)

// Delivery states a provider reports.
const (
	DeliverySent      = domain.DeliverySent
	DeliveryDelivered = domain.DeliveryDelivered
	DeliveryRead      = domain.DeliveryRead
	DeliveryFailed    = domain.DeliveryFailed
)

// Errors of delivery.
var (
	// ErrPermanentDelivery wraps the failures a retry cannot fix (the message is marked failed).
	ErrPermanentDelivery = domain.ErrPermanentDelivery
	// ErrDeliveryUnknown: the provider may have taken the message (it becomes unknown).
	ErrDeliveryUnknown = domain.ErrDeliveryUnknown
	// ErrUnknownProviderMessage: a state for a message not stored as sent (yet).
	ErrUnknownProviderMessage = domain.ErrUnknownProviderMessage
	// Errors Channels returns (spec 0020).
	ErrTemplateNotFound      = domain.ErrTemplateNotFound
	ErrTemplateVariables     = domain.ErrTemplateVariables
	ErrCapabilityUnsupported = domain.ErrCapabilityUnsupported
	ErrCredentialsInvalid    = domain.ErrCredentialsInvalid
	ErrProviderUnavailable   = domain.ErrProviderUnavailable
	ErrNotConnected          = domain.ErrNotConnected
)

// Content types of a message.
const (
	ContentText        = domain.ContentText
	ContentUnsupported = domain.ContentUnsupported
	ContentTemplate    = domain.ContentTemplate
)

// Statuses.
const (
	StatusOpen     = domain.StatusOpen
	StatusPending  = domain.StatusPending
	StatusSnoozed  = domain.StatusSnoozed
	StatusResolved = domain.StatusResolved
)

// ErrNotFound means the conversation does not exist or is not visible to the person.
var ErrNotFound = domain.ErrNotFound

// ErrInvalidMessage means the text is empty, too long or has no usable id.
var ErrInvalidMessage = domain.ErrInvalidMessage

// Deps are what the module needs.
type Deps struct {
	Pool      *pgxpool.Pool
	Logger    *slog.Logger
	Inboxes   Inboxes
	Contacts  Contacts
	Teams     Teams // nil in the worker, which never lists nor hands over
	Clock     clock.Clock
	Jobs      JobInserter // nil in processes that never send
	Deliverer Deliverer
	// Publisher announces changes to the realtime gateway; nil disables it.
	Publisher Publisher
	// Channels gives the capabilities and templates of the providers (spec 0020); nil in
	// the worker, which never sends nor shows a conversation.
	Channels Channels
}

// Module wires the conversations use cases and adapters.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Messages: postgres.Messages{}, Bulk: postgres.Bulk{},
		Enqueuer: cvjobs.Enqueuer{Jobs: d.Jobs}, Deliverer: d.Deliverer, Publisher: d.Publisher, Inboxes: d.Inboxes,
		Contacts: d.Contacts, Teams: d.Teams, Channels: d.Channels, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// LockForMacro takes the row lock of a conversation the person of ctx may see and write,
// in the transaction of ctx (tx.WithTenant), and returns what the variables of a macro need.
// It returns ErrNotFound for a conversation the person cannot see.
func (m *Module) LockForMacro(ctx context.Context, id uuid.UUID) (MacroTarget, error) {
	return m.svc.LockForMacro(ctx, id)
}

// ApplyMacroSteps runs the steps of a macro on a conversation in the transaction of ctx,
// with the rules of each operation for the person of ctx (spec 0024 §4). When any result
// has a Problem nothing should be kept: the caller rolls the transaction back.
func (m *Module) ApplyMacroSteps(ctx context.Context, id, macro uuid.UUID, steps []MacroStep) ([]MacroStepResult, error) {
	return m.svc.ApplySteps(ctx, id, macro, steps)
}

// FindOrCreateForIncoming returns the conversation a message of a contact in an inbox
// belongs to, creating or reopening it (ADR-0029). It runs in the transaction of ctx
// (tx.WithTenant), makes no permission check and is safe to call concurrently for the same
// contact: PostgreSQL decides. The message ingestion (spec 0012) calls it.
func (m *Module) FindOrCreateForIncoming(ctx context.Context, inbox, contact uuid.UUID) (Outcome, error) {
	return m.svc.FindOrCreate(ctx, inbox, contact, domain.ActorContact, nil)
}

// RecordIncoming stores a message of a contact in its conversation, creating or reopening
// the conversation (ADR-0029). Idempotent per provider message id. It runs in the
// transaction of ctx and checks no permission (spec 0012). The bool is false for a replay.
func (m *Module) RecordIncoming(ctx context.Context, in IncomingMessage) (Message, bool, error) {
	return m.svc.RecordIncoming(ctx, in)
}

// ApplyDelivery records a delivery state the provider reported for an outgoing message;
// states only move forward. False means it was late, repeated or for an unknown message.
func (m *Module) ApplyDelivery(ctx context.Context, connection uuid.UUID, providerMessageID string, r DeliveryReport) (bool, error) {
	return m.svc.ApplyDelivery(ctx, connection, providerMessageID, r)
}

// AddWorkers registers the worker that delivers outgoing messages and the daily purge of
// bulk operations.
func (m *Module) AddWorkers(ws *jobs.Workers) {
	cvjobs.AddWorker(ws, m.svc)
	cvjobs.AddPurgeBulkWorker(ws, m.svc, m.logger)
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of bulk operations.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{cvjobs.PurgeBulkPeriodicJob()} }

// UseMacros lets bulk operations apply macros (spec 0026). Bootstrap calls it once the
// replies module, which imports this one, exists.
func (m *Module) UseMacros(a MacroApplier) { m.svc.UseMacros(a) }

// PurgeBulk deletes the bulk operations older than 30 days of every company and returns
// how many (the daily job calls it).
func (m *Module) PurgeBulk(ctx context.Context) (int64, error) { return m.svc.PurgeBulk(ctx) }

// Mount registers the HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(convhttp.BodyLimit)
		convhttp.HandlerWithOptions(convhttp.NewStrictHandlerWithOptions(
			convhttp.NewServer(m.svc), nil, convhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), convhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// authAdapter is the app.Auth over the tenancy module.
type authAdapter struct{}

var _ app.Auth = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{
		TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role == tenancy.RoleAdmin,
		Manager: m.Role == tenancy.RoleAdmin || m.Role == tenancy.RoleSupervisor,
	}, nil
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Write(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsWrite)
}
