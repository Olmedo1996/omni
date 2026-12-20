package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Allows reports whether a session may act on its active company (spec 0022 §5.5).
// The settings are cached for a few seconds per company and process.
func (s *Service) Allows(ctx context.Context, tenantID uuid.UUID, role string, sess domain.Session) (bool, error) {
	if !s.d.Enabled {
		return true, nil
	}
	st, err := s.settingsCached(ctx, tenantID)
	if err != nil {
		return false, err
	}
	ok := st.Allows(tenantID.String(), role, sess, s.now())
	if !ok {
		count(ctx, deniedTotal)
	}
	return ok, nil
}

// NeedsMFA reports whether a session must set two-step sign-in up before acting on its
// active company (spec 0036). Unlike Allows it applies with SSO turned off: requiring two-step
// sign-in does not depend on single sign-on.
func (s *Service) NeedsMFA(ctx context.Context, tenantID uuid.UUID, sess domain.Session) (bool, error) {
	if sess.OIDC || sess.MFAEnabled {
		return false, nil // nothing to check: skip the read
	}
	st, err := s.settingsCached(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return st.NeedsMFA(sess), nil
}

// MFARequiredBy returns the companies of userID that require two-step sign-in. It reads
// them in tx.ForUser with userID as the principal (ADR-0037), so only their own companies
// are visible. identity calls it at login, after the password was checked, and in the
// profile with the session's own user.
func (s *Service) MFARequiredBy(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ctx = auth.WithPrincipal(ctx, auth.Principal{UserID: userID})
	var out []uuid.UUID
	err := s.d.Tx.ForUser(ctx, "sso.mfa_required_by", func(ctx context.Context) (err error) {
		out, err = s.d.Repo.MFARequiringTenants(ctx, userID)
		return err
	})
	return out, err
}

func (s *Service) settingsCached(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error) {
	now := s.now()
	s.mu.Lock()
	c, ok := s.policy[tenantID]
	s.mu.Unlock()
	if ok && now.Sub(c.at) < policyTTL {
		return c.s, nil
	}
	var st domain.Settings
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) (err error) {
		st, err = s.d.Repo.GetSettings(ctx, tenantID)
		return err
	})
	if err != nil {
		return domain.Settings{}, err
	}
	s.mu.Lock()
	if len(s.policy) > 10000 {
		s.policy = map[uuid.UUID]cachedSettings{}
	}
	s.policy[tenantID] = cachedSettings{s: st, at: now}
	s.mu.Unlock()
	return st, nil
}

// SignupNeedsSSO reports whether email belongs to a company that signs its people in
// with an active provider: sign-up then answers sso_required (spec 0022 §5.6).
func (s *Service) SignupNeedsSSO(ctx context.Context, email string) (bool, error) {
	if !s.d.Enabled {
		return false, nil
	}
	d, err := domain.EmailDomain(email)
	if err != nil {
		return false, nil
	}
	tenantID, ok, err := s.route(ctx, d)
	if err != nil || !ok {
		return false, err
	}
	var n int64
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) (err error) {
		n, err = s.d.Repo.CountActiveTestedProviders(ctx, tenantID)
		return err
	})
	return n > 0, err
}

// DeleteExpiredAttempts removes login attempts nobody finished (hourly job), one short
// transaction per company.
func (s *Service) DeleteExpiredAttempts(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "sso.cleanup_attempts.tenants", func(ctx context.Context) (err error) {
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.now().Add(-time.Minute)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.DeleteExpiredAttempts(ctx, t, before)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
