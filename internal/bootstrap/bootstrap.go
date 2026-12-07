// Package bootstrap is the composition root: it wires platform pieces and modules into
// one HTTP handler. It is the only package that knows every module.
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/httpx/health"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/observability"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// Infra are the shared clients the API needs.
type Infra struct {
	// Valkey holds the rate limit counters; nil disables the rate limits (development
	// without VALKEY_URL).
	Valkey *redis.Client
	// Jobs enqueues jobs in the use case transactions (insert-only in the api role).
	Jobs *jobs.Client
}

// Build returns the API handler for cfg. In development it creates or completes the
// development user (dev@omni.local, DEV_USER_PASSWORD), admin of "Empresa demo". If no
// company exists yet it logs the installation code of /setup (spec 0004).
func Build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, infra Infra, logger *slog.Logger) (http.Handler, error) {
	rdb := infra.Valkey
	limiter := ratelimit.NewKeyedLimiter(rdb, cfg.RateLimitKey, rateLimits(), logger)
	deps := identity.Deps{
		Pool: pool, Logger: logger, Auth: cfg.Auth, TrustedProxies: cfg.TrustedProxies, LogKey: cfg.RateLimitKey,
		Limiter: limiter,
	}
	if infra.Jobs != nil {
		deps.Jobs = infra.Jobs
	}
	ident := identity.New(deps)
	tdeps := tenancy.Deps{
		Pool: pool, Logger: logger, Auth: cfg.Auth, Identity: ident, TrustedProxies: cfg.TrustedProxies,
		LogKey: cfg.RateLimitKey, Limiter: limiter,
	}
	if infra.Jobs != nil {
		tdeps.Jobs = infra.Jobs
	}
	ten := tenancy.New(tdeps)
	if cfg.IsDevelopment() {
		devID, err := ident.EnsureDevUser(ctx)
		if err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
		if err := ten.EnsureDevTenant(ctx, devID); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
		logger.InfoContext(ctx, "development user ready", slog.String("email", identity.DevUserEmail))
	}
	if err := ten.LogSetupCodeIfPending(ctx); err != nil {
		return nil, fmt.Errorf("bootstrap: %w", err)
	}
	ping := func(ctx context.Context) error { return db.Ping(ctx, pool) }
	var rateLimit func(http.Handler) http.Handler
	if rdb != nil && cfg.RateLimitIPPerMinute > 0 {
		ipLimiter := ratelimit.NewIPLimiter(rdb, cfg.RateLimitKey, "ip", cfg.RateLimitIPPerMinute)
		rateLimit = httpx.RateLimit(ipLimiter, "ip", cfg.TrustedProxies, logger)
	}
	protect := csrf.Protect(cfg.Auth.Secret, cfg.Auth.PublicOrigin(), PublicAuthRoute, logger)
	return NewRouter(logger, ping, API{
		Authn:     ident.Authenticator(),
		RateLimit: rateLimit,
		AfterAuth: []func(http.Handler) http.Handler{ident.ClearInvalidSessionCookies},
		CSRF:      protect,
		AfterCSRF: []func(http.Handler) http.Handler{ten.Middleware()},
	}, ident.Mount, ten.Mount), nil
}

// rateLimits are the policies of every module, for one keyed limiter.
func rateLimits() map[string]ratelimit.Limit {
	all := identity.RateLimits()
	for k, v := range tenancy.RateLimits() {
		all[k] = v
	}
	return all
}

// publicAuthRoutes work without a session (sign-up, login, the email links, the
// invitation page, the first-admin setup): the CSRF check only verifies their Origin. An
// explicit list, not a prefix, so a new route under /api/v1/auth/ or /api/v1/invitations/
// (logout, accepting with a session…) keeps the full check unless added here.
// TestPublicAuthRoute_CoversTheContract fails when the contract gains such a route.
var publicAuthRoutes = map[string]bool{
	"/api/v1/auth/signup":                    true,
	"/api/v1/auth/email-verification":        true,
	"/api/v1/auth/email-verification/resend": true,
	"/api/v1/auth/login":                     true,
	"/api/v1/auth/password/forgot":           true,
	"/api/v1/auth/password/reset":            true,
	// Spec 0004: the invitation page without a session and the first-admin setup.
	"/api/v1/invitations/preview":    true,
	"/api/v1/invitations/accept-new": true,
	"/api/v1/setup":                  true,
}

// PublicAuthRoute reports whether r is a POST to one of publicAuthRoutes.
func PublicAuthRoute(r *http.Request) bool {
	return r.Method == http.MethodPost && publicAuthRoutes[r.URL.Path]
}

// Workers returns the jobs configuration of the worker and all roles: the workers and
// periodic jobs of every module, on the default queues. identity and tenancy send their
// emails with SMTP (cfg.SMTP).
func Workers(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger) (jobs.Config, error) {
	sender, err := mail.NewSMTPSender(cfg.SMTP)
	if err != nil {
		return jobs.Config{}, fmt.Errorf("bootstrap: %w", err)
	}
	ws := jobs.NewWorkers()
	ident := identity.New(identity.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, LogKey: cfg.RateLimitKey, Mail: sender})
	ident.AddWorkers(ws)
	tenancy.New(tenancy.Deps{Pool: pool, Logger: logger, Auth: cfg.Auth, Identity: ident, LogKey: cfg.RateLimitKey, Mail: sender}).AddWorkers(ws)
	return jobs.Config{Logger: logger, Workers: ws, Queues: jobs.DefaultQueues(), PeriodicJobs: identity.PeriodicJobs()}, nil
}

// API configures the middlewares of the API group, in the order they run:
// RateLimit (nil = none), authentication with Authn, then the others in AfterAuth order,
// CSRF (nil = none), which need the principal, and AfterCSRF (the company of the
// session: a request rejected by CSRF never reaches the database for it).
type API struct {
	Authn     auth.Authenticator
	RateLimit func(http.Handler) http.Handler
	AfterAuth []func(http.Handler) http.Handler
	CSRF      func(http.Handler) http.Handler
	AfterCSRF []func(http.Handler) http.Handler
}

// NewRouter assembles middlewares, the public probes and the authenticated API.
// mounts register module routes inside the API group, behind the API middlewares. The
// probes are never rate limited.
func NewRouter(logger *slog.Logger, ping health.Pinger, api API, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	// The access log runs inside the request span, so its line carries trace_id.
	r.Use(httpx.RequestID, observability.HTTPMiddleware(), httpx.AccessLog(logger), httpx.Recoverer(logger),
		httpx.SecurityHeaders)
	r.NotFound(httpx.NotFoundHandler(logger))
	r.MethodNotAllowed(httpx.MethodNotAllowedHandler(logger))

	health.HandlerWithOptions(health.NewStrictHandlerWithOptions(health.NewProbes(ping), nil, health.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
		ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(logger),
	}), health.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})

	r.Group(func(r chi.Router) {
		if api.RateLimit != nil {
			r.Use(api.RateLimit)
		}
		r.Use(auth.Middleware(api.Authn, logger))
		r.Use(api.AfterAuth...)
		if api.CSRF != nil {
			r.Use(api.CSRF)
		}
		r.Use(api.AfterCSRF...)
		for _, mount := range mounts {
			mount(r)
		}
	})
	return r
}
