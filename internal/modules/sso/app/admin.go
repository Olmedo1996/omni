package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
)

// ProviderInput creates a provider (spec 0022 §4 "Añadir proveedor").
type ProviderInput struct {
	Kind         string
	DisplayName  string
	Issuer       domain.IssuerInput
	ClientID     string
	ClientSecret string
	Scopes       []string
	GroupsClaim  string
	// HostedDomain is the Workspace domain of a google_workspace provider.
	HostedDomain string
}

// ProviderView is a provider with how many people are linked to it.
type ProviderView struct {
	Provider
	Linked int64
}

// ListProviders returns the company's providers.
func (s *Service) ListProviders(ctx context.Context) ([]ProviderView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return nil, err
	}
	var out []ProviderView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ps, err := s.d.Repo.ListProviders(ctx, a.TenantID)
		if err != nil {
			return err
		}
		out = make([]ProviderView, len(ps))
		for i, p := range ps {
			n, err := s.d.Identity.CountLinkedTx(ctx, p.ID)
			if err != nil {
				return err
			}
			out[i] = ProviderView{Provider: p, Linked: n}
		}
		return nil
	})
	return out, err
}

// GetProvider returns one provider.
func (s *Service) GetProvider(ctx context.Context, providerID uuid.UUID) (ProviderView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return ProviderView{}, err
	}
	var out ProviderView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, err := s.d.Repo.GetProvider(ctx, a.TenantID, providerID)
		if err != nil {
			return err
		}
		n, err := s.d.Identity.CountLinkedTx(ctx, p.ID)
		out = ProviderView{Provider: p, Linked: n}
		return err
	})
	return out, err
}

func (s *Service) validateProvider(in ProviderInput, needSecret bool) (Provider, error) {
	kind, kindErr := domain.ParseKind(in.Kind)
	in.Issuer.Kind = kind
	var issuer string
	var issuerErr error
	if kindErr == nil {
		issuer, issuerErr = domain.BuildIssuer(in.Issuer, s.d.Development)
	}
	name, nameErr := domain.NormalizeDisplayName(in.DisplayName)
	clientID, clientErr := domain.NormalizeClientID(in.ClientID)
	var secretErr error
	if needSecret || in.ClientSecret != "" {
		secretErr = domain.ValidateClientSecret(in.ClientSecret)
	}
	scopes, scopesErr := domain.NormalizeScopes(in.Scopes)
	groups, groupsErr := domain.NormalizeGroupsClaim(in.GroupsClaim)
	var hd string
	var hdErr error
	if kind == domain.KindGoogleWorkspace {
		// Anyone with a Google account can sign in at accounts.google.com: the hd claim is
		// what limits a Workspace provider to the company (spec 0022 §5.3).
		if hd, hdErr = domain.NormalizeDomain(in.HostedDomain); hdErr != nil {
			hdErr = domain.FieldErr("hosted_domain", domain.CodeInvalidDomain)
		} else if domain.IsPublicDomain(hd) {
			hdErr = domain.FieldErr("hosted_domain", domain.CodePublicDomain)
		}
	}
	if err := domain.Collect(kindErr, issuerErr, nameErr, clientErr, secretErr, scopesErr, groupsErr, hdErr); err != nil {
		return Provider{}, err
	}
	return Provider{
		Kind: kind, DisplayName: name, Issuer: issuer, ClientID: clientID, Scopes: scopes,
		GroupsClaim: groups, HostedDomain: hd,
	}, nil
}

// providerSkip are the fields of a provider the audit log leaves out: ids, the sealed
// secret (recorded only as changed) and bookkeeping.
var providerSkip = []string{"id", "tenant_id", "secret_enc", "secret_key_id", "secret_updated_at", "tested_at", "version", "created_by", "created_at", "updated_at"}

// CreateProvider adds a draft provider. It becomes active after a test login.
func (s *Service) CreateProvider(ctx context.Context, in ProviderInput) (ProviderView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return ProviderView{}, err
	}
	p, err := s.validateProvider(in, true)
	if err != nil {
		return ProviderView{}, err
	}
	p.ID, p.TenantID, p.Status, p.CreatedBy = s.d.IDs.New(), a.TenantID, domain.StatusDraft, a.UserID
	// Sealed before the transaction: the keyring is CPU only, but keep it out anyway.
	if p.SecretEnc, p.SecretKeyID, err = s.sealSecret(a.TenantID, p.ID, in.ClientSecret); err != nil {
		return ProviderView{}, err
	}
	now := s.now()
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The settings lock serializes the count with concurrent creations.
		if _, err := s.d.Repo.LockSettings(ctx, a.TenantID); err != nil {
			return err
		}
		n, err := s.d.Repo.CountProviders(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if n >= domain.MaxProvidersPerTenant {
			return domain.ErrTooManyProviders
		}
		if err := s.d.Repo.InsertProvider(ctx, p, now); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "auth.provider_created", TargetType: audit.TargetProvider, TargetID: p.ID,
			TargetLabel: p.DisplayName, Changes: append(audit.DiffValues(Provider{}, p, providerSkip), audit.Change{Field: "client_secret", Secret: true})})
	})
	if err != nil {
		return ProviderView{}, err
	}
	s.event(ctx, "tenant.auth_provider_changed", "created", uid("tenant_id", a.TenantID), uid("actor_user_id", a.UserID), uid("provider_id", p.ID))
	p.Version, p.SecretUpdatedAt, p.CreatedAt, p.UpdatedAt = 1, now, now, now
	return ProviderView{Provider: p}, nil
}

// ProviderPatch changes a provider. Nil fields stay as they are; ClientSecret "" keeps
// the secret.
type ProviderPatch struct {
	Version      int32
	DisplayName  *string
	Issuer       *domain.IssuerInput
	ClientID     *string
	ClientSecret string
	Scopes       []string
	GroupsClaim  *string
	HostedDomain *string
	Status       *string
}

// UpdateProvider changes a provider (version checked). Changing the issuer or client of
// a provider makes it untested again; the issuer of a provider people are linked to
// never changes (409 issuer_locked). Activating needs a test; disabling the last active
// provider of an "SSO only" company is refused (409 would_lock_out).
func (s *Service) UpdateProvider(ctx context.Context, providerID uuid.UUID, in ProviderPatch) (ProviderView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return ProviderView{}, err
	}
	var cur Provider
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		cur, err = s.d.Repo.GetProvider(ctx, a.TenantID, providerID)
		return err
	}); err != nil {
		return ProviderView{}, err
	}
	p := cur
	p.Version = in.Version
	var errs []error
	var e error
	if in.DisplayName != nil {
		p.DisplayName, e = domain.NormalizeDisplayName(*in.DisplayName)
		errs = append(errs, e)
	}
	if in.Issuer != nil {
		iss := *in.Issuer
		iss.Kind = cur.Kind
		p.Issuer, e = domain.BuildIssuer(iss, s.d.Development)
		errs = append(errs, e)
	}
	if in.ClientID != nil {
		p.ClientID, e = domain.NormalizeClientID(*in.ClientID)
		errs = append(errs, e)
	}
	if in.ClientSecret != "" {
		errs = append(errs, domain.ValidateClientSecret(in.ClientSecret))
	}
	if in.Scopes != nil {
		p.Scopes, e = domain.NormalizeScopes(in.Scopes)
		errs = append(errs, e)
	}
	if in.GroupsClaim != nil {
		p.GroupsClaim, e = domain.NormalizeGroupsClaim(*in.GroupsClaim)
		errs = append(errs, e)
	}
	if in.HostedDomain != nil && cur.Kind == domain.KindGoogleWorkspace {
		hd, e := domain.NormalizeDomain(*in.HostedDomain)
		switch {
		case e != nil:
			errs = append(errs, domain.FieldErr("hosted_domain", domain.CodeInvalidDomain))
		case domain.IsPublicDomain(hd):
			errs = append(errs, domain.FieldErr("hosted_domain", domain.CodePublicDomain))
		default:
			p.HostedDomain = hd
		}
	}
	if err := domain.Collect(errs...); err != nil {
		return ProviderView{}, err
	}
	status := cur.Status
	if in.Status != nil {
		if status, err = domain.ParseStatus(*in.Status); err != nil {
			return ProviderView{}, domain.Collect(err)
		}
	}
	retest := p.Issuer != cur.Issuer || p.ClientID != cur.ClientID || in.ClientSecret != "" || p.HostedDomain != cur.HostedDomain
	if retest {
		p.TestedAt = nil
		if status == domain.StatusActive {
			status = domain.StatusDraft
			if in.Status != nil && *in.Status == string(domain.StatusActive) {
				return ProviderView{}, domain.ErrNotTested
			}
		}
	}
	if status == domain.StatusActive && p.TestedAt == nil {
		return ProviderView{}, domain.ErrNotTested
	}
	p.Status = status
	now := s.now()
	if in.ClientSecret != "" {
		if p.SecretEnc, p.SecretKeyID, err = s.sealSecret(a.TenantID, p.ID, in.ClientSecret); err != nil {
			return ProviderView{}, err
		}
		p.SecretUpdatedAt = now
	}
	var linked int64
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		settings, err := s.d.Repo.LockSettings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if linked, err = s.d.Identity.CountLinkedTx(ctx, p.ID); err != nil {
			return err
		}
		if p.Issuer != cur.Issuer && linked > 0 {
			return domain.ErrIssuerLocked
		}
		if cur.Status == domain.StatusActive && p.Status != domain.StatusActive && settings.Restricted() {
			n, err := s.d.Repo.CountActiveTestedProviders(ctx, a.TenantID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return domain.ErrWouldLockOut
			}
		}
		version, ok, err := s.d.Repo.UpdateProvider(ctx, p, now)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		p.Version = version
		changes := audit.DiffValues(cur, p, providerSkip)
		if in.ClientSecret != "" {
			changes = append(changes, audit.Change{Field: "client_secret", Secret: true})
		}
		return audit.Record(ctx, audit.Event{Action: "auth.provider_updated", TargetType: audit.TargetProvider, TargetID: p.ID,
			TargetLabel: p.DisplayName, Changes: changes})
	})
	if err != nil {
		return ProviderView{}, err
	}
	s.forget(a.TenantID)
	s.event(ctx, "tenant.auth_provider_changed", "updated", uid("tenant_id", a.TenantID), uid("actor_user_id", a.UserID), uid("provider_id", p.ID), slog.String("status", string(p.Status)))
	p.UpdatedAt = now
	return ProviderView{Provider: p, Linked: linked}, nil
}

// DeleteProvider removes a provider nobody is linked to (409 provider_in_use otherwise:
// disable it instead).
func (s *Service) DeleteProvider(ctx context.Context, providerID uuid.UUID, version int32) error {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		settings, err := s.d.Repo.LockSettings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		p, err := s.d.Repo.GetProvider(ctx, a.TenantID, providerID)
		if err != nil {
			return err
		}
		n, err := s.d.Identity.CountLinkedTx(ctx, p.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrProviderInUse
		}
		if p.Status == domain.StatusActive && settings.Restricted() {
			active, err := s.d.Repo.CountActiveTestedProviders(ctx, a.TenantID)
			if err != nil {
				return err
			}
			if active <= 1 {
				return domain.ErrWouldLockOut
			}
		}
		ok, err := s.d.Repo.DeleteProvider(ctx, a.TenantID, providerID, version)
		if err == nil && !ok {
			err = domain.ErrVersionConflict
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "auth.provider_deleted", TargetType: audit.TargetProvider, TargetID: p.ID, TargetLabel: p.DisplayName})
	})
	if err == nil {
		s.forget(a.TenantID)
		s.event(ctx, "tenant.auth_provider_changed", "deleted", uid("tenant_id", a.TenantID), uid("actor_user_id", a.UserID), uid("provider_id", providerID))
	}
	return err
}

// CheckProvider reads the provider's discovery document and keys (spec 0022 §4 "Probar
// conexión"). The network call runs outside any transaction.
func (s *Service) CheckProvider(ctx context.Context, providerID uuid.UUID) (Discovery, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return Discovery{}, err
	}
	var p Provider
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		p, err = s.d.Repo.GetProvider(ctx, a.TenantID, providerID)
		return err
	}); err != nil {
		return Discovery{}, err
	}
	return s.d.OIDC.Discover(ctx, p.Issuer)
}

// ---- domains ----

// ListDomains returns the company's email domains.
func (s *Service) ListDomains(ctx context.Context) ([]EmailDomain, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return nil, err
	}
	var out []EmailDomain
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.Repo.ListDomains(ctx, a.TenantID)
		return err
	})
	return out, err
}

// AddDomain adds an unverified domain and its TXT token. Public email providers are
// refused (422 public_domain).
func (s *Service) AddDomain(ctx context.Context, raw string) (EmailDomain, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return EmailDomain{}, err
	}
	name, err := domain.NormalizeDomain(raw)
	if err != nil {
		return EmailDomain{}, domain.Collect(err)
	}
	if domain.IsPublicDomain(name) {
		return EmailDomain{}, domain.Collect(domain.FieldErr("domain", domain.CodePublicDomain))
	}
	d := EmailDomain{ID: s.d.IDs.New(), TenantID: a.TenantID, Domain: name, Token: domain.NewVerificationToken(), CreatedAt: s.now()}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Repo.InsertDomain(ctx, d, d.CreatedAt)
		if err == nil && !ok {
			err = domain.ErrDuplicate
		}
		return err
	})
	return d, err
}

// VerifyDomain looks for the TXT record (outside any transaction) and marks the domain
// verified. A domain verified by another company answers 409 domain_taken.
func (s *Service) VerifyDomain(ctx context.Context, domainID uuid.UUID) (EmailDomain, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return EmailDomain{}, err
	}
	var d EmailDomain
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		d, err = s.d.Repo.GetDomain(ctx, a.TenantID, domainID)
		return err
	}); err != nil {
		return EmailDomain{}, err
	}
	if d.VerifiedAt == nil {
		if !s.d.Development || !domain.AutoVerifiedInDevelopment(d.Domain) {
			txt, err := s.d.DNS.LookupTXT(ctx, d.Domain)
			if err != nil || !domain.HasVerificationRecord(txt, d.Token) {
				s.event(ctx, "tenant.auth_domain_verified", "not_found", uid("tenant_id", a.TenantID), uid("domain_id", d.ID))
				return EmailDomain{}, domain.ErrDomainNotVerified
			}
		}
	}
	now := s.now()
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.InsertRoute(ctx, d.Domain, a.TenantID, d.ID); err != nil {
			return err
		}
		owner, ownerDomain, ok, err := s.d.Repo.GetRoute(ctx, d.Domain)
		if err != nil {
			return err
		}
		if !ok || owner != a.TenantID || ownerDomain != d.ID {
			return domain.ErrDomainTaken
		}
		return s.d.Repo.MarkDomainVerified(ctx, a.TenantID, d.ID, now)
	})
	if err != nil {
		if errors.Is(err, domain.ErrDomainTaken) {
			s.event(ctx, "tenant.auth_domain_verified", "taken", uid("tenant_id", a.TenantID), uid("domain_id", d.ID))
		}
		return EmailDomain{}, err
	}
	if d.VerifiedAt == nil {
		d.VerifiedAt = &now
		s.event(ctx, "tenant.auth_domain_verified", "ok", uid("tenant_id", a.TenantID), uid("actor_user_id", a.UserID), uid("domain_id", d.ID))
	}
	return d, nil
}

// DeleteDomain removes a domain. The last verified domain of an "SSO only" company
// stays (409 would_lock_out).
func (s *Service) DeleteDomain(ctx context.Context, domainID uuid.UUID) error {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		settings, err := s.d.Repo.LockSettings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		d, err := s.d.Repo.GetDomain(ctx, a.TenantID, domainID)
		if err != nil {
			return err
		}
		if d.VerifiedAt != nil && settings.Restricted() {
			n, err := s.d.Repo.CountVerifiedDomains(ctx, a.TenantID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return domain.ErrWouldLockOut
			}
		}
		ok, err := s.d.Repo.DeleteDomain(ctx, a.TenantID, domainID)
		if err == nil && !ok {
			err = domain.ErrNotFound
		}
		return err
	})
}

// ---- settings ----

// SettingsView is the company's settings and what "SSO only" needs.
type SettingsView struct {
	domain.Settings
	ActiveProviders int64
	VerifiedDomains int64
	// SessionIsSSO says whether the admin's own session came from this company's
	// provider: turning on "SSO only" needs it.
	SessionIsSSO bool
	RedirectURL  string
	// Spec 0036: members without two-step sign-in, and whether the admin's own session may
	// require it (it is on, or the session came from a provider).
	MembersWithoutMFA int
	CanRequireMFA     bool
}

// mfaView fills the two-step fields of a view, in the company's transaction.
func (s *Service) mfaView(ctx context.Context, a Actor, out *SettingsView) error {
	ids, err := s.d.Tenancy.MemberIDsTx(ctx, a.TenantID)
	if err != nil {
		return err
	}
	on, err := s.d.Identity.MFAEnabledAmongTx(ctx, ids)
	if err != nil {
		return err
	}
	out.MembersWithoutMFA = len(ids) - len(on)
	out.CanRequireMFA = a.Session.OIDC || a.Session.MFAEnabled
	return nil
}

// GetSettings returns the company's sign-in settings.
func (s *Service) GetSettings(ctx context.Context) (SettingsView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	var out SettingsView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		st, err := s.d.Repo.GetSettings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		out.Settings = st
		if out.ActiveProviders, err = s.d.Repo.CountActiveTestedProviders(ctx, a.TenantID); err != nil {
			return err
		}
		if out.VerifiedDomains, err = s.d.Repo.CountVerifiedDomains(ctx, a.TenantID); err != nil {
			return err
		}
		return s.mfaView(ctx, a, &out)
	})
	out.SessionIsSSO = a.Session.OIDC && a.Session.TenantID == a.TenantID.String()
	out.RedirectURL = s.RedirectURL()
	return out, err
}

// UpdateSettings saves the settings (version checked). Restricting the company (SSO
// only, or passwords off) needs an active tested provider, a verified domain and an
// admin session opened by this company's provider (409 would_lock_out or
// sso_session_required otherwise), all checked under the settings lock.
func (s *Service) UpdateSettings(ctx context.Context, in domain.Settings) (SettingsView, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	if err := in.Validate(); err != nil {
		return SettingsView{}, err
	}
	in.RoleMapping = dedupe(in.RoleMapping)
	var out SettingsView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockSettings(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return domain.ErrVersionConflict
		}
		if out.ActiveProviders, err = s.d.Repo.CountActiveTestedProviders(ctx, a.TenantID); err != nil {
			return err
		}
		if out.VerifiedDomains, err = s.d.Repo.CountVerifiedDomains(ctx, a.TenantID); err != nil {
			return err
		}
		// Spec 0036: requiring two-step sign-in needs it on (or a session of the company's
		// provider, which asks its own), so whoever turns it on is never locked out.
		if in.MFARequired && !cur.MFARequired && !a.Session.OIDC && !a.Session.MFAEnabled {
			return domain.ErrMFARequiredForAdmin
		}
		if in.Restricted() {
			if out.ActiveProviders == 0 || out.VerifiedDomains == 0 {
				return domain.ErrWouldLockOut
			}
			if !cur.Restricted() && (!a.Session.OIDC || a.Session.TenantID != a.TenantID.String()) {
				return domain.ErrSSOOnlyNeedsSSOSession
			}
		}
		v, ok, err := s.d.Repo.UpdateSettings(ctx, a.TenantID, in, s.now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		in.Version = v
		out.Settings = in
		if ch := audit.DiffValues(cur, in, []string{"version"}); len(ch) > 0 {
			if err := audit.Record(ctx, audit.Event{Action: "auth.settings_changed", TargetType: audit.TargetCompany, TargetID: a.TenantID, Changes: ch}); err != nil {
				return err
			}
		}
		return s.mfaView(ctx, a, &out)
	})
	if err != nil {
		return SettingsView{}, err
	}
	s.forget(a.TenantID)
	s.event(ctx, "tenant.auth_settings_changed", "ok", uid("tenant_id", a.TenantID), uid("actor_user_id", a.UserID),
		slog.Bool("sso_only", in.SSOOnly), slog.Bool("password_login_enabled", in.PasswordLoginEnabled),
		slog.Bool("mfa_required", in.MFARequired))
	out.SessionIsSSO = a.Session.OIDC && a.Session.TenantID == a.TenantID.String()
	out.RedirectURL = s.RedirectURL()
	return out, nil
}

func dedupe(rules []domain.MappingRule) []domain.MappingRule {
	seen := map[string]bool{}
	out := make([]domain.MappingRule, 0, len(rules))
	for _, r := range rules {
		k := strings.ToLower(r.Group) + "\x00" + r.Role
		if !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}
