package app

import (
	"context"
	"errors"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// MemberView is a member with their name and email.
type MemberView struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        domain.Role
	// Custom is their custom role (spec 0056); Role is then agent.
	Custom   *CustomRoleRef
	JoinedAt time.Time
	// MFAEnabled says whether they have two-step sign-in on; nil unless an admin asks
	// (spec 0036).
	MFAEnabled *bool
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
		if out, err = s.withUsers(ctx, ms); err != nil {
			return err
		}
		if m.Role != domain.RoleAdmin {
			return nil
		}
		ids := make([]uuid.UUID, len(out))
		for i, x := range out {
			ids[i] = x.UserID
		}
		on, err := s.d.Identity.MFAEnabledAmongTx(ctx, ids)
		for i := range out {
			v := on[out[i].UserID]
			out[i].MFAEnabled = &v
		}
		return err
	})
	return out, err
}

// ResetMemberMFA turns off the two-step sign-in of a member who lost their app and their
// backup codes, closes their sessions and emails them (spec 0036 §15 P6). Only an admin,
// and only for someone who belongs to no other company: their account is shared with
// companies this admin does not run. The count is read in tx.ForUser as that person
// (ADR-0037), which shows only their own memberships and is never returned.
func (s *Service) ResetMemberMFA(ctx context.Context, target uuid.UUID) error {
	m, err := Authorize(ctx, domain.PermMembersManage)
	if err != nil {
		return err
	}
	var companies []MyMembership
	err = s.d.Tx.ForUser(auth.WithPrincipal(ctx, auth.Principal{UserID: target}), "tenancy.mfa_reset.companies", func(ctx context.Context) (err error) {
		companies, err = s.d.Memberships.ListMine(ctx, target)
		return err
	})
	if err != nil {
		return err
	}
	if len(companies) > 1 {
		return domain.ErrMFAOtherCompanies
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		_, err := s.d.Memberships.Get(ctx, m.TenantID, target)
		return err
	})
	if err == nil {
		// Its own global transaction: the notice job is global and a company's transaction
		// only enqueues jobs of that company.
		_, err = s.d.Identity.ResetMFA(ctx, target)
	}
	if err == nil {
		err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
			return audit.Record(ctx, audit.Event{Action: "member.mfa_reset", TargetType: audit.TargetMember, TargetID: target})
		})
	}
	s.securityEvent(ctx, Event{Name: "tenant.member_mfa_reset", Result: result(err), TenantID: m.TenantID, Actor: m.UserID, Target: target})
	return err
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
		out[i] = MemberView{UserID: x.UserID, DisplayName: u.DisplayName, Email: u.Email, Role: x.Role, Custom: x.Custom, JoinedAt: x.CreatedAt}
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
	case needAdmin && !me.Can(domain.PermMembersManage):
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
		oldLabel := roleLabel(t)
		if err := s.checkAdminsLeft(ctx, t, role); err != nil {
			return err
		}
		if _, err := s.d.Memberships.UpdateRole(ctx, m.TenantID, target, role, s.now()); err != nil {
			return err
		}
		if oldLabel != string(role) {
			if err := audit.Record(ctx, audit.Event{Action: "member.role_changed", TargetType: audit.TargetMember, TargetID: target,
				Changes: []audit.Change{{Field: "role", Old: oldLabel, New: string(role)}}}); err != nil {
				return err
			}
		}
		t.Role, t.Custom = role, nil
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
		// Recorded first: the name of the person is read while they still belong.
		if err := audit.Record(ctx, audit.Event{Action: "member.removed", TargetType: audit.TargetMember, TargetID: target}); err != nil {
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
	m, err := ActiveMember(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.lockForAdminChange(ctx, m, false); err != nil {
			return err
		}
		return s.deleteMember(ctx, m.TenantID, m.UserID)
	})
	s.securityEvent(ctx, Event{Name: "tenant.member_left", Result: result(err), TenantID: m.TenantID, Actor: m.UserID})
	return err
}

// LockTenantTx takes the row lock of the company of ctx until the transaction of ctx ends.
// Other modules use it to serialise a count-then-insert of their own (spec 0008: the limit
// of inboxes per company). Take it after any network call and before locking rows of your
// own, so every use case locks in the same order (company, then the rest).
func (s *Service) LockTenantTx(ctx context.Context) error {
	tenantID, ok := ptenancy.TenantID(ctx)
	if !ok {
		return domain.ErrNoActiveTenant
	}
	return s.d.Tenants.Lock(ctx, tenantID)
}

// MemberIDsTx returns the user ids of the members of tenantID, in the transaction of ctx.
func (s *Service) MemberIDsTx(ctx context.Context, tenantID uuid.UUID) ([]uuid.UUID, error) {
	ms, err := s.d.Memberships.List(ctx, tenantID)
	ids := make([]uuid.UUID, len(ms))
	for i, m := range ms {
		ids[i] = m.UserID
	}
	return ids, err
}

// RolesByUsersTx returns the role of each of ids that is a member of the company of ctx.
// People of other companies, or of none, are absent from the answer: it is how another
// module learns the roles of its own members without reading the memberships table.
func (s *Service) RolesByUsersTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Role, error) {
	tenantID, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, domain.ErrNoActiveTenant
	}
	want := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := make(map[uuid.UUID]domain.Role, len(ids))
	if len(want) == 0 {
		return out, nil
	}
	ms, err := s.d.Memberships.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		if want[m.UserID] {
			out[m.UserID] = m.Role
		}
	}
	return out, nil
}
