package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// LoginOption is a provider a person can sign in with.
type LoginOption struct {
	ProviderID  uuid.UUID
	DisplayName string
	Kind        domain.Kind
}

// TenantLogin is what the company's own login page shows (/login/sso/{tenant}).
type TenantLogin struct {
	TenantID   uuid.UUID
	TenantName string
	Providers  []LoginOption
	// PasswordAllowed is false when the company switched passwords off for everybody
	// but admins: the page hides the password form.
	PasswordAllowed bool
}

// Discover finds the company of a work email and its active providers (spec 0022 §4).
// A domain without SSO and an unknown domain get the same empty answer, so it reveals
// nothing about accounts.
func (s *Service) Discover(ctx context.Context, email, ip string) (TenantLogin, error) {
	if !s.d.Enabled {
		return TenantLogin{}, domain.ErrDisabled
	}
	if err := s.limit(ctx, PolicyDiscoverIP, ip); err != nil {
		return TenantLogin{}, err
	}
	norm, err := domain.NormalizeEmail(email)
	if err != nil {
		return TenantLogin{}, domain.Collect(err)
	}
	d, _ := domain.EmailDomain(norm)
	tenantID, ok, err := s.route(ctx, d)
	if err != nil || !ok {
		return TenantLogin{}, err
	}
	return s.tenantLogin(ctx, tenantID)
}

func (s *Service) route(ctx context.Context, d string) (uuid.UUID, bool, error) {
	var tenantID uuid.UUID
	var ok bool
	err := s.d.Tx.WithoutTenant(ctx, "sso.domain_route", func(ctx context.Context) (err error) {
		tenantID, _, ok, err = s.d.Repo.GetRoute(ctx, d)
		return err
	})
	return tenantID, ok, err
}

// TenantLogin returns the login options of a company (its direct link). An unknown
// company or one without active providers answers no providers.
func (s *Service) TenantLogin(ctx context.Context, tenantID uuid.UUID) (TenantLogin, error) {
	if !s.d.Enabled {
		return TenantLogin{}, domain.ErrDisabled
	}
	return s.tenantLogin(ctx, tenantID)
}

func (s *Service) tenantLogin(ctx context.Context, tenantID uuid.UUID) (TenantLogin, error) {
	out := TenantLogin{TenantID: tenantID, PasswordAllowed: true}
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) error {
		ps, err := s.d.Repo.ListProviders(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, p := range ps {
			if p.Status == domain.StatusActive {
				out.Providers = append(out.Providers, LoginOption{ProviderID: p.ID, DisplayName: p.DisplayName, Kind: p.Kind})
			}
		}
		if len(out.Providers) == 0 {
			return nil
		}
		st, err := s.d.Repo.GetSettings(ctx, tenantID)
		if err != nil {
			return err
		}
		out.PasswordAllowed = !st.Restricted()
		out.TenantName, err = s.d.Tenancy.TenantNameTx(ctx, tenantID)
		return err
	})
	if err != nil {
		return TenantLogin{}, err
	}
	if len(out.Providers) == 0 {
		// Same answer as an unknown company.
		return TenantLogin{TenantID: tenantID, PasswordAllowed: true}, nil
	}
	return out, nil
}

// StartLogin creates a login attempt and returns the provider's URL (spec 0022 §4).
func (s *Service) StartLogin(ctx context.Context, tenantID, providerID uuid.UUID, next, ip string) (string, error) {
	if !s.d.Enabled {
		return "", domain.ErrDisabled
	}
	if err := s.limit(ctx, PolicyStartIP, ip); err != nil {
		return "", err
	}
	return s.start(ctx, tenantID, providerID, domain.PurposeLogin, uuid.Nil, domain.SafeNext(next))
}

// StartTest is the admin's test login (spec 0022 §4 "Probar inicio de sesión"): draft
// providers are allowed, and success marks the provider tested.
func (s *Service) StartTest(ctx context.Context, providerID uuid.UUID) (string, error) {
	a, err := s.d.Auth.AuthorizeManage(ctx)
	if err != nil {
		return "", err
	}
	return s.start(ctx, a.TenantID, providerID, domain.PurposeTest, a.UserID, "/settings/security/sign-in")
}

// StartLink links the signed-in person to a provider of their active company (spec
// 0022 §5.3 "Vincular desde el perfil").
func (s *Service) StartLink(ctx context.Context, providerID uuid.UUID) (string, error) {
	if !s.d.Enabled {
		return "", domain.ErrDisabled
	}
	userID, tenantID, ok := s.d.Auth.Principal(ctx)
	if !ok || tenantID == uuid.Nil {
		return "", domain.ErrNotFound
	}
	var member bool
	if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) (err error) {
		_, member, err = s.d.Tenancy.MemberRoleTx(ctx, tenantID, userID)
		return err
	}); err != nil {
		return "", err
	}
	if !member {
		return "", domain.ErrNotFound
	}
	return s.start(ctx, tenantID, providerID, domain.PurposeLink, userID, "/settings/profile")
}

func (s *Service) start(ctx context.Context, tenantID, providerID uuid.UUID, purpose domain.Purpose, userID uuid.UUID, next string) (string, error) {
	var p Provider
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) (err error) {
		p, err = s.d.Repo.GetProvider(ctx, tenantID, providerID)
		return err
	})
	if err != nil {
		return "", err
	}
	if p.Status == domain.StatusDisabled || (purpose != domain.PurposeTest && p.Status != domain.StatusActive) {
		return "", domain.ErrNotFound
	}
	cfg, err := s.config(p)
	if err != nil {
		return "", err
	}
	if s.d.Keyring == nil {
		return "", domain.ErrKeyringMissing
	}
	state := domain.NewState(tenantID)
	nonce := domain.RandomString(32)
	verifier := domain.RandomString(32)
	stateHash := domain.Hash(state.Value)
	sealed, keyID, err := s.d.Keyring.Seal([]byte(verifier), credcrypt.AAD(tenantID, uuid.UUID(stateHash[:16]), aadPKCE))
	if err != nil {
		return "", err
	}
	// The provider's discovery is read (and cached) before the attempt is stored: a
	// provider that is down fails here, with nothing left behind.
	url, err := s.d.OIDC.AuthURL(ctx, cfg, state.Value, nonce, verifier)
	if err != nil {
		return "", err
	}
	now := s.now()
	a := Attempt{
		StateHash: stateHash, TenantID: tenantID, ProviderID: p.ID, NonceHash: domain.Hash(nonce),
		VerifierEnc: sealed, KeyID: keyID, Purpose: purpose, UserID: userID, Next: next,
		ExpiresAt: now.Add(domain.AttemptTTL),
	}
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) error {
		return s.d.Repo.InsertAttempt(ctx, a, now)
	})
	if err != nil {
		return "", err
	}
	return url, nil
}

// CallbackInput is what the provider sent back.
type CallbackInput struct {
	State string
	Code  string
	// Error is the provider's error parameter (access_denied when the person cancels).
	Error  string
	Client Client
}

// CallbackResult is a finished login: set the session cookie (when Session.Token is
// set) and send the browser to Next.
type CallbackResult struct {
	Session  Session
	Next     string
	Purpose  domain.Purpose
	TenantID uuid.UUID
}

// Callback finishes a login (spec 0022 §4-§5.3): it consumes the attempt (one use),
// trades the code outside any transaction, then resolves the person, the membership and
// the session in one transaction of the company. Errors are *domain.LoginError.
func (s *Service) Callback(ctx context.Context, in CallbackInput) (CallbackResult, error) {
	res, err := s.callback(ctx, in)
	result := "ok"
	var le *domain.LoginError
	switch {
	case errors.As(err, &le):
		result = le.Code
		s.event(ctx, "auth.sso_login", le.Code, slog.String("reason", le.Reason), uid("tenant_id", res.TenantID))
	case err != nil:
		result = "error"
		err = &domain.LoginError{Code: domain.LoginFailed, Reason: "internal", Err: err}
	}
	count(ctx, loginsTotal, attribute.String("result", result), attribute.String("purpose", string(res.Purpose)))
	return res, err
}

func (s *Service) callback(ctx context.Context, in CallbackInput) (CallbackResult, error) {
	if !s.d.Enabled {
		return CallbackResult{}, domain.Failed("disabled", nil)
	}
	st, ok := domain.ParseState(in.State)
	if !ok {
		return CallbackResult{}, domain.Failed("bad_state", nil)
	}
	tctx := ptenancy.WithTenantID(ctx, st.TenantID)
	res := CallbackResult{TenantID: st.TenantID}

	// 1. Consume the attempt: one use, whatever happens next.
	var att Attempt
	var p Provider
	var settings domain.Settings
	err := s.d.Tx.WithTenant(tctx, func(ctx context.Context) error {
		a, found, err := s.d.Repo.ConsumeAttempt(ctx, st.TenantID, domain.Hash(st.Value), s.now())
		if err != nil {
			return err
		}
		if !found {
			return domain.Failed("unknown_state", nil)
		}
		att = a
		if p, err = s.d.Repo.GetProvider(ctx, st.TenantID, a.ProviderID); err != nil {
			return err
		}
		settings, err = s.d.Repo.GetSettings(ctx, st.TenantID)
		return err
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return res, domain.Failed("provider_gone", err)
		}
		return res, err
	}
	res.Purpose, res.Next = att.Purpose, att.Next
	if in.Error != "" {
		return res, domain.Failed("provider_error", nil)
	}
	if in.Code == "" || len(in.Code) > 4096 {
		return res, domain.Failed("no_code", nil)
	}
	if p.Status == domain.StatusDisabled || (att.Purpose != domain.PurposeTest && p.Status != domain.StatusActive) {
		return res, domain.Failed("provider_inactive", nil)
	}

	// 2. Network, outside any transaction: trade the code and validate the ID token.
	verifier, err := s.d.Keyring.Open(att.VerifierEnc, credcrypt.AAD(st.TenantID, uuid.UUID(att.StateHash[:16]), aadPKCE), att.KeyID)
	if err != nil {
		return res, domain.Failed("pkce", err)
	}
	cfg, err := s.config(p)
	if err != nil {
		return res, err
	}
	claims, err := s.d.OIDC.Exchange(ctx, cfg, in.Code, string(verifier))
	switch {
	case errors.Is(err, ErrProviderUnavailable) || errors.Is(err, ErrBlockedAddress):
		return res, &domain.LoginError{Code: domain.LoginProviderUnavailable, Reason: "exchange", Err: err}
	case err != nil:
		return res, domain.Failed("token", err)
	}
	if !nonceMatches(claims, att.NonceHash) {
		return res, domain.Failed("nonce", nil)
	}
	if claims.Subject == "" {
		return res, domain.Failed("no_subject", nil)
	}
	if p.Kind == domain.KindGoogleWorkspace && (p.HostedDomain == "" || !strings.EqualFold(claims.HostedDomain, p.HostedDomain)) {
		return res, domain.Failed("hosted_domain", nil)
	}

	// 3. Resolve the person in one transaction of the company. A concurrent first login
	// of the same person (two tabs) loses a unique race: run it once more, it then finds
	// the user the other one created.
	for attempt := 0; ; attempt++ {
		res, err = s.resolve(tctx, in.Client, att, p, settings, claims, res)
		if (errors.Is(err, ErrUserRace) || errors.Is(err, ErrIdentityTaken)) && attempt == 0 && att.Purpose == domain.PurposeLogin {
			continue
		}
		break
	}
	if errors.Is(err, ErrIdentityTaken) {
		return res, &domain.LoginError{Code: domain.LoginLinkTaken, Reason: "identity_taken", Err: err}
	}
	if err == nil && att.Purpose != domain.PurposeLink {
		s.forget(st.TenantID)
	}
	return res, err
}

// nonceMatches compares the token's nonce with the hash the attempt kept.
func nonceMatches(c Claims, want []byte) bool {
	return c.Nonce != "" && subtle.ConstantTimeCompare(domain.Hash(c.Nonce), want) == 1
}

func (s *Service) resolve(ctx context.Context, client Client, att Attempt, p Provider, st domain.Settings, c Claims, res CallbackResult) (CallbackResult, error) {
	tenantID := att.TenantID
	mapped := st.MappedRole(c.Groups)
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		switch att.Purpose {
		case domain.PurposeLink:
			return s.d.Identity.LinkTx(ctx, att.UserID, p.ID, c.Subject)
		case domain.PurposeTest:
			if err := s.d.Repo.MarkProviderTested(ctx, tenantID, p.ID, s.now()); err != nil {
				return err
			}
			s.event(ctx, "tenant.auth_provider_changed", "tested", uid("tenant_id", tenantID), uid("actor_user_id", att.UserID), uid("provider_id", p.ID))
			// The admin's session becomes one of this provider only when the account the
			// provider answered with is the admin's own: linked already, or same email in a
			// domain the company verified.
			userID, found, err := s.d.Identity.OIDCUserTx(ctx, p.ID, c.Subject)
			if err != nil {
				return err
			}
			if !found {
				ok, err := s.emailClaimable(ctx, tenantID, p, c)
				if err != nil || !ok {
					return err
				}
				u, exists, err := s.d.Identity.UserByEmailTx(ctx, c.Email)
				if err != nil || !exists || u.ID != att.UserID {
					return err
				}
				if err := s.d.Identity.LinkTx(ctx, u.ID, p.ID, c.Subject); err != nil {
					return err
				}
				userID = u.ID
			}
			if userID != att.UserID {
				return nil
			}
			sess, err := s.d.Identity.OpenSessionTx(ctx, userID, tenantID, p.ID, client)
			res.Session = sess
			return err
		}

		// Purpose login (spec 0022 §5.3).
		userID, found, err := s.d.Identity.OIDCUserTx(ctx, p.ID, c.Subject)
		if err != nil {
			return err
		}
		created := false
		if !found {
			claimable, err := s.emailClaimable(ctx, tenantID, p, c)
			if err != nil {
				return err
			}
			u, exists, err := s.d.Identity.UserByEmailTx(ctx, c.Email)
			if err != nil {
				return err
			}
			switch {
			case exists && !claimable:
				return &domain.LoginError{Code: domain.LoginAccountLinkRequired, Reason: "unverified_domain"}
			case !exists && !claimable:
				return &domain.LoginError{Code: domain.LoginNotProvisioned, Reason: "unverified_domain"}
			case exists:
				userID = u.ID
				if !u.EmailVerified {
					if err := s.d.Identity.ClaimUnconfirmedTx(ctx, u.ID); err != nil {
						return err
					}
				}
			default:
				if userID, err = s.d.Identity.CreateUserTx(ctx, NewUser{Email: c.Email, DisplayName: c.Name, Locale: c.Locale}); err != nil {
					return err
				}
				created = true
			}
			if err := s.d.Identity.LinkTx(ctx, userID, p.ID, c.Subject); err != nil {
				return err
			}
			s.event(ctx, "auth.sso_identity_linked", "ok", uid("tenant_id", tenantID), uid("user_id", userID), uid("provider_id", p.ID), slog.Bool("new_user", created))
		}
		if st.RequireGroup && mapped == "" {
			return &domain.LoginError{Code: domain.LoginNotProvisioned, Reason: "no_group"}
		}
		m, err := s.d.Tenancy.ProvisionTx(ctx, tenantID, userID, normEmail(c.Email), st, mapped)
		if err != nil {
			return err
		}
		if m.How == "none" {
			return &domain.LoginError{Code: domain.LoginNotProvisioned, Reason: "no_membership"}
		}
		if m.How != "member" {
			count(ctx, provisionedTotal, attribute.String("how", m.How))
			s.event(ctx, "auth.sso_user_provisioned", m.How, uid("tenant_id", tenantID), uid("user_id", userID), slog.String("role", m.Role))
		}
		if m.RoleKept {
			s.event(ctx, "tenant.member_role_mapped", "last_admin_kept", uid("tenant_id", tenantID), uid("user_id", userID))
		}
		sess, err := s.d.Identity.OpenSessionTx(ctx, userID, tenantID, p.ID, client)
		res.Session = sess
		if err == nil {
			s.event(ctx, "auth.sso_login", "ok", uid("tenant_id", tenantID), uid("user_id", userID), uid("provider_id", p.ID))
		}
		return err
	})
	return res, err
}

// emailClaimable reports whether the provider may vouch for the token's email: its
// domain is verified by this company, the provider does not say it is unverified, and a
// Workspace token comes from that same domain (spec 0022 §5.3).
func (s *Service) emailClaimable(ctx context.Context, tenantID uuid.UUID, p Provider, c Claims) (bool, error) {
	email := normEmail(c.Email)
	if email == "" {
		return false, nil
	}
	d, err := domain.EmailDomain(email)
	if err != nil {
		return false, nil
	}
	if c.EmailVerified != nil && !*c.EmailVerified {
		return false, nil
	}
	if p.Kind == domain.KindGoogleWorkspace && !strings.EqualFold(c.HostedDomain, d) {
		return false, nil
	}
	return s.d.Repo.DomainVerifiedHere(ctx, tenantID, d)
}

func normEmail(e string) string {
	n, err := domain.NormalizeEmail(e)
	if err != nil {
		return ""
	}
	return n
}

// MyLink is a provider of the active company and whether the person is linked to it.
type MyLink struct {
	LoginOption
	Linked bool
}

// MyLinks lists the active providers of the person's active company and which ones the
// person is linked to (profile, "Métodos de inicio de sesión").
func (s *Service) MyLinks(ctx context.Context) ([]MyLink, error) {
	if !s.d.Enabled {
		return []MyLink{}, nil
	}
	userID, tenantID, ok := s.d.Auth.Principal(ctx)
	if !ok || tenantID == uuid.Nil {
		return []MyLink{}, nil
	}
	out := []MyLink{}
	err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, tenantID), func(ctx context.Context) error {
		if _, member, err := s.d.Tenancy.MemberRoleTx(ctx, tenantID, userID); err != nil || !member {
			return err
		}
		ps, err := s.d.Repo.ListProviders(ctx, tenantID)
		if err != nil {
			return err
		}
		links, err := s.d.Identity.LinksTx(ctx, userID)
		if err != nil {
			return err
		}
		linked := make(map[uuid.UUID]bool, len(links))
		for _, l := range links {
			linked[l] = true
		}
		for _, p := range ps {
			if p.Status == domain.StatusActive {
				out = append(out, MyLink{LoginOption: LoginOption{ProviderID: p.ID, DisplayName: p.DisplayName, Kind: p.Kind}, Linked: linked[p.ID]})
			}
		}
		return nil
	})
	return out, err
}
