package app

import (
	"context"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// TenantView is the active company's settings and the role of who asks.
type TenantView struct {
	Tenant
	MyRole domain.Role
}

// GetTenant returns the settings of the active company (permission tenant.read).
func (s *Service) GetTenant(ctx context.Context) (TenantView, error) {
	m, err := Authorize(ctx, domain.PermTenantRead)
	if err != nil {
		return TenantView{}, err
	}
	var t Tenant
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		t, err = s.d.Tenants.Get(ctx, m.TenantID)
		return err
	})
	return TenantView{Tenant: t, MyRole: m.Role}, err
}

// UpdateTenant changes the settings of the active company if nobody saved them since
// version (permission tenant.update). A stale version returns domain.ErrVersionConflict.
func (s *Service) UpdateTenant(ctx context.Context, ch domain.SettingsChange, version int32) (TenantView, error) {
	m, err := Authorize(ctx, domain.PermTenantUpdate)
	if err != nil {
		return TenantView{}, err
	}
	var t Tenant
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.recheck(ctx, m, domain.PermTenantUpdate); err != nil {
			return err
		}
		cur, err := s.d.Tenants.Get(ctx, m.TenantID)
		if err != nil {
			return err
		}
		next, err := cur.Apply(ch)
		if err != nil {
			return err
		}
		t, err = s.d.Tenants.Update(ctx, m.TenantID, version, next, s.now())
		if err != nil {
			return err
		}
		if ch := audit.DiffValues(cur.Settings, next, nil); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "company.settings_changed", TargetType: audit.TargetCompany, TargetID: m.TenantID,
				TargetLabel: next.Name, Changes: ch})
		}
		return nil
	})
	s.securityEvent(ctx, Event{Name: "tenant.updated", Result: result(err), TenantID: m.TenantID, Actor: m.UserID})
	return TenantView{Tenant: t, MyRole: m.Role}, err
}
