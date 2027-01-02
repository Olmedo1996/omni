// Package app holds the use cases of calls (spec 0069): a WhatsApp call rings the agents of
// its inbox, the first who answers talks from the browser, and the call is kept in the
// conversation.
package app

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Actor is the person who asks.
type Actor struct {
	TenantID, UserID uuid.UUID
	// Admin sees every inbox of the company.
	Admin bool
}

// Authorizer reads the person of a request.
type Authorizer interface {
	// Agent is a member who may read conversations.
	Agent(ctx context.Context) (Actor, error)
	// Writer is a member who may write in conversations: they ask the customer and call them.
	Writer(ctx context.Context) (Actor, error)
	// ManageInbox is a member who may change inboxes (inboxes.manage).
	ManageInbox(ctx context.Context) (Actor, error)
}

// TxRunner runs fn in a transaction of the company of ctx, or of none (the sweep lists the
// companies).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// IDs makes new ids.
type IDs interface{ New() uuid.UUID }

// Filter selects a page of the calls list.
type Filter struct {
	// Inboxes nil is every inbox (an administrator).
	Inboxes                    []uuid.UUID
	Inbox, Agent, Conversation *uuid.UUID
	Direction                  string
	Statuses                   []domain.Status
	AfterAt                    *time.Time
	AfterID                    *uuid.UUID
	Limit                      int
}

// Repository is the persistence of calls, in the transaction of ctx.
type Repository interface {
	Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, bool, error)
	// SaveSettings returns false when the version moved.
	SaveSettings(ctx context.Context, s domain.Settings, version int, by uuid.UUID, now time.Time) (domain.Settings, bool, error)
	AcceptingCalls(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error)
	AcceptsCalls(ctx context.Context, user uuid.UUID) (bool, error)
	SetAcceptsCalls(ctx context.Context, user uuid.UUID, accepts bool, now time.Time) error
	// InsertCall returns false, and changes nothing, when the inbox already has the call.
	InsertCall(ctx context.Context, c domain.Call, now time.Time) (domain.Call, bool, error)
	Call(ctx context.Context, id uuid.UUID, lock bool) (domain.Call, error)
	LockByProvider(ctx context.Context, inbox uuid.UUID, providerID string) (domain.Call, error)
	Busy(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error)
	InsertRing(ctx context.Context, call, user uuid.UUID, now time.Time) error
	Rings(ctx context.Context, call uuid.UUID) ([]domain.Ring, error)
	RejectRing(ctx context.Context, call, user uuid.UUID, now time.Time) (bool, error)
	// Answer returns false when the call no longer rings; domain.ErrAgentBusy when the person
	// is in another answered call.
	Answer(ctx context.Context, id, user uuid.UUID, now time.Time) (domain.Call, bool, error)
	// SetAnswer keeps the customer's answer of a call the agent started; false when it no
	// longer rings.
	SetAnswer(ctx context.Context, id uuid.UUID, sdp string) (domain.Call, bool, error)
	// AcceptOutbound starts a call the customer picked up; false when it no longer rings.
	AcceptOutbound(ctx context.Context, id uuid.UUID, now time.Time) (domain.Call, bool, error)
	// SetRecord marks an answered call as recorded (spec 0069 part 3).
	SetRecord(ctx context.Context, id uuid.UUID) (domain.Call, error)
	// AddRecordingPart keeps part n of a call's recording; false when it was already kept.
	AddRecordingPart(ctx context.Context, call uuid.UUID, n int, contentType string, data []byte) (domain.Call, bool, error)
	RecordingPartCount(ctx context.Context, call uuid.UUID) (int, error)
	// RecordingParts are the parts of a call's recording in order.
	RecordingParts(ctx context.Context, call uuid.UUID) ([][]byte, error)
	SetRecordingState(ctx context.Context, call uuid.UUID, state domain.RecordingState) (domain.Call, error)
	DeleteRecordingParts(ctx context.Context, call uuid.UUID) error
	// OpenRecordings are recorded calls that ended before before and were not joined, locked.
	OpenRecordings(ctx context.Context, before time.Time, limit int) ([]domain.Call, error)
	// Permission is the customer's permission to be called from the inbox (none without a row).
	Permission(ctx context.Context, inbox, contact uuid.UUID, lock bool) (domain.Permission, error)
	SavePermission(ctx context.Context, p domain.Permission, now time.Time) (domain.Permission, error)
	// End returns false when the call had already ended.
	End(ctx context.Context, id uuid.UUID, e domain.End) (domain.Call, bool, error)
	Live(ctx context.Context, user uuid.UUID) ([]domain.Call, error)
	List(ctx context.Context, f Filter) ([]domain.Call, error)
	StaleRinging(ctx context.Context, before time.Time, limit int) ([]domain.Call, error)
	InProgress(ctx context.Context, limit int) ([]domain.Call, error)
	// TenantIDs lists every company; it runs without a company (global transaction).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// ConversationInfo is what calls shows of a conversation.
type ConversationInfo struct {
	ID, InboxID, ContactID uuid.UUID
	Number                 int64
	ContactName            string
	AssigneeID             *uuid.UUID
}

// CallLine is a call event in the history of a conversation.
type CallLine struct {
	Conversation, Call uuid.UUID
	Kind               string // EventCallStarted or EventCallEnded
	Fields             []string
	Actor              *uuid.UUID
	At                 time.Time
}

// The conversation events of a call.
const (
	EventCallStarted    = "call_started"
	EventCallEnded      = "call_ended"
	EventCallPermission = "call_permission"
)

// Conversations is what calls needs of the conversations module.
type Conversations interface {
	// FindOrCreate returns the conversation of the contact in the inbox (found, reopened or
	// new), in the transaction of ctx.
	FindOrCreate(ctx context.Context, inbox, contact uuid.UUID) (uuid.UUID, error)
	CallEvent(ctx context.Context, l CallLine) error
	// CanSee reports whether the person of ctx may see the conversation, in the transaction of ctx.
	CanSee(ctx context.Context, conversation uuid.UUID) (bool, error)
	// Claim gives the conversation to the person of ctx when it has no owner; it opens its own
	// transaction.
	Claim(ctx context.Context, conversation uuid.UUID) error
	// SendMissed sends the missed-call message as the system within the reply window, in the
	// transaction of ctx; problem names why it was not sent.
	SendMissed(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error)
	Infos(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ConversationInfo, error)
	// Address is the contact's WhatsApp id on the connection (the one omni answers to);
	// domain.ErrNoAddress when it has none.
	Address(ctx context.Context, contact, connection uuid.UUID) (string, error)
}

// Inbox is what calls needs of an inbox.
type Inbox struct {
	ID, ConnectionID uuid.UUID
	Name, Provider   string
}

// Inboxes is what calls needs of the inboxes module, in the transaction of ctx.
type Inboxes interface {
	Inbox(ctx context.Context, id uuid.UUID) (Inbox, error)
	Members(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error)
	// Visible are the inboxes the person sees (all for an administrator, nil).
	Visible(ctx context.Context, a Actor) ([]uuid.UUID, error)
	Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Presence tells which people have the panel open now, in the transaction of ctx.
type Presence interface {
	Receiving(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error)
	// Seen reports the people as present, as an open panel does.
	Seen(ctx context.Context, users []uuid.UUID) error
}

// Hours reads the business hours of an inbox, in the transaction of ctx.
type Hours interface {
	InboxHours(ctx context.Context, inbox uuid.UUID) (domain.Hours, error)
}

// ProviderSettings is what the provider must know of an inbox's call settings.
type ProviderSettings struct {
	Enabled, CallbackPermission bool
	// Weekly nil turns the call hours off.
	Weekly   []domain.Weekly
	TimeZone string
}

// Provider talks to WhatsApp outside any transaction (it opens its own to read the keys).
type Provider interface {
	Answer(ctx context.Context, tenant, connection uuid.UUID, callID, sdp string) error
	Reject(ctx context.Context, tenant, connection uuid.UUID, callID string) error
	Terminate(ctx context.Context, tenant, connection uuid.UUID, callID string) error
	ApplySettings(ctx context.Context, tenant, connection uuid.UUID, s ProviderSettings) error
	// Call calls the customer with the offer of the agent's browser and returns the provider's
	// id of the call; domain.ErrPermissionNeeded when the customer has not allowed it.
	Call(ctx context.Context, tenant, connection uuid.UUID, to, sdp string) (string, error)
	// AskPermission sends the customer the request to call them, with text as its body.
	AskPermission(ctx context.Context, tenant, connection uuid.UUID, to, text string) error
	// Permission reads the customer's permission at the provider.
	Permission(ctx context.Context, tenant, connection uuid.UUID, to string) (ProviderPermission, error)
}

// ProviderPermission is the customer's permission as the provider says it.
type ProviderPermission struct {
	Status              domain.PermissionStatus // none, temporary or permanent
	ExpiresAt           *time.Time
	CanRequest, CanCall bool
}

// The actions a job takes on a call at the provider.
const (
	ActionReject    = "reject"
	ActionTerminate = "terminate"
)

// Enqueuer queues the module's jobs in the transaction of ctx.
type Enqueuer interface {
	ProviderAction(ctx context.Context, tenant, call uuid.UUID, action string) error
	MissedMessage(ctx context.Context, tenant, call uuid.UUID) error
	// Recording joins the parts of a call's recording (spec 0069 part 3).
	Recording(ctx context.Context, tenant, call uuid.UUID) error
}

// Recordings keeps the audio of a recorded call in its conversation (spec 0069 part 3).
type Recordings interface {
	// MaxBytes is the most a file may weigh; 0 when the company cannot keep files.
	MaxBytes() int64
	// Store keeps the audio as a file the agent uploaded to the conversation, outside any
	// transaction, and returns its id. domain.ErrRecordingTooLarge and domain.ErrRecordingType
	// are final; any other error may go away by itself.
	Store(ctx context.Context, tenant, conversation, agent uuid.UUID, filename string, body io.Reader) (uuid.UUID, error)
	// Note adds the file to the conversation as a note of omni, in the transaction of ctx. A
	// repeat with the same client id adds nothing.
	Note(ctx context.Context, conversation, agent, file uuid.UUID, clientID string) error
	// Transcribe asks the company's AI to transcribe the file, in the transaction of ctx; it
	// does nothing when the AI does not transcribe.
	Transcribe(ctx context.Context, tenant, file uuid.UUID) error
}

// Publisher tells the people's open panels that their calls changed, when the transaction of
// ctx commits.
type Publisher interface {
	CallsChanged(ctx context.Context, tenant uuid.UUID, users []uuid.UUID) error
}

// Audit records who changed the call settings, in the transaction of ctx.
type Audit interface {
	CallSettingsChanged(ctx context.Context, inbox uuid.UUID, changes map[string][2]any) error
}

// Deps are what the service needs.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Conversations Conversations
	Inboxes       Inboxes
	Presence      Presence
	Hours         Hours
	Provider      Provider
	Jobs          Enqueuer
	Publish       Publisher
	Recordings    Recordings // nil records no call
	Audit         Audit      // nil records nothing
	Clock         clock.Clock
	IDs           IDs
	Logger        *slog.Logger
}
