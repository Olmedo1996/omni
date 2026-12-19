package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// This file is the API that the sso module (spec 0022) uses. Every method runs in the
// tx.WithTenant transaction of ctx, the company's.

// SSOProvisioning is how a login through the company's provider got its membership.
type SSOProvisioning string

// Provisioning results.
const (
	// SSOMember: the person was already a member.
	SSOMember SSOProvisioning = "member"
	// SSOInvited: an open invitation for the email was accepted.
	SSOInvited SSOProvisioning = "invited"
	// SSOAutoProvisioned: added because the company adds people from its provider.
	SSOAutoProvisioned SSOProvisioning = "auto"
	// SSONotProvisioned: not a member, no invitation and automatic sign-up is off.
	SSONotProvisioned SSOProvisioning = "none"
)

// SSOMembership is what the login needs: the provisioning and the role it ended with.
type SSOMembership struct {
	Provisioning SSOProvisioning
	Role         domain.Role
	// RoleKept is set when the mapped role was not applied because it would leave the
	// company without an admin.
	RoleKept bool
}

// SSOProvisionInput describes the person a company's provider vouched for.
type SSOProvisionInput struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Email    string
	// AutoProvision adds people who have neither membership nor invitation, with
	// DefaultRole.
	AutoProvision bool
	DefaultRole   domain.Role
	// MappedRole, when set, is the role the company's group mapping gives: it is applied
	// to every login, never demoting the last admin.
	MappedRole domain.Role
}

// ProvisionSSOMemberTx makes sure the person is a member of the company: an existing
// membership, else the open invitation of their email (its role), else an automatic
// one when the company allows it. With a mapped role it then applies that role.
func (s *Service) ProvisionSSOMemberTx(ctx context.Context, in SSOProvisionInput) (SSOMembership, error) {
	now := s.now()
	m, err := s.d.Memberships.Get(ctx, in.TenantID, in.UserID)
	switch {
	case err == nil:
		return s.applyMappedRole(ctx, in, SSOMember, m.Role)
	case !errors.Is(err, domain.ErrNotFound):
		return SSOMembership{}, err
	}

	how, role := SSOAutoProvisioned, in.DefaultRole
	inv, err := s.d.Invitations.ConsumeByEmail(ctx, in.TenantID, in.Email, in.UserID, now)
	switch {
	case err == nil:
		how, role = SSOInvited, inv.Role
	case !errors.Is(err, domain.ErrNotFound):
		return SSOMembership{}, err
	case !in.AutoProvision:
		return SSOMembership{Provisioning: SSONotProvisioned}, nil
	}
	if in.MappedRole != "" {
		role = in.MappedRole
	}
	if _, err := domain.ParseRole(string(role)); err != nil {
		role = domain.RoleAgent
	}
	inserted, err := s.d.Memberships.Insert(ctx, Membership{TenantID: in.TenantID, UserID: in.UserID, Role: role, LastUsedAt: &now}, now)
	if err != nil {
		return SSOMembership{}, err
	}
	if !inserted {
		// A concurrent login of the same person added it first: use theirs.
		m, err := s.d.Memberships.Get(ctx, in.TenantID, in.UserID)
		if err != nil {
			return SSOMembership{}, err
		}
		return s.applyMappedRole(ctx, in, SSOMember, m.Role)
	}
	s.securityEvent(ctx, Event{Name: "sso_member_added", Result: string(how), TenantID: in.TenantID, Target: in.UserID, NewRole: string(role)})
	return SSOMembership{Provisioning: how, Role: role}, nil
}

// applyMappedRole changes the role of an existing member to the mapped one. Losing the
// admin role takes the company lock and counts admins like any role change (spec 0004
// §5): the last admin keeps it.
func (s *Service) applyMappedRole(ctx context.Context, in SSOProvisionInput, how SSOProvisioning, current domain.Role) (SSOMembership, error) {
	out := SSOMembership{Provisioning: how, Role: current}
	next := in.MappedRole
	if next == "" || next == current {
		return out, nil
	}
	if _, err := domain.ParseRole(string(next)); err != nil {
		return out, nil
	}
	if current == domain.RoleAdmin {
		if err := s.d.Tenants.Lock(ctx, in.TenantID); err != nil {
			return SSOMembership{}, err
		}
		// Read again under the lock: an admin may have changed the role meanwhile.
		m, err := s.d.Memberships.Get(ctx, in.TenantID, in.UserID)
		if err != nil {
			return SSOMembership{}, err
		}
		if current, out.Role = m.Role, m.Role; current == next {
			return out, nil
		}
		admins, err := s.d.Memberships.CountAdmins(ctx, in.TenantID)
		if err != nil {
			return SSOMembership{}, err
		}
		if domain.LeavesNoAdmin(current, next, admins) {
			out.RoleKept = true
			return out, nil
		}
	}
	ok, err := s.d.Memberships.UpdateRole(ctx, in.TenantID, in.UserID, next, s.now())
	if err != nil || !ok {
		return out, err
	}
	s.securityEvent(ctx, Event{Name: "sso_role_mapped", Result: "ok", TenantID: in.TenantID, Target: in.UserID, OldRole: string(current), NewRole: string(next)})
	out.Role = next
	return out, nil
}

// MemberRoleTx returns the role of userID in the company of tenantID; ok=false if not a
// member.
func (s *Service) MemberRoleTx(ctx context.Context, tenantID, userID uuid.UUID) (domain.Role, bool, error) {
	m, err := s.d.Memberships.Get(ctx, tenantID, userID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return m.Role, true, nil
}

// TenantNameTx returns the name of the company.
func (s *Service) TenantNameTx(ctx context.Context, tenantID uuid.UUID) (string, error) {
	t, err := s.d.Tenants.Get(ctx, tenantID)
	return t.Name, err
}

// TenantTimeZoneTx returns the time zone of the company, in the transaction of ctx (spec 0031).
func (s *Service) TenantTimeZoneTx(ctx context.Context, tenantID uuid.UUID) (string, error) {
	t, err := s.d.Tenants.Get(ctx, tenantID)
	return t.TimeZone, err
}
