// Package conversations is the public API of the conversations module (spec 0011): the
// lifecycle of a conversation (one active per contact and inbox, states, reopening, read
// state and timeline). Other modules import only this package.
package conversations

import (
	"context"
	"errors"
	"log/slog"
	"time"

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
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types other modules use.
type (
	// EchoMessage is a message the company's account sent from the provider's app (spec 0051).
	EchoMessage = app.EchoMessage
	// Conversation is the unit of attention.
	Conversation = domain.Conversation
	// Assigner is automatic assignment (spec 0027; bootstrap connects it with UseAssigner).
	Assigner = app.Assigner
	// Notifier is the notifications module (spec 0030; bootstrap connects it with UseNotifier).
	Notifier = app.Notifier
	// NotifyEvent is a change that may notify people.
	NotifyEvent = app.NotifyEvent
	// Load is how many active conversations a person owns, in the company and in an inbox.
	Load = app.Load
	// Waiting is a conversation of the queue as the assignment job sees it.
	Waiting = app.Waiting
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
	// Reactor sends the company's reaction to a provider (spec 0045; bootstrap implements it).
	Reactor = app.Reactor
	// ReactionRequest is a reaction to send.
	ReactionRequest = app.ReactionRequest
	// ChangeRequest is an edit or a deletion of a sent message (spec 0055).
	ChangeRequest = app.ChangeRequest
	// MessageChanger makes an edit or a deletion at the provider (bootstrap implements it).
	MessageChanger = app.MessageChanger
	// ChangeCaps say what a channel allows to change after sending.
	ChangeCaps = domain.ChangeCaps
	// Reaction is one emoji on a message.
	Reaction = domain.Reaction
	// ReactionUnavailableError says why a message cannot take a reaction now.
	ReactionUnavailableError = domain.ReactionUnavailableError
	// Channels is what conversations needs of the providers (spec 0020; bootstrap implements it).
	Channels = app.Channels
	// ChannelCaps are what a channel supports beyond plain text.
	ChannelCaps = app.ChannelCaps
	// Visitors is what conversations needs of the web widget (spec 0028).
	Visitors = app.Visitors
	// VisitorInfo is a web widget visitor as the conversation panel shows it.
	VisitorInfo = app.VisitorInfo
	// Files is what conversations needs of the attachments module (spec 0029).
	Files = app.Files
	// File is a file of a message.
	File = app.File
	// IncomingFile is a file a contact sent, as the provider declares it.
	IncomingFile = app.IncomingFile
	// IncomingFiles is the files of a message that just arrived.
	IncomingFiles = app.IncomingFiles
	// Location is a place a contact shared.
	Location = domain.Location
	// MessageEmail is the mail side of a message of an email inbox (spec 0035).
	MessageEmail = domain.MessageEmail
	// EmailDelivery is what the email channel needs to send a reply.
	EmailDelivery = app.EmailDelivery
	// ParentEmail is the contact's mail a reply answers.
	ParentEmail = app.ParentEmail
	// EmailSender is the From name and language of an email reply.
	EmailSender = app.EmailSender
	// EmailSenders is the optional side of Inboxes that names the sender of a reply.
	EmailSenders = app.EmailSenders
	// TemplateRequest is an approved template an agent wants to send.
	TemplateRequest = domain.TemplateRequest
	// DeliveryRequest is what a provider needs to send one message.
	DeliveryRequest = app.DeliveryRequest
	// CommentDelivery is the comment an answer goes to (spec 0061).
	CommentDelivery = app.CommentDelivery
	// CommentDeliverer is a Deliverer that answers comments.
	CommentDeliverer = app.CommentDeliverer
	// CommentModerator hides or shows comments.
	CommentModerator = app.CommentModerator
	// IdentityLinker is the optional side of Contacts that links a private reply's author.
	IdentityLinker = app.IdentityLinker
	// Comment is the post side of a public comment.
	Comment = domain.Comment
	// OptionsDelivery is the options of a message as a channel with buttons sends them (spec 0062).
	OptionsDelivery = app.OptionsDelivery
	// OptionDelivery is one option of an OptionsDelivery.
	OptionDelivery = app.OptionDelivery
	// OptionsInput is options as written.
	OptionsInput = domain.OptionsInput
	// OptionInput is one option as written.
	OptionInput = domain.OptionInput
	// Options is the validated options of a message.
	Options = domain.Options
	// OptionsValidationError lists what is wrong with options.
	OptionsValidationError = domain.OptionsValidationError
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
	// Redactor hides sensitive data before a text is stored (spec 0066).
	Redactor = app.Redactor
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
	// Transcript is the newest messages of a conversation as the AI reads them (spec 0040).
	Transcript = app.Transcript
	// TranscriptLine is one message of a Transcript.
	TranscriptLine = app.TranscriptLine
	// Automator hears the changes automation rules react to (spec 0031).
	Automator = app.Automator
	// AutomationEvent is one of those changes: ids, never text.
	AutomationEvent = app.AutomationEvent
	// Automation is a rule acting on conversations (WithAutomation).
	Automation = app.Automation
	// Facts is what the conditions of a rule read about a conversation.
	Facts = app.Facts
	// WaitEpisodes is where the open episodes of rules that wait start (spec 0052).
	WaitEpisodes = app.WaitEpisodes
	// SLAReader is the SLA module (spec 0034), which shows the running SLA of conversations.
	SLAReader = app.SLAReader
	// SLASummary is the SLA a conversation runs now.
	SLASummary = app.SLASummary
	// SLATarget is one target of it.
	SLATarget = app.SLATarget
)

// WithAutomation returns a context in which the use cases act as the rule, with the rights
// of an administrator of its company (spec 0031). Only the automations module uses it.
func WithAutomation(ctx context.Context, r Automation) context.Context {
	return app.WithAutomation(ctx, r)
}

// The events automation rules hear (spec 0031 §5.1).
const (
	TriggerConversationCreated  = app.TriggerConversationCreated
	TriggerMessageReceived      = app.TriggerMessageReceived
	TriggerConversationAssigned = app.TriggerConversationAssigned
	TriggerConversationResolved = app.TriggerConversationResolved
	TriggerConversationReopened = app.TriggerConversationReopened
	TriggerSLAMissed            = app.TriggerSLAMissed
	// TriggerMessageStored arms the waits of rules (spec 0052); it is no event of a rule.
	TriggerMessageStored = app.TriggerMessageStored
)

// FormatMarkdown marks a body written in the limited Markdown of the composer (spec 0039).
const FormatMarkdown = domain.FormatMarkdown

// NoticeConversationTyping is the Notice of an agent writing (spec 0028).
const NoticeConversationTyping = app.NoticeConversationTyping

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
	// Rules only (spec 0031).
	StepSnooze     = app.StepSnooze
	StepAutoAssign = app.StepAutoAssign
	StepAIAssist   = app.StepAIAssist
	// Spec 0063.
	StepStartFlow = app.StepStartFlow
	// StepSetAttributes fills attributes of the conversation; only the AI assistant (spec 0064).
	StepSetAttributes = app.StepSetAttributes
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
	ErrUnknownReaction        = domain.ErrUnknownReaction
	ErrInvalidReaction        = domain.ErrInvalidReaction
	// ErrAttachmentNotAvailable: a file given to a message is not a ready upload of the person.
	ErrAttachmentNotAvailable = domain.ErrAttachmentNotAvailable
	// ErrAttachmentNotSupported: the channel cannot send one of the files.
	ErrAttachmentNotSupported = domain.ErrAttachmentNotSupported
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
	ContentDeleted     = domain.ContentDeleted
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

// Errors of a change of status (spec 0028 uses them for the widget).
var (
	ErrVersionConflict   = domain.ErrVersionConflict
	ErrInvalidTransition = domain.ErrInvalidTransition
)

// Directions and kinds of a message.
const (
	DirectionIncoming = domain.DirectionIncoming
	// The actors of a reaction (spec 0045).
	ReactionContact   = domain.ReactionContact
	ReactionBusiness  = domain.ReactionBusiness
	ReactionUser      = domain.ReactionUser
	DirectionOutgoing = domain.DirectionOutgoing
	KindMessage       = domain.KindMessage
	KindNote          = domain.KindNote
)

// ErrInvalidMessage means the text is empty, too long or has no usable id.
var ErrInvalidMessage = domain.ErrInvalidMessage

// ErrInvalidMention means a note mentions someone who cannot see the conversation, too many
// people, or a message that is not a note mentions anyone (spec 0030).
var ErrInvalidMention = domain.ErrInvalidMention

// NotifyMessage is the Kind of a NotifyEvent about a message.
const NotifyMessage = app.NotifyMessage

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
	// Reactor sends the company's reactions to the providers (spec 0045); nil in processes
	// that never send them.
	Reactor Reactor
	// Changer edits and deletes sent messages at the providers (spec 0055); nil in processes
	// that never change them.
	Changer MessageChanger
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Messages: postgres.Messages{}, Bulk: postgres.Bulk{}, Scheduled: postgres.Scheduled{}, Retention: postgres.Retention{}, Auto: postgres.Auto{}, Contact: postgres.Contact{},
		Enqueuer: cvjobs.Enqueuer{Jobs: d.Jobs}, Deliverer: d.Deliverer, Publisher: d.Publisher, Inboxes: d.Inboxes,
		Reactions: postgres.Reactions{}, ReactionJobs: cvjobs.Enqueuer{Jobs: d.Jobs}, Reactor: d.Reactor, Changer: d.Changer,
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

// EchoPrefix starts the metadata omni sends with a message to Meta, "omni:<message id>".
const EchoPrefix = domain.EchoPrefix

// IsOwnEcho reports whether an echo the provider sent is the copy of a message omni sent:
// stored with providerID, or the outgoing message echoOf names ("omni:<id>").
func (m *Module) IsOwnEcho(ctx context.Context, connection uuid.UUID, providerID, echoOf string) (bool, error) {
	return m.svc.IsOwnEcho(ctx, connection, providerID, echoOf)
}

// RecordEcho stores a message the company sent from the provider's own app (spec 0051
// §5.4) in the conversation of the contact, without reopening it or starting anything. It
// runs in the transaction of ctx; the bool is false for a replay.
func (m *Module) RecordEcho(ctx context.Context, in EchoMessage) (Message, bool, error) {
	return m.svc.RecordEcho(ctx, in)
}

// MarkDeleted empties a message of the contact that the provider says was deleted.
func (m *Module) MarkDeleted(ctx context.Context, connection uuid.UUID, providerMessageID string) error {
	return m.svc.MarkDeleted(ctx, connection, providerMessageID)
}

// ApplyIncomingEdit stores the contact's new text of a message (spec 0055), in the
// transaction of ctx; the earlier text is kept.
func (m *Module) ApplyIncomingEdit(ctx context.Context, connection uuid.UUID, providerMessageID, body string, redacted []string) error {
	return m.svc.ApplyIncomingEdit(ctx, connection, providerMessageID, body, redacted)
}

// ApplyDelivery records a delivery state the provider reported for an outgoing message;
// states only move forward. False means it was late, repeated or for an unknown message.
func (m *Module) ApplyDelivery(ctx context.Context, connection uuid.UUID, providerMessageID string, r DeliveryReport) (bool, error) {
	return m.svc.ApplyDelivery(ctx, connection, providerMessageID, r)
}

// ApplyDeliveryUpTo records that the contact received or read everything sent to them on
// the connection up to a time (Messenger, spec 0081). It returns how many messages changed.
func (m *Module) ApplyDeliveryUpTo(ctx context.Context, connection, contact uuid.UUID, state Delivery, upTo time.Time) (int, error) {
	return m.svc.ApplyDeliveryUpTo(ctx, connection, contact, state, upTo)
}

// React puts, changes or removes (emoji "") the reaction of the person of ctx to a message
// (spec 0045) and returns the reactions of the message.
func (m *Module) React(ctx context.Context, conversation, message uuid.UUID, emoji string) ([]Reaction, error) {
	return m.svc.React(ctx, conversation, message, emoji)
}

// ContactReact stores the contact's reaction from a provider (emoji "" removes it), in the
// transaction of ctx; false when the message is unknown or nothing changed.
func (m *Module) ContactReact(ctx context.Context, connection, contact uuid.UUID, providerMessageID, emoji string, at time.Time) (bool, error) {
	return m.svc.ContactReact(ctx, connection, contact, providerMessageID, emoji, at)
}

// VisitorReact stores the reaction of a web widget visitor to a message of the company, in
// the transaction of ctx.
func (m *Module) VisitorReact(ctx context.Context, inbox, contact, conversation, message uuid.UUID, emoji string) error {
	return m.svc.VisitorReact(ctx, inbox, contact, conversation, message, emoji)
}

// ApplyReactionDelivery records a delivery state of the company's reaction; ErrUnknownReaction
// when no reaction has that provider id.
func (m *Module) ApplyReactionDelivery(ctx context.Context, connection uuid.UUID, providerID string, r DeliveryReport) error {
	return m.svc.ApplyReactionDelivery(ctx, connection, providerID, r)
}

// AddWorkers registers the workers that deliver outgoing messages and the company's
// reactions, and the daily purge of bulk operations.
func (m *Module) AddWorkers(ws *jobs.Workers) {
	cvjobs.AddWorker(ws, m.svc)
	cvjobs.AddReactionWorker(ws, m.svc)
	cvjobs.AddPurgeBulkWorker(ws, m.svc, m.logger)
	cvjobs.AddWakeWorker(ws, m.svc, m.logger)
	cvjobs.AddScheduledWorker(ws, m.svc, m.logger)
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of bulk operations and, every
// minute, opening the snoozed conversations whose time came (spec 0031).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{cvjobs.PurgeBulkPeriodicJob(), cvjobs.WakeSnoozedPeriodicJob(), cvjobs.SendScheduledPeriodicJob()}
}

// ActAs makes a context act as a member of a company (spec 0083), for the job that sends
// scheduled messages as their authors.
type ActAs = app.ActAs

// UseActAs connects the tenancy lookup that sends scheduled messages as their authors
// (spec 0083). Bootstrap calls it in the processes that run jobs.
func (m *Module) UseActAs(f ActAs) { m.svc.UseActAs(f) }

// SendDueScheduled sends the scheduled messages whose time came (spec 0083).
func (m *Module) SendDueScheduled(ctx context.Context, limit int) (int, error) {
	return m.svc.SendDueScheduled(ctx, limit)
}

// UseMacros lets bulk operations apply macros (spec 0026). Bootstrap calls it once the
// replies module, which imports this one, exists.
func (m *Module) UseMacros(a MacroApplier) { m.svc.UseMacros(a) }

// UseAssigner connects automatic assignment (spec 0027). Bootstrap calls it once the
// assignments module, which imports this one, exists.
func (m *Module) UseAssigner(a Assigner) { m.svc.UseAssigner(a) }

// UseNotifier connects the notifications module (spec 0030), which imports this one.
func (m *Module) UseNotifier(n Notifier) { m.svc.UseNotifier(n) }

// UseAutomator connects the automations module (spec 0031), which imports this one.
func (m *Module) UseAutomator(a Automator) { m.svc.UseAutomator(a) }

// Webhooks is the outgoing webhooks module (spec 0043): it hears conversation and message events.
type Webhooks = app.Webhooks

// UseWebhooks connects the outgoing webhooks module; call it before serving.
func (m *Module) UseWebhooks(w Webhooks) { m.svc.UseWebhooks(w) }

// UseSLA connects the SLA module (spec 0034), which imports this one.
func (m *Module) UseSLA(r SLAReader) { m.svc.UseSLA(r) }

// FactsOf reads what the conditions of a rule need about a conversation, in the transaction
// of ctx, without checking any permission (spec 0031). message nil takes the last message of
// the contact.
func (m *Module) FactsOf(ctx context.Context, id uuid.UUID, message *uuid.UUID) (Facts, error) {
	return m.svc.FactsOf(ctx, id, message)
}

// WaitEpisodesOf is where the open episodes of rules that wait start (spec 0052), in the
// transaction of ctx.
func (m *Module) WaitEpisodesOf(ctx context.Context, id uuid.UUID) (WaitEpisodes, error) {
	return m.svc.WaitEpisodesOf(ctx, id)
}

// RecentIDs are the latest conversations of the company of ctx, to test a rule.
func (m *Module) RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return m.svc.RecentIDs(ctx, limit)
}

// CompanyTags are the most used tags of the company of ctx, in the transaction of ctx.
func (m *Module) CompanyTags(ctx context.Context, limit int) ([]string, error) {
	return m.svc.CompanyTags(ctx, limit)
}

// LockForAutomation takes the row lock of a conversation in the transaction of ctx.
func (m *Module) LockForAutomation(ctx context.Context, id uuid.UUID) error {
	return m.svc.LockForAutomation(ctx, id)
}

// ApplyAutomation runs the steps of the rule acting in ctx (WithAutomation), in the
// transaction of ctx; a step that cannot be applied is skipped with its reason.
func (m *Module) ApplyAutomation(ctx context.Context, id uuid.UUID, steps []MacroStep) ([]MacroStepResult, error) {
	return m.svc.ApplyAutomation(ctx, id, steps)
}

// ByIDs returns the conversations of ids that exist, in the transaction of ctx (which
// carries the company), without checking any permission (spec 0030).
func (m *Module) ByIDs(ctx context.Context, ids []uuid.UUID) ([]Conversation, error) {
	return m.svc.ByIDs(ctx, ids)
}

// UseVisitors connects the web widget (spec 0028), which shows whether the visitor of a
// conversation is connected. Bootstrap calls it once the webchat module exists.
func (m *Module) UseVisitors(v Visitors) { m.svc.UseVisitors(v) }

// MessageChanged announces, in the transaction of ctx, that a message changed outside this
// module (spec 0029: a file of it was downloaded or failed).
func (m *Module) MessageChanged(ctx context.Context, message uuid.UUID) error {
	return m.svc.MessageChanged(ctx, message)
}

// Access confirms that the signed-in person may read the conversation (or, with write,
// write in it) and returns their company and user; ErrNotFound when they may not see it.
// It reuses the transaction of ctx when there is one of the same company.
func (m *Module) Access(ctx context.Context, conversation uuid.UUID, write bool) (tenant, user uuid.UUID, err error) {
	a, err := m.svc.Access(ctx, conversation, write)
	return a.TenantID, a.UserID, err
}

// Transcript reads the newest messages of a conversation in the transaction of ctx, without
// checking any permission (spec 0040: the AI module checks Access first).
func (m *Module) Transcript(ctx context.Context, id uuid.UUID, limit int) (Transcript, error) {
	return m.svc.Transcript(ctx, id, limit)
}

// UseFiles connects the attachments module (spec 0029): messages then carry files.
func (m *Module) UseFiles(f Files) { m.svc.UseFiles(f) }

// The methods below serve automatic assignment (spec 0027). They run in the transaction of
// ctx, which carries the company, and check no permission.

// Waiting reasons and event kinds of automatic assignment (spec 0027).
const (
	WaitNobodyOnline      = domain.WaitNobodyOnline
	WaitAllAtLimit        = domain.WaitAllAtLimit
	WaitTeamDisabled      = domain.WaitTeamDisabled
	WaitTooOld            = domain.WaitTooOld
	WaitOnlyPreviousOwner = domain.WaitOnlyPreviousOwner
)

// WaitingIDs is the queue of the inbox in the order it is handed out, without the ones idle
// since before activeSince.
func (m *Module) WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error) {
	return m.svc.WaitingIDs(ctx, inbox, activeSince, limit)
}

// MarkTooOld gives the waiting reason too_old to the waiting ones idle since before activeSince.
func (m *Module) MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) error {
	return m.svc.MarkTooOld(ctx, inbox, activeSince)
}

// LockWaiting locks the conversation if it still waits and nobody else holds it.
func (m *Module) LockWaiting(ctx context.Context, id uuid.UUID) (Waiting, bool, error) {
	return m.svc.LockWaiting(ctx, id)
}

// Loads are the active conversations of each person, in the company and in the inbox.
func (m *Module) Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]Load, error) {
	return m.svc.Loads(ctx, inbox, users)
}

// AutoAssign gives a conversation locked with LockWaiting to the person.
func (m *Module) AutoAssign(ctx context.Context, id, user uuid.UUID, active int) error {
	return m.svc.AutoAssign(ctx, id, user, active)
}

// SetWaitingReason records why a waiting conversation was not handed out ("" clears it).
func (m *Module) SetWaitingReason(ctx context.Context, id, inbox uuid.UUID, reason string) error {
	return m.svc.SetWaitingReason(ctx, id, inbox, reason)
}

// WaitingByInbox is how many conversations wait without an owner in each inbox.
func (m *Module) WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error) {
	return m.svc.WaitingByInbox(ctx)
}

// ReturnToQueue puts back in the queue the active conversations a person owns in an inbox
// they lost access to.
func (m *Module) ReturnToQueue(ctx context.Context, inbox, user uuid.UUID) error {
	return m.svc.ReturnToQueue(ctx, inbox, user)
}

// ListWaiting is what waits in the inbox, in the order it is handed out.
func (m *Module) ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]Conversation, error) {
	return m.svc.ListWaiting(ctx, inbox, limit)
}

// LatestForContact returns the newest conversation of the contact in the inbox (spec 0028),
// in the transaction of ctx, or ErrNotFound. The web widget calls it for its visitor.
func (m *Module) LatestForContact(ctx context.Context, inbox, contact uuid.UUID) (Conversation, error) {
	return m.svc.LatestForContact(ctx, inbox, contact)
}

// ContactSees says whether the contact may see the message in the inbox (a message, not a
// note, of one of their conversations there), in the transaction of ctx; ErrNotFound otherwise.
func (m *Module) ContactSees(ctx context.Context, inbox, contact, message uuid.UUID) error {
	return m.svc.ContactSees(ctx, inbox, contact, message)
}

// ContactMessages returns the messages the contact may read (never notes) of their own
// conversation in the inbox, newest first, in the transaction of ctx.
func (m *Module) ContactMessages(ctx context.Context, inbox, contact, conversation uuid.UUID, before, after int64, limit int) ([]Message, bool, error) {
	return m.svc.ContactMessages(ctx, inbox, contact, conversation, before, after, limit)
}

// ContactRead marks the outgoing messages up to seq as read by the contact, in the
// transaction of ctx, and returns how many moved.
func (m *Module) ContactRead(ctx context.Context, inbox, contact, conversation uuid.UUID, seq int64) (int, error) {
	return m.svc.ContactRead(ctx, inbox, contact, conversation, seq)
}

// ContactResolve resolves the conversation for its contact, in the transaction of ctx; false
// when it was already resolved.
func (m *Module) ContactResolve(ctx context.Context, inbox, contact, conversation uuid.UUID, version int32) (Conversation, bool, error) {
	return m.svc.ContactResolve(ctx, inbox, contact, conversation, version)
}

// PurgeBulk deletes the bulk operations older than 30 days of every company and returns
// how many (the daily job calls it).
func (m *Module) PurgeBulk(ctx context.Context) (int64, error) { return m.svc.PurgeBulk(ctx) }

// SLALine is an SLA line of a conversation's history (spec 0034).
type SLALine = app.SLALine

// SLAEvent records an SLA line in the transaction of ctx and announces the conversation; a
// missed target also notifies and lets rules react (spec 0034 §7).
func (m *Module) SLAEvent(ctx context.Context, l SLALine) error { return m.svc.SLAEvent(ctx, l) }

// CSATLine is a survey line of a conversation's history (spec 0042).
type CSATLine = app.CSATLine

// CSATEvent records a survey line in the transaction of ctx and announces the conversation; a
// rating lets rules react.
func (m *Module) CSATEvent(ctx context.Context, l CSATLine) error { return m.svc.CSATEvent(ctx, l) }

// SendSurvey sends the survey of a resolution to the customer, in the transaction of ctx
// (spec 0042): sent false, with a problem, when it cannot go.
func (m *Module) SendSurvey(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	return m.svc.SendSurvey(ctx, conversation, text, clientID)
}

// OrderLine is an order line of a conversation's history (spec 0067).
type OrderLine = app.OrderLine

// The kinds of an order line.
const (
	EventOrderSent      = app.EventOrderSent
	EventOrderPaid      = app.EventOrderPaid
	EventOrderCancelled = app.EventOrderCancelled
	EventOrderExpired   = app.EventOrderExpired
)

// OrderEvent records an order line in the transaction of ctx and announces the conversation.
func (m *Module) OrderEvent(ctx context.Context, l OrderLine) error { return m.svc.OrderEvent(ctx, l) }

// SendOrder sends the message of an order as the person of ctx, in the transaction of ctx
// (spec 0067); problem names what the person can fix, with nothing sent.
func (m *Module) SendOrder(ctx context.Context, conversation uuid.UUID, text, clientID string) (uuid.UUID, string, error) {
	return m.svc.SendOrder(ctx, conversation, text, clientID)
}

// CallLine is a call line of a conversation's history (spec 0069).
type CallLine = app.CallLine

// The kinds of a call line.
const (
	EventCallStarted = app.EventCallStarted
	EventCallEnded   = app.EventCallEnded
)

// CallEvent records a call line in the transaction of ctx and announces the conversation.
func (m *Module) CallEvent(ctx context.Context, l CallLine) error { return m.svc.CallEvent(ctx, l) }

// SendCallRecording adds the recording of a call as a note of omni with the agent's file, in
// the transaction of ctx (spec 0069 part 3).
func (m *Module) SendCallRecording(ctx context.Context, conversation, agent, file uuid.UUID, clientID string) error {
	return m.svc.SendCallRecording(ctx, conversation, agent, file, clientID)
}

// SendMissedCall sends the message of a missed call as omni, in the transaction of ctx (spec
// 0069); problem names why it was not sent.
func (m *Module) SendMissedCall(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	return m.svc.SendMissedCall(ctx, conversation, text, clientID)
}

// ClaimIfFree gives the conversation to the person of ctx when it is open and in the queue,
// in its own transaction (spec 0069: who answers a call takes its conversation); a
// conversation someone owns, or a closed one, is left as it is.
func (m *Module) ClaimIfFree(ctx context.Context, id uuid.UUID) error {
	_, err := m.svc.Claim(ctx, id)
	if errors.Is(err, domain.ErrAlreadyClaimed) || errors.Is(err, domain.ErrInvalidTransition) {
		return nil
	}
	return err
}

// Visible returns the conversation when the person of ctx may see it, in the transaction of ctx.
func (m *Module) Visible(ctx context.Context, conversation uuid.UUID) (Conversation, bool, error) {
	return m.svc.Visible(ctx, conversation)
}

// CanSee reports whether the person of ctx may see the conversation, in the transaction of ctx.
func (m *Module) CanSee(ctx context.Context, conversation uuid.UUID) (bool, error) {
	return m.svc.CanSee(ctx, conversation)
}

// WakeSnoozed opens again the snoozed conversations of every company whose time came, at
// most limit per company, and returns how many it opened. It is what the periodic job runs.
func (m *Module) WakeSnoozed(ctx context.Context, limit int) (int, error) {
	return m.svc.WakeSnoozed(ctx, limit)
}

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
	// A rule acts with the rights of an administrator of its company (spec 0031 §3).
	if r, ok := app.AutomationOf(ctx); ok {
		return app.Actor{TenantID: r.TenantID, Admin: true, Manager: true, Rule: &r}, nil
	}
	// The AI assistant writes as itself in its company's conversations (spec 0048).
	if as, ok := app.AssistantOf(ctx); ok {
		return app.Actor{TenantID: as.TenantID, Admin: true, Assistant: &as}, nil
	}
	m, err := tenancy.Authorize(ctx, p) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{
		TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role == tenancy.RoleAdmin,
		Manager: m.Can(tenancy.PermConversationsReassign), Scope: app.Scope(m.ConversationScope()),
		CanRedact: m.Can(tenancy.PermMessagesRedact),
	}, nil
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Write(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsWrite)
}

// Spec 0037: merging two contacts. These run in the transaction of ctx (the contacts module
// opens it) and check no permission.

// ActiveInboxConflicts are the inboxes where both contacts have an active conversation.
func (m *Module) ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.ActiveInboxConflicts(ctx, a, b)
}

// CountForContact is how many conversations the contact has.
func (m *Module) CountForContact(ctx context.Context, contact uuid.UUID) (int, error) {
	return m.svc.CountForContact(ctx, contact)
}

// MoveContactConversations gives the conversations of from (all when ids is nil, else those
// of ids still on from) to to, and returns their ids.
func (m *Module) MoveContactConversations(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.MoveContactConversations(ctx, from, to, ids)
}

// MoveContactStartedSince gives to to the conversations of from started since in the inboxes.
func (m *Module) MoveContactStartedSince(ctx context.Context, from, to uuid.UUID, inboxes []uuid.UUID, since time.Time) error {
	return m.svc.MoveContactStartedSince(ctx, from, to, inboxes, since)
}

// UseAttributes installs the check of custom attribute values, their types for the filter of
// the list and the rate limit of their changes (spec 0038). Bootstrap calls it once the
// attributes module exists.
func (m *Module) UseAttributes(c customattrs.Checker, t customattrs.Types, l customattrs.Limiter) {
	m.svc.UseAttributes(c, t, l)
}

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

// Spec 0048: the AI assistant that attends conversations.

// Assistant is the AI assistant, connected with UseAssistant.
type Assistant = app.Assistant

// AssistantActor is the assistant writing in a conversation of its company.
type AssistantActor = app.AssistantActor

// AssistantState is what the assistant's reply job reads of a conversation.
type AssistantState = app.AssistantState

// The reasons the assistant hands a conversation over for.
const (
	AssistantNoAnswer     = domain.AssistantNoAnswer
	AssistantAskedHuman   = domain.AssistantAskedHuman
	AssistantReplyLimit   = domain.AssistantReplyLimit
	AssistantUnavailable  = domain.AssistantUnavailable
	AssistantWindowClosed = domain.AssistantWindowClosed
	AssistantNoText       = domain.AssistantNoText
)

// ErrNotAttended says the assistant does not attend the conversation (any more).
var ErrNotAttended = domain.ErrNotAttended

// ErrReplyWindowClosed says the channel takes no free text now (spec 0020).
var ErrReplyWindowClosed = domain.ErrReplyWindowClosed

// ToneReader reads the customer's tone (spec 0058).
type ToneReader = app.ToneReader

// ToneState is what the tone job reads of a conversation.
type ToneState = app.ToneState

// ToneInput is one reading of the tone that the job keeps.
type ToneInput = app.ToneInput

// UseTone connects the tone reader. Bootstrap calls it once both modules exist.
func (m *Module) UseTone(t ToneReader) { m.svc.UseTone(t) }

// MemoryListener hears about resolved conversations (spec 0064, module ai).
type MemoryListener = app.MemoryListener

// UseMemories connects the AI's memory of contacts.
func (m *Module) UseMemories(l MemoryListener) { m.svc.UseMemories(l) }

// ContactOf is the contact of a conversation, in the transaction of ctx (spec 0064).
func (m *Module) ContactOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	return m.svc.ContactOf(ctx, id)
}

// InboxAndContact are the inbox and the contact of a conversation, in the transaction of ctx
// (spec 0064).
func (m *Module) InboxAndContact(ctx context.Context, id uuid.UUID) (inbox, contact uuid.UUID, err error) {
	return m.svc.InboxAndContact(ctx, id)
}

// AssistantAttended reports whether the AI assistant attended the conversation since it was
// last created or reopened, in the transaction of ctx (spec 0064).
func (m *Module) AssistantAttended(ctx context.Context, id uuid.UUID) (bool, error) {
	return m.svc.AssistantAttended(ctx, id)
}

// ToneState reads a conversation for the tone job, in the transaction of ctx.
func (m *Module) ToneState(ctx context.Context, id uuid.UUID) (ToneState, error) {
	return m.svc.ToneState(ctx, id)
}

// SetTone keeps a reading of the tone, in the transaction of ctx (spec 0058).
func (m *Module) SetTone(ctx context.Context, id uuid.UUID, in ToneInput, seq int64, raise bool) error {
	return m.svc.SetTone(ctx, id, in, seq, raise)
}

// UseAssistant connects the AI assistant. Bootstrap calls it once both modules exist.
func (m *Module) UseAssistant(a Assistant) { m.svc.UseAssistant(a) }

// WithAssistant returns a context in which the use cases act as the AI assistant of the
// company (a job of that company).
func WithAssistant(ctx context.Context, a AssistantActor) context.Context {
	return app.WithAssistant(ctx, a)
}

// AssistantState reads a conversation for the assistant, in the transaction of ctx.
func (m *Module) AssistantState(ctx context.Context, id uuid.UUID) (AssistantState, error) {
	return m.svc.AssistantState(ctx, id)
}

// AssistantReply sends the assistant's reply (ctx from WithAssistant) to the contact's
// messages after fromSeq and up to seq; ErrNotAttended when it no longer may.
func (m *Module) AssistantReply(ctx context.Context, id uuid.UUID, fromSeq, seq int64, body, clientID string) error {
	return m.svc.AssistantReply(ctx, id, fromSeq, seq, body, clientID)
}

// AssistantHandoff hands the conversation to the people of the company, with the message
// of the assistant first when set (ctx from WithAssistant).
func (m *Module) AssistantHandoff(ctx context.Context, id uuid.UUID, reason, message, clientID string) error {
	return m.svc.AssistantHandoff(ctx, id, reason, message, clientID)
}

// AssistantRefusal is an action the assistant could not take (spec 0064).
type AssistantRefusal = app.AssistantRefusal

// AssistantActions takes the assistant's steps with its reply (ctx from WithAssistant).
func (m *Module) AssistantActions(ctx context.Context, id uuid.UUID, fromSeq int64, steps []MacroStep, refused []AssistantRefusal) ([]MacroStepResult, error) {
	return m.svc.AssistantActions(ctx, id, fromSeq, steps, refused)
}

// AssistantHandoffTo hands the conversation over with a note for the team and, for reason
// team, the team (ctx from WithAssistant).
func (m *Module) AssistantHandoffTo(ctx context.Context, id uuid.UUID, reason, message, note string, team uuid.UUID, clientID string) error {
	return m.svc.AssistantHandoffTo(ctx, id, reason, message, note, team, clientID)
}

// AssistantResolve resolves the conversation after the assistant's goodbye (ctx from
// WithAssistant).
func (m *Module) AssistantResolve(ctx context.Context, id uuid.UUID, fromSeq, seq int64, message, clientID string) error {
	return m.svc.AssistantResolve(ctx, id, fromSeq, seq, message, clientID)
}

// AssistantOutcome is what came of an external action of the assistant (spec 0064 §4.3).
type AssistantOutcome = app.AssistantOutcome

// AssistantRecord puts what came of the external actions on the timeline (ctx from
// WithAssistant).
func (m *Module) AssistantRecord(ctx context.Context, id uuid.UUID, outcomes []AssistantOutcome) error {
	return m.svc.AssistantRecord(ctx, id, outcomes)
}

// AssistantAsk sends the assistant's question with choices as its reply (ctx from
// WithAssistant); fallback follows the question where the channel shows no choices.
func (m *Module) AssistantAsk(ctx context.Context, id uuid.UUID, fromSeq, seq int64, body string, choices []string, fallback, clientID string) error {
	return m.svc.AssistantAsk(ctx, id, fromSeq, seq, body, choices, fallback, clientID)
}

// CampaignSend is one message of a campaign (spec 0059).
type CampaignSend = app.CampaignSend

// CampaignSent is where a campaign's message went.
type CampaignSent = app.CampaignSent

// CampaignSenderPrefix starts the label of a campaign's messages.
const CampaignSenderPrefix = app.CampaignSenderPrefix

// SendCampaign opens or reuses the contact's conversation in the inbox and sends the template
// of a campaign, in transactions of its own; problem names a failure a retry would not mend.
func (m *Module) SendCampaign(ctx context.Context, in CampaignSend) (CampaignSent, string, error) {
	return m.svc.SendCampaign(ctx, in)
}

// ConsentListener hears the contact's opt-out and opt-in words (spec 0059).
type ConsentListener = app.ConsentListener

// ConsentSender labels the reply to an opt-out or opt-in word.
const ConsentSender = app.ConsentSender

// UseConsent connects the listener of opt-out and opt-in words. Bootstrap calls it once both
// modules exist.
func (m *Module) UseConsent(l ConsentListener) { m.svc.UseConsent(l) }

// CampaignEmail is one mail of an email campaign (spec 0059 PR 2).
type CampaignEmail = app.CampaignEmail

// SendCampaignEmail opens or reuses the contact's conversation in the email inbox and sends the
// campaign's mail with its unsubscribe addresses.
func (m *Module) SendCampaignEmail(ctx context.Context, in CampaignEmail) (CampaignSent, string, error) {
	return m.svc.SendCampaignEmail(ctx, in)
}

// SendConsentReply answers an opt-out or opt-in word, in its own transaction.
func (m *Module) SendConsentReply(ctx context.Context, conversation uuid.UUID, text, clientID string) (bool, string, error) {
	return m.svc.SendConsentReply(ctx, conversation, text, clientID)
}

// NewOptions validates options as a person, a saved reply or a rule writes them (spec 0062).
func NewOptions(in OptionsInput) (Options, error) { return domain.NewOptions(in) }

// ValidateOptionsBody checks the text that goes with options.
func ValidateOptionsBody(body string) error { return domain.ValidateOptionsBody(body) }

// OptionPayload is the data a provider sends back when the contact picks an option.
func OptionPayload(message uuid.UUID, key string) string { return domain.OptionPayload(message, key) }

// Spec 0063: the flows that attend conversations.

// Flows is the flows module, connected with UseFlows.
type Flows = app.Flows

// FlowState is what a run of a flow reads of its conversation.
type FlowState = app.FlowState

// FlowMessage is a message of the contact a flow reads.
type FlowMessage = app.FlowMessage

// FlowHandoffInput is what a Pass to a person block does.
type FlowHandoffInput = app.FlowHandoffInput

// The reasons a flow ends itself for.
const (
	FlowCompleted = domain.FlowCompleted
	FlowNoAnswer  = domain.FlowNoAnswer
	FlowFailed    = domain.FlowFailed
	FlowLoop      = domain.FlowLoop
)

// ErrFlowNotAttended says the run of the flow does not attend the conversation (any more).
var ErrFlowNotAttended = domain.ErrFlowNotAttended

// UseFlows connects the flows module. Bootstrap calls it once both modules exist.
func (m *Module) UseFlows(f Flows) { m.svc.UseFlows(f) }

// UseRedactor sets the rules that hide sensitive data before a text is stored (spec 0066).
func (m *Module) UseRedactor(r Redactor) { m.svc.UseRedactor(r) }

// Receipts is what hiding data by hand needs of the channels module (spec 0066 §4.5).
type Receipts = app.Receipts

// UseReceipts connects the channels module, so a text hidden by hand also leaves its receipts.
func (m *Module) UseReceipts(r Receipts) { m.svc.UseReceipts(r) }

// RedactFunc is what the history review of spec 0066 §4.6 passes to hide a batch.
type RedactFunc = app.RedactFunc

// ReviewPage is what one batch of the history review read and changed.
type ReviewPage = app.ReviewPage

// ReviewMessages hides what the rules find in the next limit messages after after, with their
// earlier texts and mails, in the transaction of ctx (spec 0066 §4.6).
func (m *Module) ReviewMessages(ctx context.Context, after *uuid.UUID, limit int, redact RedactFunc) (ReviewPage, error) {
	return m.svc.ReviewMessages(ctx, after, limit, redact)
}

// FlowState reads the conversation for a run, in the transaction of ctx: whether the run
// still attends it and the contact's messages after afterSeq.
func (m *Module) FlowState(ctx context.Context, id, run uuid.UUID, afterSeq int64) (FlowState, error) {
	return m.svc.FlowState(ctx, id, run, afterSeq)
}

// FlowSteps applies the steps of a block as the flow acting in ctx (WithAutomation).
func (m *Module) FlowSteps(ctx context.Context, id, run uuid.UUID, steps []MacroStep) ([]MacroStepResult, error) {
	return m.svc.FlowSteps(ctx, id, run, steps)
}

// FlowSave stores an answer in a custom attribute of the conversation.
func (m *Module) FlowSave(ctx context.Context, id, run uuid.UUID, key string, value []byte) error {
	return m.svc.FlowSave(ctx, id, run, key, value)
}

// FlowEnd ends the run in its conversation for reason; resolve resolves a completed one.
func (m *Module) FlowEnd(ctx context.Context, id, run uuid.UUID, reason string, resolve bool) error {
	return m.svc.FlowEnd(ctx, id, run, reason, resolve)
}

// FlowHandoff hands the conversation of the run to the people of the company.
func (m *Module) FlowHandoff(ctx context.Context, id, run uuid.UUID, h FlowHandoffInput) error {
	return m.svc.FlowHandoff(ctx, id, run, h)
}

// FlowToAssistant hands the conversation of the run to the AI assistant; ok is false when
// it went to the people because no assistant was ready.
func (m *Module) FlowToAssistant(ctx context.Context, id, run uuid.UUID) (bool, error) {
	return m.svc.FlowToAssistant(ctx, id, run)
}

// AutoResolveDue are the open conversations of the inbox idle since before, oldest first,
// acting as the automatic close of ctx (spec 0082).
func (m *Module) AutoResolveDue(ctx context.Context, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error) {
	return m.svc.AutoResolveDue(ctx, inbox, before, waiting, limit)
}

// AutoResolve resolves an idle conversation as the inbox's automatic close, after sending
// message when there is one (spec 0082). False: it was no longer idle, or needs a person.
func (m *Module) AutoResolve(ctx context.Context, id uuid.UUID, before time.Time, waiting bool, message string) (bool, error) {
	return m.svc.AutoResolve(ctx, id, before, waiting, message)
}

// Spec 0085: the company's retention, run by the privacy module as the system in the company
// of ctx; they check no permission.

// RetentionCounts says how many resolved conversations and files the retention would delete now.
func (m *Module) RetentionCounts(ctx context.Context, convBefore, filesBefore *time.Time, keepTag string) (int64, int64, error) {
	return m.svc.RetentionCounts(ctx, convBefore, filesBefore, keepTag)
}

// PurgeResolved deletes up to limit conversations resolved before before, the oldest first.
func (m *Module) PurgeResolved(ctx context.Context, before time.Time, keepTag string, limit int) (int, error) {
	return m.svc.PurgeResolved(ctx, before, keepTag, limit)
}

// ExpireFiles deletes the files of up to limit messages with files older than before.
func (m *Module) ExpireFiles(ctx context.Context, before time.Time, keepTag string, limit int) (int, error) {
	return m.svc.ExpireFiles(ctx, before, keepTag, limit)
}
