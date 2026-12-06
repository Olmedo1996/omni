package identity

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	identityhttp "github.com/Olmedo1996/omni/internal/modules/identity/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
)

// Module wires the identity use cases and adapters.
type Module struct {
	getMe     *app.GetMe
	ensureDev *app.EnsureDevUser
	logger    *slog.Logger
}

// New builds the module over the database pool.
func New(pool *pgxpool.Pool, logger *slog.Logger) *Module {
	users := postgres.NewUsers(pool)
	return &Module{
		getMe:     app.NewGetMe(users),
		ensureDev: app.NewEnsureDevUser(users, id.Random{}),
		logger:    logger,
	}
}

// Mount registers the identity HTTP routes on r.
func (m *Module) Mount(r chi.Router) {
	identityhttp.HandlerWithOptions(identityhttp.NewStrictHandlerWithOptions(
		identityhttp.NewServer(m.getMe), nil, identityhttp.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
			ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
		}), identityhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
}

// EnsureDevUser creates or finds the development user and returns its id.
// DEVELOPMENT ONLY: bootstrap calls it only when APP_ENV=development.
func (m *Module) EnsureDevUser(ctx context.Context) (uuid.UUID, error) {
	u, err := m.ensureDev.Execute(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("identity: %w", err)
	}
	return u.ID, nil
}
