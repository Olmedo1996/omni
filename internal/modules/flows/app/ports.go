// Package app holds the use cases of flows (spec 0063): the flows of a company and their
// versions, Probar, and the runs of conversations through them, which a job moves.
package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
)

// Actor is the person managing flows.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks automations.manage (spec 0063 §3).
type Authorizer interface {
	Manage(ctx context.Context) (Actor, error)
}

// Tx runs fn in a transaction of the company of ctx, or without one for global reads.
type Tx interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Repository keeps flows, versions and runs, in the transaction of ctx.
type Repository interface {
	CreateFlow(ctx context.Context, f domain.Flow) (domain.Flow, error)
	GetFlow(ctx context.Context, id uuid.UUID) (domain.Flow, error)
	LockFlow(ctx context.Context, id uuid.UUID) (domain.Flow, error)
	ListFlows(ctx context.Context, archived bool) ([]domain.Flow, error)
	UpdateFlow(ctx context.Context, id uuid.UUID, name, description string, draft domain.Graph, now time.Time) (domain.Flow, error)
	SetArchived(ctx context.Context, id uuid.UUID, at *time.Time, now time.Time) (domain.Flow, error)
	DeleteFlow(ctx context.Context, id uuid.UUID) error
	CountRuns(ctx context.Context, flow uuid.UUID) (int64, error)
	// Publish adds the next version of the flow, which holds its row lock, and makes it the
	// one that runs.
	Publish(ctx context.Context, v domain.Version, now time.Time) (domain.Version, error)
	GetVersion(ctx context.Context, id uuid.UUID) (domain.Version, error)
	// InsertRun adds an active run; false when the conversation already has one.
	InsertRun(ctx context.Context, r domain.Run) (domain.Run, bool, error)
	LockRun(ctx context.Context, id uuid.UUID) (domain.Run, error)
	// SaveRun stores the run while it is active; false when it ended meanwhile.
	SaveRun(ctx context.Context, r domain.Run) (bool, error)
	EndRun(ctx context.Context, id uuid.UUID, state, reason string, now time.Time) (bool, error)
	Tenants(ctx context.Context) ([]uuid.UUID, error)
	DueRuns(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	PurgeRuns(ctx context.Context, before time.Time, limit int) (int64, error)
}

// State is what a run reads of its conversation.
type State struct {
	Attended        bool
	ContactID       uuid.UUID
	Number          int64
	LastIncomingSeq int64
	Incoming        []Incoming
}

// Incoming is a message of the contact after the run's last read one.
type Incoming struct {
	Seq       int64
	Body      string
	ChosenKey string
}

// Step is one change a block asks of the conversation.
type Step struct {
	Kind            string
	Body            string
	ClientMessageID string
	Tags            []string
	Priority        string
	Team            uuid.UUID
	User            uuid.UUID
	Options         []domain.Option
	ListButton      string
}

// The step kinds the conversations module runs for a flow.
const (
	StepSendMessage = "send_message"
	StepAddTags     = "add_tags"
	StepRemoveTags  = "remove_tags"
	StepSetPriority = "set_priority"
	StepSetTeam     = "set_team"
	StepAssignUser  = "assign_user"
)

// Handoff is what a Pass to a person block asks of the conversation.
type Handoff struct {
	Message, MessageID string
	Note, NoteID       string
	Team               *uuid.UUID
}

// Conversations acts on the conversation of a run as the flow (named by name), in the
// transaction of ctx. ErrLost (conversations.ErrFlowNotAttended) when the run lost it.
type Conversations interface {
	State(ctx context.Context, conversation, run uuid.UUID, afterSeq int64) (State, error)
	// Steps applies the steps and returns the problem of each ("" when applied).
	Steps(ctx context.Context, name string, conversation, run uuid.UUID, steps []Step) ([]string, error)
	SaveAttribute(ctx context.Context, name string, conversation, run uuid.UUID, key string, value json.RawMessage) error
	End(ctx context.Context, name string, conversation, run uuid.UUID, reason string, resolve bool) error
	Handoff(ctx context.Context, name string, conversation, run uuid.UUID, h Handoff) error
	ToAssistant(ctx context.Context, name string, conversation, run uuid.UUID) (bool, error)
	// Lost reports whether err says the run no longer attends the conversation.
	Lost(err error) bool
}

// Contact is what a message's variables read of the contact.
type Contact struct{ Name, Email, Phone string }

// Contacts reads the contact and keeps what it answered, in the transaction of ctx.
type Contacts interface {
	Get(ctx context.Context, id uuid.UUID) (Contact, error)
	// SaveField fills the contact's name, email or phone (field is a domain.SaveContact*).
	SaveField(ctx context.Context, id uuid.UUID, field, value string) error
}

// Conditions are the conditions of rules (module automations).
type Conditions interface {
	Valid(raw json.RawMessage) bool
	Matches(ctx context.Context, conversation uuid.UUID, raw json.RawMessage) (bool, error)
}

// References checks the teams and people a graph names, in the transaction of ctx: one of
// another company is one that does not exist.
type References interface {
	Missing(ctx context.Context, teams, users []uuid.UUID) (bool, error)
}

// Texts fills the variables of canned replies (spec 0024).
type Texts interface {
	Render(text string, c Contact, number int64) string
}

// Enqueuer queues the advance of a run, in the transaction of ctx. mark tells moves apart:
// 0 for the start, the seq of a message, minus the time of a limit that came.
type Enqueuer interface {
	EnqueueAdvance(ctx context.Context, tenant, run uuid.UUID, mark int64) error
}

// Clock is the time.
type Clock interface{ Now() time.Time }

// IDs makes new ids.
type IDs interface{ New() uuid.UUID }

// Deps are what the service needs.
type Deps struct {
	Auth          Authorizer
	Tx            Tx
	Repo          Repository
	Conversations Conversations
	Contacts      Contacts
	Conditions    Conditions
	References    References
	Texts         Texts
	Enqueuer      Enqueuer
	Clock         Clock
	IDs           IDs
	Logger        *slog.Logger
}
