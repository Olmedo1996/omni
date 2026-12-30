// Package catalog is the public API of the catalog and orders module (spec 0067): the
// company's products and currency, and orders of a conversation that are sent with their
// summary and marked paid. Other modules import only this package.
package catalog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	chttp "github.com/Olmedo1996/omni/internal/modules/catalog/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Webhooks is the outgoing webhooks of spec 0043 (webhooks.Publisher).
type Webhooks = app.Webhooks

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Clock         clock.Clock
	Conversations *conversations.Module
	Webhooks      Webhooks
	// Keyring seals the keys of Mercado Pago and Stripe; without it they cannot be connected.
	Keyring *credcrypt.Keyring
	// PublicBaseURL is where the providers send their notices (config WebhookBaseURL).
	PublicBaseURL string
	// MercadoPagoBaseURL and StripeBaseURL point at a fake (empty: the real APIs).
	MercadoPagoBaseURL, StripeBaseURL string
	// HTTP calls the providers; a client with a timeout when nil.
	HTTP *http.Client
}

// Module wires the use cases and adapters of the catalog.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	ad := app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Conversations: conversationsAdapter{m: d.Conversations}, Webhooks: d.Webhooks,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
		Payments: postgres.Repo{}, PublicBaseURL: d.PublicBaseURL,
	}
	if d.Keyring != nil {
		ad.Keyring = d.Keyring
		ad.Gateway = payments.New(d.HTTP, d.MercadoPagoBaseURL, d.StripeBaseURL)
	}
	return &Module{logger: d.Logger, svc: app.NewService(ad)}
}

// maxNotice bounds the body of a provider's notice.
const maxNotice = 64 << 10

// MountPublic registers the providers' notices (POST /webhooks/payments/{provider}/{token})
// and the page where the customer lands after paying, without a session: the token and the
// signature protect the notices.
func (m *Module) MountPublic(r chi.Router) {
	r.Post("/webhooks/payments/{provider}/{token}", m.notice)
	r.Get(app.ReturnPath, thanks)
}

func (m *Module) notice(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotice+1))
	if err != nil || len(body) > maxNotice {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	err = m.svc.HandleNotice(r.Context(), chi.URLParam(r, "provider"), chi.URLParam(r, "token"),
		app.NoticeRequest{Header: r.Header, Query: r.URL.Query(), Body: body})
	switch {
	case err == nil, errors.Is(err, app.ErrBadSignature):
		// A notice that is not signed changes nothing; answering 200 tells its sender nothing.
		w.WriteHeader(http.StatusOK)
	case errors.Is(err, domain.ErrNotFound):
		http.NotFound(w, r)
	default:
		// The provider sends it again later.
		m.logger.WarnContext(r.Context(), "catalog: payment notice failed", "provider", chi.URLParam(r, "provider"), "error", err.Error())
		http.Error(w, "try later", http.StatusServiceUnavailable)
	}
}

const thanksPage = `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Pago</title><style>body{font-family:system-ui,sans-serif;max-width:30rem;margin:5rem auto;padding:0 1rem;text-align:center}</style></head>
<body><h1>Listo</h1><p>Puedes volver a la conversación. Te avisaremos ahí cuando recibamos el pago.</p>
<p lang="en">You can go back to the conversation. We will let you know there once the payment arrives.</p></body></html>`

func thanks(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	_, _ = io.WriteString(w, thanksPage)
}

// Mount registers the routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		chttp.HandlerWithOptions(chttp.NewStrictHandlerWithOptions(
			chttp.NewServer(m.svc), nil, chttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), chttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// authAdapter checks the permissions of spec 0067 §3.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, ManagesOrders: m.Can(tenancy.PermOrdersManage)}, nil
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Write(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsWrite)
}

func (a authAdapter) ManageCatalog(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermCatalogManage)
}

// conversationsAdapter adapts the conversations module to the orders.
type conversationsAdapter struct{ m *conversations.Module }

func (c conversationsAdapter) Visible(ctx context.Context, id uuid.UUID) (app.Conversation, bool, error) {
	conv, ok, err := c.m.Visible(ctx, id)
	if err != nil || !ok {
		return app.Conversation{}, ok, err
	}
	return app.Conversation{ID: conv.ID, ContactID: conv.ContactID, InboxID: conv.InboxID}, true, nil
}

func (c conversationsAdapter) Info(ctx context.Context, id uuid.UUID) (app.Conversation, error) {
	inbox, contact, err := c.m.InboxAndContact(ctx, id)
	if err != nil {
		return app.Conversation{}, err
	}
	return app.Conversation{ID: id, ContactID: contact, InboxID: inbox}, nil
}

func (c conversationsAdapter) SendOrder(ctx context.Context, conversation uuid.UUID, text, clientID string) (uuid.UUID, string, error) {
	return c.m.SendOrder(ctx, conversation, text, clientID)
}

func (c conversationsAdapter) OrderEvent(ctx context.Context, conversation uuid.UUID, kind string, order uuid.UUID, number int64, actor *uuid.UUID, at time.Time) error {
	return c.m.OrderEvent(ctx, conversations.OrderLine{Conversation: conversation, Kind: kind, Order: order, Number: number, Actor: actor, At: at})
}
