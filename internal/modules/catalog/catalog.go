// Package catalog is the public API of the catalog and orders module (spec 0067): the
// company's products and currency, and orders of a conversation that are sent with their
// summary and marked paid. Other modules import only this package.
package catalog

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	chttp "github.com/Olmedo1996/omni/internal/modules/catalog/adapters/http"
	cjobs "github.com/Olmedo1996/omni/internal/modules/catalog/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/payments"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/catalog/domain"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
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
	// Contacts gives Pagopar the customer's name and email (spec 0068).
	Contacts *contacts.Module
	Webhooks Webhooks
	// Keyring seals the keys of the payment providers; without it they cannot be connected.
	Keyring *credcrypt.Keyring
	// PublicBaseURL is where the providers send their notices (config WebhookBaseURL).
	PublicBaseURL string
	// The addresses of the providers point at a fake (empty: the real APIs).
	MercadoPagoBaseURL, StripeBaseURL               string
	BancardBaseURL, PagoparBaseURL, DlocalGoBaseURL string
	// HTTP calls the providers; a client with a timeout when nil.
	HTTP *http.Client
}

// Module wires the use cases and adapters of the catalog.
type Module struct {
	svc     *app.Service
	logger  *slog.Logger
	gateway *payments.Gateway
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
	if d.Contacts != nil {
		ad.Contacts = contactsAdapter{m: d.Contacts}
	}
	var gw *payments.Gateway
	if d.Keyring != nil {
		ad.Keyring = d.Keyring
		gw = payments.New(d.HTTP, payments.Bases{MercadoPago: d.MercadoPagoBaseURL, Stripe: d.StripeBaseURL,
			Bancard: d.BancardBaseURL, Pagopar: d.PagoparBaseURL, DlocalGo: d.DlocalGoBaseURL, Public: d.PublicBaseURL})
		ad.Gateway = gw
	}
	return &Module{logger: d.Logger, svc: app.NewService(ad), gateway: gw}
}

// AddWorkers registers the sweep that expires the orders whose link's time is over (spec 0078).
func (m *Module) AddWorkers(ws *jobs.Workers) { cjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the sweep of spec 0078.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{cjobs.ExpirePeriodicJob()} }

// ExpireDue runs the sweep now (tests).
func (m *Module) ExpireDue(ctx context.Context) error { return m.svc.ExpireDue(ctx) }

// maxNotice bounds the body of a provider's notice.
const maxNotice = 64 << 10

// MountPublic registers the providers' notices (POST /webhooks/payments/{provider}/{token}),
// the page where the customer pays with Bancard and the page where they land after paying,
// without a session: the token and the signature protect the notices.
func (m *Module) MountPublic(r chi.Router) {
	r.Post("/webhooks/payments/{provider}/{token}", m.notice)
	r.Get(app.ReturnPath, thanks)
	r.Get(payments.BancardPagePath+"{process}", m.bancardPage)
}

func (m *Module) notice(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotice+1))
	if err != nil || len(body) > maxNotice {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ack, err := m.svc.HandleNotice(r.Context(), chi.URLParam(r, "provider"), chi.URLParam(r, "token"),
		app.NoticeRequest{Header: r.Header, Query: r.URL.Query(), Body: body})
	switch {
	case err == nil && ack != nil:
		// Bancard and Pagopar want an answer of their own.
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(ack) //nolint:gosec // JSON for the provider, from a notice it signed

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

// bancardPageHTML shows Bancard's payment form (vPOS 2.0 iframe) for a process id: Bancard
// gives no link of its own to send in a chat. The form shows the amount and the description.
const bancardPageHTML = `<!doctype html><html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Pagar con Bancard</title><style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:2rem auto;padding:0 1rem}
#bancard{min-height:32rem}</style></head>
<body><h1>Pagar con Bancard</h1><p>Completa el pago con tu tarjeta en el formulario de Bancard.</p>
<div id="bancard"></div><noscript><p>Para pagar hace falta JavaScript.</p></noscript>
<script src="%s"></script><script nonce="%s">Bancard.Checkout.createForm("bancard", %s, {});</script></body></html>`

func (m *Module) bancardPage(w http.ResponseWriter, r *http.Request) {
	process := chi.URLParam(r, "process")
	if m.gateway == nil || !payments.ValidBancardProcess(process) {
		http.NotFound(w, r)
		return
	}
	test := r.URL.Query().Get("test") == "1"
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		http.Error(w, "try later", http.StatusServiceUnavailable)
		return
	}
	n := base64.RawStdEncoding.EncodeToString(nonce)
	origin := m.gateway.BancardOrigin(test)
	quoted, _ := json.Marshal(process)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; style-src 'unsafe-inline' %[1]s; script-src 'nonce-%[2]s' %[1]s; "+
		"frame-src %[1]s; connect-src %[1]s; img-src %[1]s data:; form-action %[1]s; base-uri 'none'", origin, n))
	_, _ = fmt.Fprintf(w, bancardPageHTML, html.EscapeString(m.gateway.BancardScript(test)), n, quoted)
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

// contactsAdapter reads what Pagopar asks of the customer.
type contactsAdapter struct{ m *contacts.Module }

func (c contactsAdapter) Buyer(ctx context.Context, id uuid.UUID) (domain.Buyer, error) {
	ct, ok, err := c.m.ContactForCampaign(ctx, id)
	if err != nil || !ok {
		return domain.Buyer{}, err
	}
	var b domain.Buyer
	if ct.Name != nil {
		b.Name = *ct.Name
	}
	if ct.Email != nil {
		b.Email = *ct.Email
	}
	if ct.Phone != nil {
		b.Phone = *ct.Phone
	}
	return b, nil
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
