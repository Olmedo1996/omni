// Package app holds the use cases of canned replies and macros (spec 0024). It knows no
// infrastructure: persistence, the other modules and transactions are ports implemented in
// adapters/ and wired in module.go and bootstrap.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0024 §3.
const (
	PermRead     Perm = iota // replies.read: use the shared ones and one's own
	PermWriteOwn             // replies.write_own: create, change and delete one's own
	PermManage               // replies.manage: create, change and delete the shared ones
)

// Actor is the person of the request in their active company. Manager says whether they
// may manage the shared replies and macros.
type Actor struct {
	TenantID, UserID uuid.UUID
	Manager          bool
}

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, reason string, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy.
type Tenants interface {
	// LockTenantTx takes the company row lock until the transaction ends.
	LockTenantTx(ctx context.Context) error
}

// References checks, in the transaction of ctx, what the actions of a macro name.
type References interface {
	TeamExists(ctx context.Context, team uuid.UUID) (bool, error)
	IsCompanyMember(ctx context.Context, user uuid.UUID) (bool, error)
}

// Directory gives the values of the variables (spec 0024 §5.3), in the transaction of ctx.
// A missing value is "".
type Directory interface {
	Contact(ctx context.Context, contact uuid.UUID) (name, email, phone string, err error)
	InboxName(ctx context.Context, inbox uuid.UUID) (string, error)
	UserName(ctx context.Context, user uuid.UUID) (string, error)
}

// Target is what the variables of a macro need from the conversation.
type Target struct {
	ID, InboxID, ContactID uuid.UUID
	Number                 int64
}

// StepResult is what one step did, or Problem with the reason it cannot be applied.
type StepResult struct {
	Applied bool
	Problem string
}

// Conversations runs the steps of a macro (the conversations module). Both methods run in
// the transaction of ctx with the rules of the person of ctx.
type Conversations interface {
	// Lock returns ErrNotFound (of this package's domain) for a conversation the person
	// cannot see.
	Lock(ctx context.Context, id uuid.UUID) (Target, error)
	Apply(ctx context.Context, id, macro uuid.UUID, steps []Step) ([]StepResult, error)
}

// Step is one action ready to run: the text rendered and the person resolved.
type Step struct {
	Action          domain.ActionType
	Body            string
	ClientMessageID string
	Tags            []string
	Priority        string
	Team            uuid.UUID // uuid.Nil = out of its team
	AssignTo        domain.AssignTo
	User            uuid.UUID
}

// ListFilter narrows a list of replies.
type ListFilter struct {
	Q     string
	Scope string // all, shared or mine
	Limit int
}

// Application is a stored application of a macro.
type Application struct {
	MacroID, ConversationID, ActorID uuid.UUID
	Result                           []byte
}

// Repository is the persistence of replies, macros and applications. Every method runs in
// the transaction of ctx, which belongs to one company; user is the person of the request
// and a personal row of anybody else is never returned.
type Repository interface {
	InsertReply(ctx context.Context, tenant, id uuid.UUID, owner *uuid.UUID, user uuid.UUID, f domain.ReplyFields, now time.Time) (domain.Reply, error)
	GetReply(ctx context.Context, tenant, id, user uuid.UUID) (domain.Reply, error)
	ListReplies(ctx context.Context, tenant, user uuid.UUID, f ListFilter) ([]domain.Reply, error)
	// UpdateReply returns domain.ErrVersionConflict when the row moved on.
	UpdateReply(ctx context.Context, tenant, id, user uuid.UUID, version int32, f domain.ReplyFields, now time.Time) (domain.Reply, error)
	DeleteReply(ctx context.Context, tenant, id uuid.UUID) error
	CountReplies(ctx context.Context, tenant uuid.UUID, owner *uuid.UUID) (int, error)

	InsertMacro(ctx context.Context, tenant, id uuid.UUID, owner *uuid.UUID, user uuid.UUID, name string, actions []domain.Action, now time.Time) (domain.Macro, error)
	GetMacro(ctx context.Context, tenant, id, user uuid.UUID) (domain.Macro, error)
	ListMacros(ctx context.Context, tenant, user uuid.UUID) ([]domain.Macro, error)
	UpdateMacro(ctx context.Context, tenant, id, user uuid.UUID, version int32, name string, actions []domain.Action, now time.Time) (domain.Macro, error)
	DeleteMacro(ctx context.Context, tenant, id uuid.UUID) error
	CountMacros(ctx context.Context, tenant uuid.UUID, owner *uuid.UUID) (int, error)

	// InsertApplication returns false when the key was already used (the row is kept).
	InsertApplication(ctx context.Context, tenant, id uuid.UUID, key string, a Application, now time.Time) (bool, error)
	GetApplication(ctx context.Context, tenant uuid.UUID, key string) (Application, error)
	PurgeApplications(ctx context.Context, tenant uuid.UUID, before time.Time) (int64, error)
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)

	// GetSignature returns ErrNotFound when the person has none (spec 0080).
	GetSignature(ctx context.Context, tenant, user uuid.UUID) (domain.Signature, error)
	SaveSignature(ctx context.Context, tenant, user uuid.UUID, s domain.Signature, now time.Time) (domain.Signature, error)
	DeleteSignature(ctx context.Context, tenant, user uuid.UUID) error
}

// Deps are the ports every use case shares.
type Deps struct {
	Auth          Authorizer
	Tx            TxRunner
	Repo          Repository
	Tenants       Tenants
	References    References
	Directory     Directory
	Conversations Conversations
	Clock         clock.Clock
	IDs           id.Generator
	Logger        *slog.Logger
}

// Service holds the use cases.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }

// log writes an audit line of a change to a shared reply or macro (never its text).
func (s *Service) log(ctx context.Context, event string, a Actor, id uuid.UUID, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String("event", event), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("id", id.String()),
	}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "replies event", all...)
}
