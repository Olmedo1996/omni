package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// RoleTarget is where the members of a deleted custom role go: a fixed role, or another
// custom role when Custom is set (spec 0056 §4).
type RoleTarget struct {
	Role   domain.Role
	Custom *uuid.UUID
}

// ListCustomRoles returns the company's custom roles (permission members.read: everybody
// sees the name of each member's role).
func (s *Service) ListCustomRoles(ctx context.Context) ([]CustomRole, error) {
	m, err := Authorize(ctx, domain.PermMembersRead)
	if err != nil {
		return nil, err
	}
	var out []CustomRole
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.CustomRoles.List(ctx, m.TenantID)
		return err
	})
	return out, err
}

// CreateCustomRole makes a role (permission members.manage). The company row is locked, so
// two at once cannot pass the limit of domain.MaxCustomRoles.
func (s *Service) CreateCustomRole(ctx context.Context, r domain.CustomRole) (CustomRole, error) {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return CustomRole{}, err
	}
	if r, err = domain.NormalizeCustomRole(r); err != nil {
		return CustomRole{}, err
	}
	var out CustomRole
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		n, err := s.d.CustomRoles.Count(ctx, m.TenantID)
		if err != nil {
			return err
		}
		if n >= domain.MaxCustomRoles {
			return domain.ErrRoleLimit
		}
		out, err = s.d.CustomRoles.Insert(ctx, CustomRole{ID: s.d.IDs.New(), TenantID: m.TenantID, CustomRole: r}, s.now())
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "role.created", TargetType: audit.TargetRole, TargetID: out.ID, TargetLabel: out.Name,
			Changes: roleChanges(domain.CustomRole{}, out.CustomRole)})
	})
	return out, err
}

// UpdateCustomRole changes a role at the version the person read (permission
// members.manage). Its members act with the new permissions from their next request.
func (s *Service) UpdateCustomRole(ctx context.Context, id uuid.UUID, version int32, r domain.CustomRole) (CustomRole, error) {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return CustomRole{}, err
	}
	if r, err = domain.NormalizeCustomRole(r); err != nil {
		return CustomRole{}, err
	}
	var out CustomRole
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		old, err := s.d.CustomRoles.Get(ctx, m.TenantID, id)
		if err != nil {
			return err
		}
		if old.Version != version {
			return domain.ErrVersionConflict
		}
		out, err = s.d.CustomRoles.Update(ctx, CustomRole{ID: id, TenantID: m.TenantID, CustomRole: r, Members: old.Members}, version, s.now())
		if err != nil {
			return err
		}
		if ch := roleChanges(old.CustomRole, out.CustomRole); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "role.updated", TargetType: audit.TargetRole, TargetID: id, TargetLabel: out.Name, Changes: ch})
		}
		return nil
	})
	return out, err
}

// DeleteCustomRole deletes a role at the version read (permission members.manage); its
// members first go to target, all in one transaction with the role locked.
func (s *Service) DeleteCustomRole(ctx context.Context, id uuid.UUID, version int32, target RoleTarget) error {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return err
	}
	if target.Custom == nil {
		if target.Role == "" {
			target.Role = domain.RoleAgent
		}
		if _, err := domain.ParseRole(string(target.Role)); err != nil {
			return domain.FieldErr("move_to", domain.CodeInvalidRole)
		}
	} else if *target.Custom == id {
		return domain.FieldErr("move_to", domain.CodeInvalidRole)
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		role, err := s.d.CustomRoles.Lock(ctx, m.TenantID, id)
		if err != nil {
			return err
		}
		if role.Version != version {
			return domain.ErrVersionConflict
		}
		to := target.Role
		if target.Custom != nil {
			if _, err := s.d.CustomRoles.Get(ctx, m.TenantID, *target.Custom); errors.Is(err, domain.ErrNotFound) {
				return domain.FieldErr("move_to", domain.CodeInvalidRole)
			} else if err != nil {
				return err
			}
			to = domain.RoleAgent
		}
		moved, err := s.d.Memberships.MoveRoleMembers(ctx, m.TenantID, id, to, target.Custom, s.now())
		if err != nil {
			return err
		}
		if err := s.d.CustomRoles.Delete(ctx, m.TenantID, id); err != nil {
			return err
		}
		ev := audit.Event{Action: "role.deleted", TargetType: audit.TargetRole, TargetID: id, TargetLabel: role.Name}
		if moved > 0 {
			dest := string(to)
			if target.Custom != nil {
				dest = target.Custom.String()
			}
			ev.Changes = []audit.Change{{Field: "members_moved_to", Old: "", New: dest}}
		}
		return audit.Record(ctx, ev)
	})
}

// SetMemberCustomRole gives a member a custom role (permission members.manage). The last
// admin cannot get one: a custom role is never an administrator's (spec 0056 §5).
func (s *Service) SetMemberCustomRole(ctx context.Context, target, roleID uuid.UUID) (MemberView, error) {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return MemberView{}, err
	}
	var out MemberView
	var old string
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		t, err := s.d.Memberships.Get(ctx, m.TenantID, target)
		if err != nil {
			return err
		}
		old = roleLabel(t)
		role, err := s.d.CustomRoles.Get(ctx, m.TenantID, roleID)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.FieldErr("custom_role_id", domain.CodeInvalidRole)
		} else if err != nil {
			return err
		}
		if err := s.checkAdminsLeft(ctx, t, domain.RoleAgent); err != nil {
			return err
		}
		if _, err := s.d.Memberships.SetCustomRole(ctx, m.TenantID, target, roleID, s.now()); err != nil {
			return err
		}
		t.Role, t.Custom = domain.RoleAgent, &CustomRoleRef{ID: role.ID, Name: role.Name, Scope: role.Scope, Extra: role.Extra}
		if now := roleLabel(t); now != old {
			if err := audit.Record(ctx, audit.Event{Action: "member.role_changed", TargetType: audit.TargetMember, TargetID: target,
				Changes: []audit.Change{{Field: "role", Old: old, New: now}}}); err != nil {
				return err
			}
		}
		views, err := s.withUsers(ctx, []Membership{t})
		if err == nil {
			out = views[0]
		}
		return err
	})
	s.securityEvent(ctx, Event{Name: "tenant.member_role_changed", Result: result(err), TenantID: m.TenantID, Actor: m.UserID, Target: target, OldRole: old, NewRole: "custom"})
	return out, err
}

// roleLabel names a member's role in the audit log: the fixed role, or the custom role's name.
func roleLabel(m Membership) string {
	if m.Custom != nil {
		return m.Custom.Name
	}
	return string(m.Role)
}

func roleChanges(old, now domain.CustomRole) []audit.Change {
	var ch []audit.Change
	add := func(field, o, n string) {
		if o != n {
			ch = append(ch, audit.Change{Field: field, Old: o, New: n})
		}
	}
	add("name", old.Name, now.Name)
	add("description", old.Description, now.Description)
	add("conversation_scope", string(old.Scope), string(now.Scope))
	add("permissions", joinPerms(old.Extra), joinPerms(now.Extra))
	return ch
}

func joinPerms(ps []domain.Permission) string {
	s := make([]string, len(ps))
	for i, p := range ps {
		s[i] = string(p)
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}
