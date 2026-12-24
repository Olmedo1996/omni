// Package apikeys is the public API of the company API keys module (spec 0043): administrators
// create, list and revoke keys, and an integration calls the API with
// `Authorization: Bearer omni_…` instead of a session. Other modules import only this package.
package apikeys

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	apihttp "github.com/Olmedo1996/omni/internal/modules/apikeys/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/app"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/domain"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// RateLimitPolicy is the per-key limit of spec 0043 §5.4.
const RateLimitPolicy = "api_key"

// RateLimits are the limits of the module, keyed by policy.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{RateLimitPolicy: {Rate: 600, Period: time.Minute}}
}

// Deps are what the module needs.
type Deps struct {
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	Identity *identity.Module
	// Limiter applies the per-key limit; nil allows everything (tests).
	Limiter *ratelimit.KeyedLimiter
	Clock   clock.Clock
}

// Module wires the use cases and adapters of API keys.
type Module struct {
	svc     *app.Service
	logger  *slog.Logger
	limiter *ratelimit.KeyedLimiter
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, limiter: d.Limiter, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Accounts: accounts{d.Identity}, Clock: d.Clock, IDs: id.Random{}, Random: rand.Reader, Logger: d.Logger,
	})}
}

// Mount registers the API keys routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		apihttp.HandlerWithOptions(apihttp.NewStrictHandlerWithOptions(
			apihttp.NewServer(m.svc), nil, apihttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), apihttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// Authenticator finds the key of the Authorization header. A request without our Bearer key
// is not its business (ok=false) and the next authenticator tries; a key that does not work
// is ok=false too, and Gate answers it 401 invalid_api_key.
func (m *Module) Authenticator() auth.Authenticator { return authenticator{m} }

type authenticator struct{ m *Module }

func (a authenticator) Authenticate(r *http.Request) (auth.Principal, bool, error) {
	raw := domain.FromHeader(r.Header.Get("Authorization"))
	if raw == "" {
		return auth.Principal{}, false, nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), db.PingTimeout)
	defer cancel()
	f, err := a.m.svc.Authenticate(ctx, raw)
	switch {
	case errors.Is(err, domain.ErrInvalidKey):
		return auth.Principal{}, false, nil
	case err != nil:
		return auth.Principal{}, false, err
	}
	return auth.Principal{
		UserID: f.UserID, ActiveTenantID: f.TenantID, AuthMethod: auth.MethodAPIKey,
		APIKeyID: f.KeyID, APIKeyReadOnly: f.ReadOnly,
	}, true, nil
}

// Paths a key may use (spec 0043 §3). Below them, the permissions of tenancy.Authorize still
// decide; the AI, the copilot and everything else answer 403.
var (
	keyReadPaths  = []string{"/api/v1/inboxes", "/api/v1/teams", "/api/v1/tenant", "/api/v1/replies", "/api/v1/attributes", "/api/v1/search", "/api/v1/me"}
	keyWritePaths = []string{"/api/v1/conversations", "/api/v1/contacts", "/api/v1/attachments"}
	keyDenied     = []string{"/ai", "/copilot"}
)

func under(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(path, p+"?") {
			return true
		}
	}
	return false
}

func safe(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// Gate answers what a key may not do: 401 invalid_api_key for a key that does not work,
// 403 for a path keys never use, 403 read_only_key for a write of a read-only key and 429
// past the per-key limit. Mount it after authentication.
func (m *Module) Gate() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.PrincipalFrom(r.Context())
			if !ok || !p.IsAPIKey() {
				if domain.FromHeader(r.Header.Get("Authorization")) != "" {
					httpx.WriteError(w, r, m.logger, httpx.NewError(http.StatusUnauthorized, "invalid_api_key", "The API key is not valid."))
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			path := r.URL.Path
			denied := false
			for _, d := range keyDenied {
				if strings.Contains(path, d+"/") || strings.HasSuffix(path, d) {
					denied = true
				}
			}
			reads := under(path, keyReadPaths) && safe(r.Method)
			if denied || (!reads && !under(path, keyWritePaths)) {
				httpx.WriteError(w, r, m.logger, httpx.Forbidden())
				return
			}
			if p.APIKeyReadOnly && !safe(r.Method) {
				httpx.WriteError(w, r, m.logger, httpx.NewError(http.StatusForbidden, "read_only_key", "This API key may only read."))
				return
			}
			if m.limiter != nil {
				if allowed, retry := m.limiter.Allow(r.Context(), RateLimitPolicy, p.APIKeyID.String()); !allowed {
					httpx.WriteError(w, r, m.logger, httpx.RateLimited(retry))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// accounts adapts the identity module.
type accounts struct{ id *identity.Module }

func (a accounts) CreateServiceUserTx(ctx context.Context, keyID uuid.UUID, name string) (uuid.UUID, error) {
	return a.id.CreateServiceUserTx(ctx, keyID, name)
}

func (a accounts) NamesTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	users, err := a.id.UsersByIDsTx(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(users))
	for id, u := range users {
		out[id] = u.DisplayName
	}
	return out, nil
}

// authAdapter checks integrations.manage (spec 0043 §3).
type authAdapter struct{}

func (authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermIntegrationsManage)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}
