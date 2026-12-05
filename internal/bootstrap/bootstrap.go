// Package bootstrap is the composition root: it wires platform pieces and modules into
// one HTTP handler. It is the only package that knows every module.
package bootstrap

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/httpx/health"
)

// Build returns the API handler for cfg.
func Build(_ context.Context, _ config.Config, pool *pgxpool.Pool, logger *slog.Logger) (http.Handler, error) {
	ping := func(ctx context.Context) error { return db.Ping(ctx, pool) }
	return NewRouter(logger, ping, auth.Anonymous{}), nil
}

// NewRouter assembles middlewares, the public probes and the authenticated API.
// mounts register module routes inside the authenticated group.
func NewRouter(logger *slog.Logger, ping health.Pinger, authn auth.Authenticator, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog(logger), httpx.Recoverer(logger))

	health.HandlerFromMux(health.NewStrictHandlerWithOptions(health.NewProbes(ping), nil, health.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
		ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(logger),
	}), r)

	r.Group(func(r chi.Router) {
		r.Use(auth.Middleware(authn))
		for _, mount := range mounts {
			mount(r)
		}
	})
	return r
}
