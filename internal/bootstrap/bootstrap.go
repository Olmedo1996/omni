// Package bootstrap is the composition root: it wires platform pieces and modules into
// one HTTP handler. It is the only package that knows every module.
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/httpx/health"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/observability"
)

// Build returns the API handler for cfg. limiter is the general rate limit per IP of
// /api/v1; nil disables it (no Valkey in development, or RATE_LIMIT_IP_PER_MINUTE=0).
func Build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, limiter httpx.RateLimiter, logger *slog.Logger) (http.Handler, error) {
	ident := identity.New(pool, logger)
	authn, err := SelectAuthenticator(ctx, cfg, ident, logger)
	if err != nil {
		return nil, err
	}
	ping := func(ctx context.Context) error { return db.Ping(ctx, pool) }
	var rateLimit func(http.Handler) http.Handler
	if limiter != nil {
		rateLimit = httpx.RateLimit(limiter, "ip", cfg.TrustedProxies, logger)
	}
	protect := csrf.Protect(cfg.Auth.Secret, cfg.Auth.PublicOrigin(), PublicAuthRoute, logger)
	return NewRouter(logger, ping, API{Authn: authn, RateLimit: rateLimit, CSRF: protect}, ident.Mount), nil
}

// PublicAuthRoute reports the routes that work without a session (sign-up, login, the
// email links): the CSRF check only verifies their Origin. Logout is not one of them.
func PublicAuthRoute(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, "/api/v1/auth/") && p != "/api/v1/auth/logout"
}

// Workers returns the job workers of every module, for the worker and all roles. Each
// module adds its own with jobs.AddWorker; spec 0002 has none, and then the worker
// process waits without working queues.
func Workers() *jobs.Workers {
	return jobs.NewWorkers()
}

// DevUserEnsurer creates or finds the development user.
type DevUserEnsurer interface {
	EnsureDevUser(ctx context.Context) (uuid.UUID, error)
}

// SelectAuthenticator returns the development authenticator only when APP_ENV is
// exactly development; any other environment gets Anonymous and no development user
// is created. Spec 0003 adds the session authenticator.
func SelectAuthenticator(ctx context.Context, cfg config.Config, dev DevUserEnsurer, logger *slog.Logger) (auth.Authenticator, error) {
	if !cfg.IsDevelopment() {
		return auth.Anonymous{}, nil
	}
	uid, err := dev.EnsureDevUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: dev user: %w", err)
	}
	logger.WarnContext(ctx, "dev authenticator enabled: every request is the development user",
		slog.String("email", identity.DevUserEmail))
	return identity.DevAuthenticator{UserID: uid}, nil
}

// API configures the middlewares of the API group, in the order they run:
// RateLimit (nil = none), authentication with Authn, then the others in AfterAuth order
// and CSRF (nil = none), which need the principal.
type API struct {
	Authn     auth.Authenticator
	RateLimit func(http.Handler) http.Handler
	AfterAuth []func(http.Handler) http.Handler
	CSRF      func(http.Handler) http.Handler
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
		for _, mount := range mounts {
			mount(r)
		}
	})
	return r
}
