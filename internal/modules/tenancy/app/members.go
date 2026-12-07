package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// MemberView is a member with their name and email.
type MemberView struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        domain.Role
	JoinedAt    time.Time
}

// ListMembers returns every member of the active company (permission members.read).
func (s *Service) ListMembers(ctx context.Context) ([]MemberView, error) {
	m, err := Authorize(ctx, domain.PermMembersRead)
	if err != nil {
		return nil, err
	}
	var out []MemberView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ms, err := s.d.Memberships.List(ctx, m.TenantID)
		if err != nil {
			return err
		}
		out, err = s.withUsers(ctx, ms)
		return err
	})
	return out, err
}

func (s *Service) withUsers(ctx context.Context, ms []Membership) ([]MemberView, error) {
	ids := make([]uuid.UUID, len(ms))
	for i, x := range ms {
		ids[i] = x.UserID
	}
	users, err := s.d.Identity.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]MemberView, len(ms))
	for i, x := range ms {
		u := users[x.UserID]
		out[i] = MemberView{UserID: x.UserID, DisplayName: u.DisplayName, Email: u.Email, Role: x.Role, JoinedAt: x.CreatedAt}
	}
	return out, nil
}

// lockForAdminChange locks the company row, so changes that remove or demote admins run
// one after the other (spec 0004 §5), and returns the actor's current membership: a
// role read before the lock might be stale (an admin demoted while this request was in
// flight no longer acts as admin).
func (s *Service) lockForAdminChange(ctx context.Context, m Member, needAdmin bool) (Membership, error) {
	if err := s.d.Tenants.Lock(ctx, m.TenantID); err != nil {
		return Membership{}, err
	}
	me, err := s.d.Memberships.Get(ctx, m.TenantID, m.UserID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return Membership{}, domain.ErrNoActiveTenant
	case err != nil:
		return Membership{}, err
	case needAdmin && !me.Role.Can(domain.PermMembersManage):
		return Membership{}, domain.ErrForbidden
	}
	return me, nil
}

// checkAdminsLeft fails with domain.ErrLastAdmin when moving target from its role to
// next ("" = removed) would leave no admin. Call it with the company locked.
func (s *Service) checkAdminsLeft(ctx context.Context, target Membership, next domain.Role) error {
	if target.Role != domain.RoleAdmin || next == domain.RoleAdmin {
		return nil
	}
	admins, err := s.d.Memberships.CountAdmins(ctx, target.TenantID)
	if err != nil {
		return err
	}
	if domain.LeavesNoAdmin(target.Role, next, admins) {
		count(ctx, lastAdminRejectionsTotal)
		return domain.ErrLastAdmin
	}
	return nil
}

// ChangeRole sets the role of a member (permission members.manage). It never leaves the
// company without an admin (domain.ErrLastAdmin). A user who is not a member returns
// domain.ErrNotFound.
func (s *Service) ChangeRole(ctx context.Context, target uuid.UUID, role domain.Role) (MemberView, error) {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return MemberView{}, err
	}
	var out MemberView
	var old domain.Role
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		t, err := s.d.Memberships.Get(ctx, m.TenantID, target)
		if err != nil {
			return err
		}
		old = t.Role
		if err := s.checkAdminsLeft(ctx, t, role); err != nil {
			return err
		}
		if _, err := s.d.Memberships.UpdateRole(ctx, m.TenantID, target, role, s.now()); err != nil {
			return err
		}
		t.Role = role
		views, err := s.withUsers(ctx, []Membership{t})
		if err == nil {
			out = views[0]
		}
		return err
	})
	s.securityEvent(ctx, Event{Name: "tenant.member_role_changed", Result: result(err), TenantID: m.TenantID, Actor: m.UserID, Target: target, OldRole: string(old), NewRole: string(role)})
	return out, err
}

// RemoveMember deletes a membership (permission members.manage), never the user, and
// clears the company from that user's sessions. The last admin cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, target uuid.UUID) error {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, true); err != nil {
			return err
		}
		return s.deleteMember(ctx, m.TenantID, target)
	})
	s.securityEvent(ctx, Event{Name: "tenant.member_removed", Result: result(err), TenantID: m.TenantID, Actor: m.UserID, Target: target})
	return err
}

func (s *Service) deleteMember(ctx context.Context, tenantID, userID uuid.UUID) error {
	t, err := s.d.Memberships.Get(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if err := s.checkAdminsLeft(ctx, t, ""); err != nil {
		return err
	}
	if _, err := s.d.Memberships.Delete(ctx, tenantID, userID); err != nil {
		return err
	}
	return s.d.Identity.ClearActiveTenantTx(ctx, userID, tenantID)
}

// Leave deletes the current user's membership of the active company and clears it from
// their sessions. Any role may leave, except the last admin.
func (s *Service) Leave(ctx context.Context) error {
	m, ok := MemberFrom(ctx)
	if !ok {
		return domain.ErrNoActiveTenant
	}
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, false); err != nil {
			return err
		}
		return s.deleteMember(ctx, m.TenantID, m.UserID)
	})
	s.securityEvent(ctx, Event{Name: "tenant.member_left", Result: result(err), TenantID: m.TenantID, Actor: m.UserID})
	return err
}
