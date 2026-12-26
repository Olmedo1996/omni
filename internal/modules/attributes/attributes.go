// Package attributes is the public API of the custom attributes module (spec 0038): the
// definitions of the extra fields of contacts and conversations. The values live on the contact
// and the conversation; those modules check them through Checker. Other modules import only this
// package.
package attributes

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	attrhttp "github.com/Olmedo1996/omni/internal/modules/attributes/adapters/http"
	ajobs "github.com/Olmedo1996/omni/internal/modules/attributes/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/attributes/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/attributes/app"
	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Model is what an attribute describes.
type Model = domain.Model

// The models.
const (
	ModelContact      = domain.ModelContact
	ModelConversation = domain.ModelConversation
)

// Values reads and cleans the stored values of a model, in the transaction of ctx. Bootstrap
// implements it over contacts and conversations.
type Values interface {
	Count(ctx context.Context, model Model, key string) (int64, error)
	CountOptions(ctx context.Context, model Model, key string, options []string) (int64, error)
	Purge(ctx context.Context, model Model, key string, limit int) (int64, error)
	// InboxExists reports whether the inbox belongs to the company of ctx (spec 0053).
	InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error)
}

// Deps are what the module needs. Jobs is nil in a process that only runs workers.
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Tenancy *tenancy.Module
	Values  Values
	Jobs    ajobs.Inserter
	Clock   clock.Clock
}

// Module wires the use cases and adapters of custom attributes.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Tenants: d.Tenancy, Values: valuesAdapter{d.Values}, Enqueuer: ajobs.Enqueuer{Jobs: d.Jobs},
		Publisher: publisher{}, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the attributes HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(attrhttp.BodyLimit)
		attrhttp.HandlerWithOptions(attrhttp.NewStrictHandlerWithOptions(
			attrhttp.NewServer(m.svc), nil, attrhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), attrhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the cleaning of the values of deleted attributes.
func (m *Module) AddWorkers(ws *jobs.Workers) { ajobs.AddWorkers(ws, m.svc) }

// Checker checks changes of values for contacts and conversations (spec 0038 §5.4).
func (m *Module) Checker() customattrs.Checker { return m.svc }

// Types gives the types of the attributes to the filter of lists.
func (m *Module) Types() customattrs.Types { return m.svc }

// authAdapter is the app.Authorizer over the tenancy module.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Authorize(ctx context.Context, p app.Perm) (app.Actor, error) {
	perm := tenancy.PermContactsRead
	if p == app.PermManage {
		perm = tenancy.PermAttributesManage
	}
	mb, err := tenancy.Authorize(ctx, perm) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: mb.TenantID, UserID: mb.UserID}, nil
}

type valuesAdapter struct{ v Values }

var _ app.Values = valuesAdapter{}

func (a valuesAdapter) Count(ctx context.Context, model domain.Model, key string) (int64, error) {
	return a.v.Count(ctx, model, key)
}

func (a valuesAdapter) CountOptions(ctx context.Context, model domain.Model, key string, options []string) (int64, error) {
	return a.v.CountOptions(ctx, model, key, options)
}

func (a valuesAdapter) Purge(ctx context.Context, model domain.Model, key string, limit int) (int64, error) {
	return a.v.Purge(ctx, model, key, limit)
}

func (a valuesAdapter) InboxExists(ctx context.Context, inbox uuid.UUID) (bool, error) {
	return a.v.InboxExists(ctx, inbox)
}

// publisher announces attributes.changed to every member of the company of ctx when the
// transaction commits.
type publisher struct{}

func (publisher) AttributesChanged(ctx context.Context) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{Type: realtime.AttributesChanged, TenantID: tenant})
}

// RateLimits are the rate limit policies of spec 0038 §7: changing values, 60 per minute and
// person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{customattrs.RatePolicy: {Rate: 60, Period: time.Minute}}
}
