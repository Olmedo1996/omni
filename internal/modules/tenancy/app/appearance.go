package app

import (
	"context"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

// GetAppearance returns the active company's look (spec 0057): everyone in it reads it, since
// the panel of each person wears it (permission tenant.read).
func (s *Service) GetAppearance(ctx context.Context) (Appearance, error) {
	m, err := Authorize(ctx, domain.PermTenantRead)
	if err != nil {
		return Appearance{}, err
	}
	var a Appearance
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		a, err = s.d.Tenants.GetAppearance(ctx, m.TenantID)
		return err
	})
	return a, err
}

// UpdateAppearance changes the active company's look if nobody saved it since version
// (permission tenant.update, as the general settings). A stale version returns
// domain.ErrVersionConflict.
func (s *Service) UpdateAppearance(ctx context.Context, next domain.Appearance, version int32) (Appearance, error) {
	m, err := Authorize(ctx, domain.PermTenantUpdate)
	if err != nil {
		return Appearance{}, err
	}
	next, err = domain.NormalizeAppearance(next)
	if err != nil {
		return Appearance{}, err
	}
	var a Appearance
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.recheck(ctx, m, domain.PermTenantUpdate); err != nil {
			return err
		}
		cur, err := s.d.Tenants.GetAppearance(ctx, m.TenantID)
		if err != nil {
			return err
		}
		a, err = s.d.Tenants.UpdateAppearance(ctx, m.TenantID, version, next, s.now())
		if err != nil {
			return err
		}
		if ch := audit.DiffValues(lookOf(cur.Appearance), lookOf(next), nil); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "company.appearance_changed", TargetType: audit.TargetCompany,
				TargetID: m.TenantID, Changes: ch})
		}
		return nil
	})
	return a, err
}

// look is the appearance as the audit log compares it: Omni's colour is an empty one.
type look struct {
	PrimaryColor string `json:"primary_color"`
	Radius       string `json:"radius"`
	FontSize     string `json:"font_size"`
}

func lookOf(a domain.Appearance) look {
	l := look{Radius: a.Radius, FontSize: a.FontSize}
	if a.PrimaryColor != nil {
		l.PrimaryColor = *a.PrimaryColor
	}
	return l
}
