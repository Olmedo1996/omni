// Package postgres implements the teams persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/teams/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/teams/app"
	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// PostgreSQL error codes and constraint names this adapter translates.
const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	nameIndex           = "teams_name"
)

// Repo is the teams repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch {
		case pg.Code == uniqueViolation && pg.ConstraintName == nameIndex:
			return v, domain.ErrNameTaken
		// Only adding members can break a foreign key because of what the caller sent.
		case pg.Code == foreignKeyViolation && what == "add members":
			return v, domain.ErrInvalidMember
		}
	}
	return v, fmt.Errorf("teams: %s: %w", what, err)
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, tenant, id uuid.UUID, f domain.Fields, now time.Time) error {
	_, err := run(ctx, "insert team", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Team, error) {
		return q.InsertTeam(ctx, sqlcgen.InsertTeamParams{ID: id, TenantID: tenant, Name: f.Name, Description: f.Description, Now: now})
	})
	return err
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Team, error) {
	r, err := run(ctx, "get team", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetTeamRow, error) {
		return q.GetTeam(ctx, sqlcgen.GetTeamParams{TenantID: tenant, ID: id})
	})
	return domain.Team{
		ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description,
		MemberCount: int(r.MemberCount), CreatedAt: r.CreatedAt, AutoAssign: r.AutoAssign,
	}, err
}

// GetForShare implements app.Repository.
func (Repo) GetForShare(ctx context.Context, tenant, id uuid.UUID) error {
	_, err := run(ctx, "lock team", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Team, error) {
		return q.GetTeamForShare(ctx, sqlcgen.GetTeamForShareParams{TenantID: tenant, ID: id})
	})
	return err
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, tenant, user uuid.UUID) ([]domain.Team, error) {
	rows, err := run(ctx, "list teams", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListTeamsRow, error) {
		return q.ListTeams(ctx, sqlcgen.ListTeamsParams{TenantID: tenant, UserID: user})
	})
	out := make([]domain.Team, len(rows))
	for i, r := range rows {
		out[i] = domain.Team{
			ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description,
			MemberCount: int(r.MemberCount), IsMember: r.IsMember, CreatedAt: r.CreatedAt, AutoAssign: r.AutoAssign,
		}
	}
	return out, err
}

// Update implements app.Repository.
func (Repo) Update(ctx context.Context, tenant, id uuid.UUID, p domain.Patch, now time.Time) error {
	_, err := run(ctx, "update team", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.Team, error) {
		return q.UpdateTeam(ctx, sqlcgen.UpdateTeamParams{TenantID: tenant, ID: id, Name: p.Name, Description: p.Description, AutoAssign: optBool(p.AutoAssign), Now: now})
	})
	return err
}

// Delete implements app.Repository.
func (Repo) Delete(ctx context.Context, tenant, id uuid.UUID) (bool, error) {
	n, err := run(ctx, "delete team", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteTeam(ctx, sqlcgen.DeleteTeamParams{TenantID: tenant, ID: id})
	})
	return n > 0, err
}

// Count implements app.Repository.
func (Repo) Count(ctx context.Context, tenant uuid.UUID) (int, error) {
	n, err := run(ctx, "count teams", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountTeams(ctx, tenant)
	})
	return int(n), err
}

// AddMembers implements app.Repository.
func (Repo) AddMembers(ctx context.Context, tenant, team uuid.UUID, users []uuid.UUID, now time.Time) (int, error) {
	n, err := run(ctx, "add members", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.AddTeamMembers(ctx, sqlcgen.AddTeamMembersParams{TenantID: tenant, TeamID: team, UserIds: users, Now: now})
	})
	return int(n), err
}

// RemoveMember implements app.Repository.
func (Repo) RemoveMember(ctx context.Context, tenant, team, user uuid.UUID) (bool, error) {
	n, err := run(ctx, "remove member", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RemoveTeamMember(ctx, sqlcgen.RemoveTeamMemberParams{TenantID: tenant, TeamID: team, UserID: user})
	})
	return n > 0, err
}

// ListMembers implements app.Repository.
func (Repo) ListMembers(ctx context.Context, tenant, team uuid.UUID) ([]app.MemberRow, error) {
	rows, err := run(ctx, "list members", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListTeamMembersRow, error) {
		return q.ListTeamMembers(ctx, sqlcgen.ListTeamMembersParams{TenantID: tenant, TeamID: team})
	})
	out := make([]app.MemberRow, len(rows))
	for i, r := range rows {
		out[i] = app.MemberRow{UserID: r.UserID, JoinedAt: r.CreatedAt}
	}
	return out, err
}

// IsMember implements app.Repository.
func (Repo) IsMember(ctx context.Context, tenant, team, user uuid.UUID) (bool, error) {
	return run(ctx, "is member", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.IsTeamMember(ctx, sqlcgen.IsTeamMemberParams{TenantID: tenant, TeamID: team, UserID: user})
	})
}

// Exists implements app.Repository.
func (Repo) Exists(ctx context.Context, tenant, team uuid.UUID) (bool, error) {
	return run(ctx, "team exists", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.TeamExists(ctx, sqlcgen.TeamExistsParams{TenantID: tenant, ID: team})
	})
}

// TeamIDsOf implements app.Repository.
func (Repo) TeamIDsOf(ctx context.Context, tenant, user uuid.UUID) ([]uuid.UUID, error) {
	ids, err := run(ctx, "teams of user", func(ctx context.Context, q *sqlcgen.Queries) ([]uuid.UUID, error) {
		return q.TeamIDsOfUser(ctx, sqlcgen.TeamIDsOfUserParams{TenantID: tenant, UserID: user})
	})
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

// AutoAssign implements app.Repository (spec 0027).
func (Repo) AutoAssign(ctx context.Context, tenant, team uuid.UUID) (bool, []uuid.UUID, error) {
	r, err := run(ctx, "team auto assign", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.TeamAutoAssignRow, error) {
		return q.TeamAutoAssign(ctx, sqlcgen.TeamAutoAssignParams{TenantID: tenant, ID: team})
	})
	return r.AutoAssign, r.MemberIds, err
}

func optBool(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}
