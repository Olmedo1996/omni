package app

import (
	"context"
	"log/slog"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
)

// ListMembers returns who belongs to an inbox the person may see (permission
// inboxes.read), with their name, email and company role.
func (s *Service) ListMembers(ctx context.Context, inbox uuid.UUID) ([]MemberView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.visible(ctx, a, inbox); err != nil {
			return err
		}
		var err error
		out, err = s.members(ctx, a.TenantID, inbox)
		return err
	})
	return out, err
}

func (s *Service) members(ctx context.Context, tenant, inbox uuid.UUID) ([]MemberView, error) {
	rows, err := s.d.Repo.ListMembers(ctx, tenant, inbox)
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
		out[i] = MemberView{
			UserID: r.UserID, DisplayName: u.DisplayName, Email: u.Email, Role: roles[r.UserID], JoinedAt: r.JoinedAt,
			AutoAssign: r.AutoAssign,
		}
	}
	return out, nil
}

// AddMembers adds people to an inbox (permission inboxes.manage) and returns the
// members. It is idempotent: people already there are skipped. All or nothing: a person
// who is not a member of the company fails the request with domain.ErrInvalidMember and
// nobody is added. An archived inbox takes no members (domain.ErrArchived).
func (s *Service) AddMembers(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) ([]MemberView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return nil, err
	}
	if err := domain.CheckMemberCount(len(users)); err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// FOR SHARE: a concurrent archive (FOR UPDATE) waits for us, or we wait for it
		// and then see archived_at, so no member joins an archived inbox.
		in, err := s.d.Repo.GetForShare(ctx, a.TenantID, inbox)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		added, err := s.d.Repo.AddMembers(ctx, a.TenantID, inbox, dedupe(users), s.now())
		if err != nil {
			return err
		}
		if added > 0 {
			s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "inboxes event",
				slog.String("event", "inbox.member_added"), slog.String("result", "ok"),
				slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
				slog.String("inbox_id", inbox.String()), slog.Int("count", added))
		}
		out, err = s.members(ctx, a.TenantID, inbox)
		if err != nil || added == 0 {
			return err
		}
		asked := map[uuid.UUID]bool{}
		for _, u := range users {
			asked[u] = true
		}
		for _, m := range out {
			if !asked[m.UserID] {
				continue
			}
			if err := audit.Record(ctx, audit.Event{Action: "inbox.member_added", TargetType: audit.TargetInbox, TargetID: inbox, TargetLabel: in.Name,
				Changes: []audit.Change{{Field: "member", New: m.DisplayName}}}); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// RemoveMember takes a person out of an inbox (permission inboxes.manage). Removing
// someone who is not there is not an error.
func (s *Service) RemoveMember(ctx context.Context, inbox, user uuid.UUID) error {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.GetForShare(ctx, a.TenantID, inbox)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		before, err := s.members(ctx, a.TenantID, inbox)
		if err != nil {
			return err
		}
		removed, err := s.d.Repo.RemoveMember(ctx, a.TenantID, inbox, user)
		if err != nil {
			return err
		}
		if !removed {
			return nil
		}
		name := ""
		for _, m := range before {
			if m.UserID == user {
				name = m.DisplayName
			}
		}
		if err := audit.Record(ctx, audit.Event{Action: "inbox.member_removed", TargetType: audit.TargetInbox, TargetID: inbox, TargetLabel: in.Name,
			Changes: []audit.Change{{Field: "member", Old: name}}}); err != nil {
			return err
		}
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "inboxes event",
			slog.String("event", "inbox.member_removed"), slog.String("result", "ok"),
			slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
			slog.String("inbox_id", inbox.String()), slog.String("target_user_id", user.String()))
		if s.d.Assignment != nil {
			// Spec 0027 (A7): what they owned here goes back to the queue, in this transaction.
			return s.d.Assignment.MemberRemoved(ctx, inbox, user)
		}
		return nil
	})
}

// SetMemberAutoAssign includes or excludes a member from automatic assignment in an inbox
// (permission inboxes.manage, spec 0027) and returns the members. A person who is not a
// member is domain.ErrNotFound.
func (s *Service) SetMemberAutoAssign(ctx context.Context, inbox, user uuid.UUID, on bool) ([]MemberView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		in, err := s.d.Repo.GetForShare(ctx, a.TenantID, inbox)
		if err != nil {
			return err
		}
		if in.Archived() {
			return domain.ErrArchived
		}
		ok, err := s.d.Repo.SetMemberAutoAssign(ctx, a.TenantID, inbox, user, on)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "inboxes event",
			slog.String("event", "inbox.member_auto_assign_changed"), slog.String("result", "ok"),
			slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
			slog.String("inbox_id", inbox.String()), slog.String("target_user_id", user.String()), slog.Bool("auto_assign", on))
		if on && in.AutoAssign && s.d.Assignment != nil {
			if err := s.d.Assignment.AutoAssignEnabled(ctx, inbox); err != nil {
				return err
			}
		}
		out, err = s.members(ctx, a.TenantID, inbox)
		return err
	})
	return out, err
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
