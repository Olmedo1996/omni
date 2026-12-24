// Package sso is the public API of the sso module (spec 0022): each company signs its
// people in with its own OpenID Connect provider (Google Workspace, Microsoft Entra ID,
// Keycloak, Okta or any OIDC), creates their accounts on first login from its verified
// email domains, and can require its provider ("SSO only"). Other modules import only
// this package.
package sso

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/sso/adapters/dns"
	ssohttp "github.com/Olmedo1996/omni/internal/modules/sso/adapters/http"
	ssojobs "github.com/Olmedo1996/omni/internal/modules/sso/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/sso/adapters/oidc"
	"github.com/Olmedo1996/omni/internal/modules/sso/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// RateLimiter is the keyed limiter of the module's policies (*ratelimit.KeyedLimiter).
type RateLimiter = app.RateLimiter

// Keyring seals the client secrets and PKCE verifiers (*credcrypt.Keyring).
type Keyring = app.Keyring

// Deps are what the module needs from the process.
type Deps struct {
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	Identity *identity.Module
	Tenancy  *tenancy.Module
	// Keyring may be nil (no CREDENTIALS_KEYS): providers cannot be added then.
	Keyring Keyring
	Limiter RateLimiter
	Clock   clock.Clock
	// PublicURL is APP_PUBLIC_URL.
	PublicURL string
	// Enabled is SSO_ENABLED; Development is APP_ENV=development.
	Enabled, Development bool
	// AllowPrivateNetwork is OIDC_ALLOW_PRIVATE_NETWORK.
	AllowPrivateNetwork bool
	// OIDC and DNS replace the network adapters in tests.
	OIDC app.OIDC
	DNS  app.DNS
}

// Module wires the sso use cases and adapters.
type Module struct {
	svc  *app.Service
	deps Deps
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.OIDC == nil {
		d.OIDC = oidc.New(oidc.Options{AllowPrivate: d.AllowPrivateNetwork, AllowHTTP: d.Development})
	}
	if d.DNS == nil {
		d.DNS = dns.New()
	}
	var kr app.Keyring
	if d.Keyring != nil {
		kr = d.Keyring
	}
	var lim app.RateLimiter
	if d.Limiter != nil {
		lim = d.Limiter
	}
	return &Module{deps: d, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, OIDC: d.OIDC, DNS: d.DNS,
		Keyring: kr, Identity: identityAdapter{d.Identity}, Tenancy: tenancyAdapter{d.Tenancy}, Limiter: lim,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger, PublicURL: d.PublicURL, Development: d.Development,
		Enabled: d.Enabled,
	})}
}

// RateLimits are the module's keyed policies (spec 0022 §7).
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		app.PolicyDiscoverIP: {Rate: 30, Period: 15 * time.Minute},
		app.PolicyStartIP:    {Rate: 30, Period: 15 * time.Minute},
	}
}

// SignupNeedsSSO reports whether email belongs to a company that signs its people in with
// its own provider. identity.SetSignupGuard takes it.
func (m *Module) SignupNeedsSSO(ctx context.Context, email string) (bool, error) {
	return m.svc.SignupNeedsSSO(ctx, email)
}

// MFARequiredBy returns the companies of a person that require two-step sign-in (spec
// 0036). identity.SetMFAPolicy takes it.
func (m *Module) MFARequiredBy(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.MFARequiredBy(ctx, userID)
}

// Middleware denies every action on the active company when the company requires its
// provider and the session was not opened by it (403 sso_required with meta.start_url).
// Mount it after tenancy's middleware. Requests that do not act on the company still
// work, so the web can send the person to the company's sign-in page.
func (m *Module) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mem, ok := tenancy.MemberFrom(r.Context())
			p, signedIn := auth.PrincipalFrom(r.Context())
			// Spec 0043: a company API key is no person: neither two-step sign-in nor the
			// company's provider applies to it.
			if !ok || !signedIn || p.IsAPIKey() {
				next.ServeHTTP(w, r)
				return
			}
			// Spec 0036: a company that requires two-step sign-in denies its actions to a password
			// session of someone without it; the person can still reach their profile to set it up.
			needs, err := m.svc.NeedsMFA(r.Context(), mem.TenantID, sessionOf(p))
			if err != nil {
				httpx.WriteError(w, r, m.deps.Logger, httpx.ServiceUnavailable(err))
				return
			}
			if needs {
				e := httpx.NewError(http.StatusForbidden, "mfa_enrollment_required", "Your company requires two-step sign-in. Set it up in your profile.")
				r = r.WithContext(tenancy.WithAccessDenied(r.Context(), e))
				next.ServeHTTP(w, r)
				return
			}
			if !m.deps.Enabled {
				next.ServeHTTP(w, r)
				return
			}
			allowed, err := m.svc.Allows(r.Context(), mem.TenantID, string(mem.Role), sessionOf(p))
			if err != nil {
				httpx.WriteError(w, r, m.deps.Logger, httpx.ServiceUnavailable(err))
				return
			}
			if !allowed {
				e := httpx.NewError(http.StatusForbidden, "sso_required", "Your company requires signing in with its own provider.")
				e.Meta = map[string]string{"start_url": "/login/sso/" + mem.TenantID.String()}
				r = r.WithContext(tenancy.WithAccessDenied(r.Context(), e))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func sessionOf(p auth.Principal) domain.Session {
	s := domain.Session{OIDC: p.AuthMethod == identity.AuthOIDC, AuthenticatedAt: p.AuthenticatedAt, MFAEnabled: p.MFAEnabled}
	if p.AuthTenantID != uuid.Nil {
		s.TenantID = p.AuthTenantID.String()
	}
	return s
}

// Mount registers the sso HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(ssohttp.BodyLimit, ssohttp.RequestInfo(func(req *http.Request) app.Client {
			c := m.deps.Identity.ClientOf(req)
			return app.Client{UserAgent: c.UserAgent, IP: c.IP}
		}))
		srv := ssohttp.NewServer(m.svc, func(w http.ResponseWriter, s app.Session) {
			m.deps.Identity.SetSessionCookie(w, identity.SSOSession{SessionID: s.ID, Token: s.Token})
		})
		ssohttp.HandlerWithOptions(ssohttp.NewStrictHandlerWithOptions(srv, nil, ssohttp.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
			ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.deps.Logger),
		}), ssohttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the module's job workers.
func (m *Module) AddWorkers(ws *jobs.Workers) {
	ssojobs.AddCleanupWorker(ws, m.svc, m.deps.Logger)
	ssojobs.AddReencryptWorker(ws, m.svc, m.deps.Logger)
}

// PeriodicJobs are the module's scheduled jobs: the hourly cleanup of login attempts and
// the daily re-encryption of client secrets sealed with an old key (spec 0023 §4).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{ssojobs.CleanupPeriodicJob(), ssojobs.ReencryptPeriodicJob()}
}
