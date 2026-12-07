package app

import (
	"context"

	"github.com/google/uuid"

	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ActiveTenant is the active company of a session and the role of its user.
type ActiveTenant struct {
	ID   uuid.UUID
	Name string
	Role string
}

// MyTenants are the companies of the current user and the active one (uuid.Nil if none).
type MyTenants struct {
	Items          []MyMembership
	ActiveTenantID uuid.UUID
}

// ListMyTenants lists the companies of the authenticated user, without an active company:
// a ForUser transaction reads only their own memberships (ADR-0037). active is the
// company the middleware validated for this request (uuid.Nil if none).
func (s *Service) ListMyTenants(ctx context.Context, a Actor, active uuid.UUID) (MyTenants, error) {
	var out MyTenants
	err := s.d.Tx.ForUser(ctx, "tenancy.list_my_tenants", func(ctx context.Context) error {
		var err error
		out.Items, err = s.d.Memberships.ListMine(ctx, a.UserID)
		return err
	})
	if err != nil {
		return MyTenants{}, err
	}
	for _, m := range out.Items {
		if m.TenantID == active {
			out.ActiveTenantID = active
		}
	}
	return out, nil
}

// SetActiveTenant makes tenantID the active company of the session (spec 0004 §4). The
// id from the browser is first only a filter of the user's own memberships (ForUser);
// a company that does not exist and one the user is not a member of give the same
// domain.ErrNotFound. Then, in the company's transaction, the membership is read again,
// last_used_at updated and the session changed.
func (s *Service) SetActiveTenant(ctx context.Context, a Actor, tenantID uuid.UUID) (ActiveTenant, error) {
	var mine MyMembership
	err := s.d.Tx.ForUser(ctx, "tenancy.set_active_tenant", func(ctx context.Context) error {
		var err error
		mine, err = s.d.Memberships.GetMine(ctx, a.UserID, tenantID)
		return err
	})
	if err != nil {
		return ActiveTenant{}, err
	}
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) error {
		m, err := s.d.Memberships.Get(ctx, tenantID, a.UserID)
		if err != nil {
			return err // removed in between
		}
		mine.Role = m.Role
		if err := s.d.Memberships.TouchLastUsed(ctx, tenantID, a.UserID, s.now()); err != nil {
			return err
		}
		return s.d.Identity.SetActiveTenantTx(ctx, a.SessionID, a.UserID, tenantID)
	})
	if err != nil {
		return ActiveTenant{}, err
	}
	s.securityEvent(ctx, Event{Name: "tenant.active_changed", Result: "ok", TenantID: tenantID, Actor: a.UserID})
	return ActiveTenant{ID: tenantID, Name: mine.Name, Role: string(mine.Role)}, nil
}
