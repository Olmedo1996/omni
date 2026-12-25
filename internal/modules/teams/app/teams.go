package app

import (
	"context"
	"log/slog"

	"github.com/Olmedo1996/omni/internal/platform/audit"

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
		if out, err = s.get(ctx, a, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "team.created", TargetType: audit.TargetTeam, TargetID: id, TargetLabel: out.Name,
			Changes: audit.DiffValues(teamView{}, viewOfTeam(out), nil)})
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
		var before domain.Team
		if !p.Empty() {
			var err error
			if before, err = s.d.Repo.Get(ctx, a.TenantID, id); err != nil {
				return err
			}
			if err := s.d.Repo.Update(ctx, a.TenantID, id, p, s.now()); err != nil {
				return err
			}
			s.log(ctx, "team.updated", a, id)
		}
		var err error
		if out, err = s.get(ctx, a, id); err != nil || p.Empty() {
			return err
		}
		if ch := audit.DiffValues(viewOfTeam(before), viewOfTeam(out), nil); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "team.updated", TargetType: audit.TargetTeam, TargetID: id, TargetLabel: out.Name, Changes: ch})
		}
		return nil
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
		cur, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		ok, err := s.d.Repo.Delete(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		s.log(ctx, "team.deleted", a, id)
		return audit.Record(ctx, audit.Event{Action: "team.deleted", TargetType: audit.TargetTeam, TargetID: id, TargetLabel: cur.Name})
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
		before, err := s.members(ctx, a.TenantID, team)
		if err != nil {
			return err
		}
		added, err := s.d.Repo.AddMembers(ctx, a.TenantID, team, dedupe(users), s.now())
		if err != nil {
			return err
		}
		if added > 0 {
			s.log(ctx, "team.member_added", a, team, slog.Int("count", added))
		}
		if out, err = s.members(ctx, a.TenantID, team); err != nil || added == 0 {
			return err
		}
		return s.recordMembers(ctx, a, team, "team.member_added", before, out)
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
		before, err := s.members(ctx, a.TenantID, team)
		if err != nil {
			return err
		}
		removed, err := s.d.Repo.RemoveMember(ctx, a.TenantID, team, user)
		if err != nil || !removed {
			return err
		}
		s.log(ctx, "team.member_removed", a, team, slog.String("target_user_id", user.String()))
		after, err := s.members(ctx, a.TenantID, team)
		if err != nil {
			return err
		}
		return s.recordMembers(ctx, a, team, "team.member_removed", before, after)
	})
}

// teamView is what the audit log keeps of a team (spec 0050).
type teamView struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	AutoAssign  bool   `json:"auto_assign"`
}

func viewOfTeam(t domain.Team) teamView {
	if t.ID == uuid.Nil {
		return teamView{}
	}
	return teamView{Name: t.Name, Description: t.Description, AutoAssign: t.AutoAssign}
}

// recordMembers writes one audit entry per person who joined or left the team.
func (s *Service) recordMembers(ctx context.Context, a Actor, team uuid.UUID, action string, before, after []MemberView) error {
	t, err := s.d.Repo.Get(ctx, a.TenantID, team)
	if err != nil {
		return err
	}
	was, is := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, m := range before {
		was[m.UserID] = true
	}
	for _, m := range after {
		is[m.UserID] = true
	}
	record := func(m MemberView, joined bool) error {
		c := audit.Change{Field: "member", Old: m.DisplayName}
		if joined {
			c = audit.Change{Field: "member", New: m.DisplayName}
		}
		return audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetTeam, TargetID: team, TargetLabel: t.Name, Changes: []audit.Change{c}})
	}
	for _, m := range after {
		if !was[m.UserID] {
			if err := record(m, true); err != nil {
				return err
			}
		}
	}
	for _, m := range before {
		if !is[m.UserID] {
			if err := record(m, false); err != nil {
				return err
			}
		}
	}
	return nil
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
