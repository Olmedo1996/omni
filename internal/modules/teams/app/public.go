package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The methods below are for other modules. They run in the transaction of ctx, are scoped
// to its company and check no permission.

// Exists reports whether the team exists in the company.
func (s *Service) Exists(ctx context.Context, team uuid.UUID) (bool, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, ptenancy.ErrNoTenant
	}
	return s.d.Repo.Exists(ctx, t, team)
}

// IsMember reports whether the person belongs to the team.
func (s *Service) IsMember(ctx context.Context, team, user uuid.UUID) (bool, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, ptenancy.ErrNoTenant
	}
	return s.d.Repo.IsMember(ctx, t, team, user)
}

// IDsOf returns the teams the person belongs to.
func (s *Service) IDsOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	return s.d.Repo.TeamIDsOf(ctx, t, user)
}

// AutoAssign reports whether automatic assignment shares the conversations of the team
// among its members, and who they are (spec 0027).
func (s *Service) AutoAssign(ctx context.Context, team uuid.UUID) (bool, []uuid.UUID, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, nil, ptenancy.ErrNoTenant
	}
	return s.d.Repo.AutoAssign(ctx, t, team)
}

// NamesOf returns the names of the teams of the company among ids (spec 0064: the teams the
// AI assistant may hand over to); a team that no longer exists is left out.
func (s *Service) NamesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, ptenancy.ErrNoTenant
	}
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		team, err := s.d.Repo.Get(ctx, t, id)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = team.Name
	}
	return out, nil
}
