package identity

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	identityhttp "github.com/Olmedo1996/omni/internal/modules/identity/adapters/http"
	identityjobs "github.com/Olmedo1996/omni/internal/modules/identity/adapters/jobs"
	identitymail "github.com/Olmedo1996/omni/internal/modules/identity/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/qr"
	identitywebauthn "github.com/Olmedo1996/omni/internal/modules/identity/adapters/webauthn"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// hashMaxWait is how long a request waits for a free Argon2id slot before 503.
const hashMaxWait = 5 * time.Second

// RateLimiter is the keyed limiter of the module's policies (*ratelimit.KeyedLimiter).
type RateLimiter = app.RateLimiter

// Deps are what the module needs from the process.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Auth   config.Auth
	// TrustedProxies are the proxies whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	// Limiter applies RateLimits().
	Limiter RateLimiter
	// LogKey is the HMAC key of client IPs in security logs (RATE_LIMIT_KEY).
	LogKey []byte
	// Jobs enqueues the email jobs in the use case transaction (an insert-only client in
	// the api role). Required by the api and all roles.
	Jobs identityjobs.Inserter
	// Mail sends the emails. Required by the worker and all roles.
	Mail mail.Sender
	// Clock defaults to the system clock.
	Clock clock.Clock
	// Keyring seals the secrets of two-step sign-in (spec 0036). May be nil: setting it up
	// then answers 503.
	Keyring Keyring
}

// Keyring seals the TOTP secrets (*credcrypt.Keyring).
type Keyring = app.Keyring

// Module wires the identity use cases and adapters.
type Module struct {
	svc     *app.Service
	cookies identityhttp.Cookies
	deps    Deps
}

type randomTokens struct{}

func (randomTokens) New() (string, []byte, error) { return crypto.NewToken() }
func (randomTokens) Hash(t string) []byte         { return crypto.HashToken(t) }

// New builds the module. The dummy hash of unknown emails is computed on first use.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Limiter == nil {
		d.Limiter = ratelimit.NewKeyedLimiter(nil, nil, RateLimits(), d.Logger) // allows everything
	}
	hasher := crypto.NewHasher(max(d.Auth.HashConcurrency, 1), hashMaxWait)
	dummyHash := sync.OnceValue(func() string {
		dummy, _, _ := crypto.NewToken()
		return crypto.HashWith(dummy, crypto.DefaultParams)
	})
	svc := app.NewService(app.Deps{
		Tx:              tx.NewRunner(d.Pool, d.Logger),
		Users:           postgres.Users{},
		Identities:      postgres.Identities{},
		Sessions:        postgres.Sessions{},
		Tokens:          postgres.Tokens{},
		Hasher:          hasher,
		Limiter:         d.Limiter,
		Random:          randomTokens{},
		Enqueuer:        identityjobs.Enqueuer{Jobs: d.Jobs},
		Mailer:          identitymail.Mailer{Sender: d.Mail},
		Clock:           d.Clock,
		IDs:             id.Random{},
		Logger:          d.Logger,
		DummyHash:       dummyHash,
		SignupEnabled:   d.Auth.SignupEnabled,
		PublicURL:       strings.TrimSuffix(d.Auth.PublicOrigin(), "/"),
		DevUserPassword: d.Auth.DevUserPassword,
		LogKey:          d.LogKey,
		MFA:             postgres.MFA{},
		QR:              qr.SVG,
		Passkeys:        postgres.Passkeys{},
		WebAuthn:        ceremonies(d),
	})
	if d.Keyring != nil {
		svc.SetKeyring(d.Keyring)
	}
	return &Module{svc: svc, cookies: identityhttp.Cookies{Secure: d.Auth.SecureCookies(), Secret: d.Auth.Secret}, deps: d}
}

// ceremonies binds the passkeys to the dashboard address (spec 0046, ADR-0050); nil
// without one, and the passkey use cases answer that they are unavailable.
func ceremonies(d Deps) app.WebAuthn {
	c, err := identitywebauthn.New(d.Auth.PublicURL)
	if err != nil || c == nil {
		if err != nil && d.Logger != nil {
			d.Logger.Warn("passkeys unavailable", "err", err)
		}
		return nil
	}
	return c
}

// Authenticator authenticates requests by their session cookie.
func (m *Module) Authenticator() auth.Authenticator { return SessionAuthenticator{m: m} }

// ClearInvalidSessionCookies runs after authentication: a request that brought a
// session cookie but has no principal (revoked, expired or unknown session) gets
// cookies that delete it, whatever module answers (spec 0003 §4).
func (m *Module) ClearInvalidSessionCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.PrincipalFrom(r.Context()); !ok && m.cookies.SessionToken(r) != "" {
			m.cookies.Clear(w)
		}
		next.ServeHTTP(w, r)
	})
}

// Mount registers the identity HTTP routes on r.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(identityhttp.RequestInfo(m.deps.TrustedProxies, m.cookies.DeviceName()))
		identityhttp.HandlerWithOptions(identityhttp.NewStrictHandlerWithOptions(
			identityhttp.NewServer(m.svc, m.cookies), nil, identityhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.deps.Logger),
			}), identityhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the module's job workers (worker and all roles).
func (m *Module) AddWorkers(ws *jobs.Workers) {
	identityjobs.AddEmailWorkers(ws, m.svc)
	identityjobs.AddCleanupWorker(ws, m.svc, m.deps.Logger)
}

// PeriodicJobs are the module's scheduled jobs: the daily cleanup of sessions and
// tokens.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{identityjobs.CleanupPeriodicJob()}
}

// EnsureDevUser creates or completes dev@omni.local with DEV_USER_PASSWORD and returns
// its id (tenancy makes it the admin of the demo company).
// DEVELOPMENT ONLY: bootstrap calls it only when APP_ENV=development.
func (m *Module) EnsureDevUser(ctx context.Context) (uuid.UUID, error) {
	u, err := m.svc.EnsureDevUser(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("identity: dev user: %w", err)
	}
	return u.ID, nil
}
