package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/teams/domain"
)

// List returns every team of the company (permission teams.read).
func (s *Service) List(ctx context.Context) ([]domain.Team, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []domain.Team
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.List(ctx, a.TenantID, a.UserID)
		return err
	})
	return out, err
}

// Get returns a team (permission teams.read).
func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Team, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return domain.Team{}, err
	}
	var out domain.Team
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.get(ctx, a, id)
		return err
	})
	return out, err
}

func (s *Service) get(ctx context.Context, a Actor, id uuid.UUID) (domain.Team, error) {
	t, err := s.d.Repo.Get(ctx, a.TenantID, id)
	if err != nil {
		return domain.Team{}, err
	}
	t.IsMember, err = s.d.Repo.IsMember(ctx, a.TenantID, id, a.UserID)
	return t, err
}

// Create adds a team (permission teams.manage). The company row lock makes the limit of
// domain.MaxTeamsPerTenant exact under concurrency; the unique index decides the name.
func (s *Service) Create(ctx context.Context, name string, description *string) (domain.Team, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return domain.Team{}, err
	}
	f, err := domain.NewFields(name, description)
	if err != nil {
		return domain.Team{}, err
	}
	id := s.d.IDs.New()
	var out domain.Team
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Tenants.LockTenantTx(ctx); err != nil {
			return err
		}
		n, err := s.d.Repo.Count(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if n >= domain.MaxTeamsPerTenant {
			return domain.ErrLimitReached
		}
		if err := s.d.Repo.Insert(ctx, a.TenantID, id, f, s.now()); err != nil {
			return err
		}
		s.log(ctx, "team.created", a, id)
		out, err = s.get(ctx, a, id)
		return err
	})
	return out, err
}

// Update changes the name, the description and/or whether automatic assignment shares its
// conversations among its members (spec 0027) of a team (permission teams.manage).
func (s *Service) Update(ctx context.Context, id uuid.UUID, name, description *string, autoAssign *bool) (domain.Team, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return domain.Team{}, err
	}
	p, err := domain.NewPatch(name, description)
	if err != nil {
		return domain.Team{}, err
	}
	p.AutoAssign = autoAssign
	var out domain.Team
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if !p.Empty() {
			if err := s.d.Repo.Update(ctx, a.TenantID, id, p, s.now()); err != nil {
				return err
			}
			s.log(ctx, "team.updated", a, id)
		}
		var err error
		out, err = s.get(ctx, a, id)
		return err
	})
	return out, err
}

// Delete removes a team (permission teams.manage). Its conversations keep their owner and
// lose the team (foreign key ON DELETE SET NULL).
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Repo.Delete(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		s.log(ctx, "team.deleted", a, id)
		return nil
	})
}

// ListMembers returns who belongs to a team (permission teams.read).
func (s *Service) ListMembers(ctx context.Context, team uuid.UUID) ([]MemberView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Get(ctx, a.TenantID, team); err != nil {
			return err
		}
		var err error
		out, err = s.members(ctx, a.TenantID, team)
		return err
	})
	return out, err
}

func (s *Service) members(ctx context.Context, tenant, team uuid.UUID) ([]MemberView, error) {
	rows, err := s.d.Repo.ListMembers(ctx, tenant, team)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.UserID
	}
	users, err := s.d.Users.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	roles, err := s.d.Tenants.RolesByUsersTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]MemberView, len(rows))
	for i, r := range rows {
		u := users[r.UserID]
		out[i] = MemberView{UserID: r.UserID, DisplayName: u.DisplayName, Email: u.Email, Role: roles[r.UserID], JoinedAt: r.JoinedAt}
	}
	return out, nil
}

// AddMembers adds people to a team (permission teams.manage) and returns the members.
// Idempotent and all or nothing: a person who is not a member of the company fails the
// request with domain.ErrInvalidMember and nobody is added.
func (s *Service) AddMembers(ctx context.Context, team uuid.UUID, users []uuid.UUID) ([]MemberView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return nil, err
	}
	if err := domain.CheckMemberCount(len(users)); err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// FOR SHARE: a concurrent delete waits for us, or we wait for it and find nothing.
		if err := s.d.Repo.GetForShare(ctx, a.TenantID, team); err != nil {
			return err
		}
		added, err := s.d.Repo.AddMembers(ctx, a.TenantID, team, dedupe(users), s.now())
		if err != nil {
			return err
		}
		if added > 0 {
			s.log(ctx, "team.member_added", a, team, slog.Int("count", added))
		}
		out, err = s.members(ctx, a.TenantID, team)
		return err
	})
	return out, err
}

// RemoveMember takes a person out of a team (permission teams.manage). Removing someone
// who is not there is not an error. The conversations they own keep their owner.
func (s *Service) RemoveMember(ctx context.Context, team, user uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Repo.GetForShare(ctx, a.TenantID, team); err != nil {
			return err
		}
		removed, err := s.d.Repo.RemoveMember(ctx, a.TenantID, team, user)
		if err != nil {
			return err
		}
		if removed {
			s.log(ctx, "team.member_removed", a, team, slog.String("target_user_id", user.String()))
		}
		return nil
	})
}

func dedupe(in []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(in))
	out := make([]uuid.UUID, 0, len(in))
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
