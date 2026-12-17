// Package app holds the team use cases (spec 0019). It knows no infrastructure:
// persistence, the other modules and transactions are ports implemented in adapters/ and
// wired in module.go.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0019 §4.
const (
	PermRead   Perm = iota // teams.read
	PermManage             // teams.manage
)

// Actor is the person of the request in their active company.
type Actor struct{ TenantID, UserID uuid.UUID }

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// Tenants is what the module needs from tenancy.
type Tenants interface {
	// LockTenantTx takes the company row lock until the transaction ends.
	LockTenantTx(ctx context.Context) error
	// RolesByUsersTx returns the company role of each person that is a member.
	RolesByUsersTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// User is a person as shown in a member list.
type User struct{ DisplayName, Email string }

// Users is what the module needs from identity.
type Users interface {
	UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
}

// MemberRow is a row of team_members.
type MemberRow struct {
	UserID   uuid.UUID
	JoinedAt time.Time
}

// Repository is the persistence of teams and members. Every method runs in the
// transaction of ctx, which belongs to one company.
type Repository interface {
	// Insert returns domain.ErrNameTaken for a name another team has, in any case.
	Insert(ctx context.Context, tenant, id uuid.UUID, f domain.Fields, now time.Time) error
	// Get returns domain.ErrNotFound. GetForShare also takes the row lock.
	Get(ctx context.Context, tenant, id uuid.UUID) (domain.Team, error)
	GetForShare(ctx context.Context, tenant, id uuid.UUID) error
	// List returns every team, by name, with IsMember set for user.
	List(ctx context.Context, tenant, user uuid.UUID) ([]domain.Team, error)
	// Update returns domain.ErrNotFound and domain.ErrNameTaken.
	Update(ctx context.Context, tenant, id uuid.UUID, p domain.Patch, now time.Time) error
	// Delete returns false when there was no such team.
	Delete(ctx context.Context, tenant, id uuid.UUID) (bool, error)
	Count(ctx context.Context, tenant uuid.UUID) (int, error)

	// AddMembers adds the people; the ones already there are skipped. A person who is not
	// a member of the company is domain.ErrInvalidMember and nobody is added.
	AddMembers(ctx context.Context, tenant, team uuid.UUID, users []uuid.UUID, now time.Time) (int, error)
	RemoveMember(ctx context.Context, tenant, team, user uuid.UUID) (bool, error)
	ListMembers(ctx context.Context, tenant, team uuid.UUID) ([]MemberRow, error)
	IsMember(ctx context.Context, tenant, team, user uuid.UUID) (bool, error)
	Exists(ctx context.Context, tenant, team uuid.UUID) (bool, error)
	TeamIDsOf(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error)
	// AutoAssign: whether the team shares its conversations out automatically, and its
	// members (spec 0027). domain.ErrNotFound for a team that does not exist.
	AutoAssign(ctx context.Context, tenant, team uuid.UUID) (bool, []uuid.UUID, error)
}

// Deps are the ports every use case shares.
type Deps struct {
	Auth    Authorizer
	Tx      TxRunner
	Repo    Repository
	Tenants Tenants
	Users   Users
	Clock   clock.Clock
	IDs     id.Generator
	Logger  *slog.Logger
}

// Service holds the team use cases.
type Service struct{ d Deps }

// NewService returns the use cases over d.
func NewService(d Deps) *Service { return &Service{d: d} }

func (s *Service) now() time.Time { return s.d.Clock.Now() }

func (s *Service) log(ctx context.Context, event string, a Actor, team uuid.UUID, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String("event", event), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("team_id", team.String()),
	}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "teams event", all...)
}

// MemberView is a team member with their name, email and company role.
type MemberView struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        string
	JoinedAt    time.Time
}
