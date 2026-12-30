// Package realtime is the public API of the realtime gateway (spec 0013): a WebSocket that
// tells agents what changed in the conversations they may see, so the screen refetches. It
// owns no domain state and sends ids and positions, never message text. Other modules
// publish events through Publish, inside their transaction.
package realtime

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	rthttp "github.com/Olmedo1996/omni/internal/modules/realtime/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/realtime/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/realtime/app"
	"github.com/Olmedo1996/omni/internal/modules/realtime/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Event types and the event itself.
type Event = domain.Event

// The event types.
const (
	ConversationCreated = domain.ConversationCreated
	ConversationUpdated = domain.ConversationUpdated
	MessageCreated      = domain.MessageCreated
	MessageUpdated      = domain.MessageUpdated
	InboxHealthChanged  = domain.InboxHealthChanged
	ConversationTyping  = domain.ConversationTyping
	NotificationChanged = domain.NotificationChanged
	AttributesChanged   = domain.AttributesChanged
	ViewsChanged        = domain.ViewsChanged
	AIUsageChanged      = domain.AIUsageChanged
	KnowledgeChanged    = domain.KnowledgeChanged
	DealsChanged        = domain.DealsChanged
	CallsChanged        = domain.CallsChanged
	ActorAgent          = domain.ActorAgent
	ActorVisitor        = domain.ActorVisitor
)

// ErrForbidden is what Access returns when the person is no longer a member of the company.
var ErrForbidden = errors.New("realtime: not a member")

// Grant is what a person may see: every inbox of the company (admin) or a list.
type Grant struct {
	Admin   bool
	Inboxes []uuid.UUID
}

// Access resolves a person's grant in the company of ctx (bootstrap implements it over
// tenancy and inboxes). It runs inside a transaction of that company.
type Access interface {
	Resolve(ctx context.Context, user uuid.UUID) (Grant, error)
}

// Presence is told which people have the app open (spec 0027), inside a transaction of
// their company. Bootstrap implements it with the assignments module.
type Presence interface {
	Seen(ctx context.Context, users []uuid.UUID) error
}

// VisitorGrant is what a widget visitor may hear (spec 0028): the conversations of one
// contact in one inbox of a company.
type VisitorGrant struct {
	Tenant, Visitor, Inbox, Contact uuid.UUID
}

// VisitorAuth validates the request of a widget visitor's socket (bootstrap implements it
// with the webchat module). Its errors are httpx errors or are answered as 503.
type VisitorAuth interface {
	AuthenticateVisitor(r *http.Request) (VisitorGrant, error)
}

// VisitorPresence is told which widget visitors have the widget open, inside a transaction
// of their company (spec 0028: the email notice waits while the visitor is there).
type VisitorPresence interface {
	VisitorsSeen(ctx context.Context, visitors []uuid.UUID) error
}

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Access Access
	// Presence, when set, hears every PresenceEvery about the connected people and when a
	// socket opens.
	Presence Presence
	// PublicOrigin is the scheme://host the browser app is served from; sockets from other
	// origins are refused (cross-site WebSocket hijacking).
	PublicOrigin string
	// VisitorPresence, when set, hears every PresenceEvery about the open widgets.
	VisitorPresence VisitorPresence
}

// RefreshEvery is how often the access of connected people is checked again.
const RefreshEvery = time.Minute

// PresenceEvery is how often the connected people are reported as present (spec 0027: an
// agent counts as connected for 90 seconds after the last report).
const PresenceEvery = 30 * time.Second

// Module wires the hub, the bus and the socket.
type Module struct {
	d    Deps
	hub  *app.Hub
	runr *tx.Runner
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{d: d, hub: app.NewHub(), runr: tx.NewRunner(d.Pool, d.Logger)}
}

// Publish sends an event when the transaction of ctx commits (never if it rolls back).
func Publish(ctx context.Context, e Event) error {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	return postgres.Notify(ctx, e)
}

// PublishNow sends an event at once, outside any transaction (spec 0028: "typing" is never
// stored). The company and the routing come from the caller, which validated them.
func (m *Module) PublishNow(ctx context.Context, e Event) error {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	return postgres.NotifyNow(ctx, m.d.Pool, e)
}

// Run delivers events to the sockets of this process and keeps their access fresh, until
// ctx ends. Start it once per API process.
func (m *Module) Run(ctx context.Context) {
	go m.refreshLoop(ctx)
	if m.d.Presence != nil || m.d.VisitorPresence != nil {
		go m.presenceLoop(ctx)
	}
	l := &postgres.Listener{Pool: m.d.Pool, Logger: m.d.Logger, OnEvent: m.hub.Dispatch, OnReconnect: m.hub.Resync}
	_ = l.Run(ctx)
}

// VisitorProtocol is the WebSocket subprotocol of the widget socket; the visitor token
// travels as a second subprotocol, VisitorTokenPrefix followed by the token.
const (
	VisitorProtocol    = "omni.widget.v1"
	VisitorTokenPrefix = "omni.token."
)

// VisitorHandler serves the socket of a widget visitor (spec 0028). origin is the scheme://host
// of the widget, the only page allowed to open it.
func (m *Module) VisitorHandler(auth VisitorAuth, origin string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rthttp.ProtocolHandler(visitorConnector{m: m, auth: auth, r: r}, origin, VisitorProtocol, m.d.Logger)(w, r)
	}
}

type visitorConnector struct {
	m    *Module
	auth VisitorAuth
	r    *http.Request
}

func (c visitorConnector) Open(ctx context.Context, kick func(string)) (*app.Client, error) {
	g, err := c.auth.AuthenticateVisitor(c.r)
	if err != nil {
		return nil, err
	}
	cl := app.NewVisitorClient(g.Tenant, g.Visitor, g.Inbox, g.Contact, kick)
	if err := c.m.hub.Register(cl); err != nil {
		return nil, err
	}
	widgetSockets.Add(ctx, 1)
	c.m.visitorsSeen(ctx, g.Tenant, []uuid.UUID{g.Visitor})
	return cl, nil
}

func (c visitorConnector) Close(cl *app.Client) {
	c.m.hub.Unregister(cl)
	widgetSockets.Add(context.Background(), -1)
}

// visitorsSeen reports the visitors as present; a failure is logged only.
func (m *Module) visitorsSeen(ctx context.Context, tenant uuid.UUID, visitors []uuid.UUID) {
	if m.d.VisitorPresence == nil {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := m.runr.WithTenant(tenantCtx(sctx, tenant), func(ctx context.Context) error {
		return m.d.VisitorPresence.VisitorsSeen(ctx, visitors)
	})
	if err != nil {
		m.d.Logger.LogAttrs(ctx, slog.LevelWarn, "realtime visitor presence failed",
			slog.String("tenant_id", tenant.String()), slog.Int("visitors", len(visitors)), slog.String("error", err.Error()))
	}
}

// Mount registers GET /api/v1/realtime behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Get("/api/v1/realtime", rthttp.Handler(connector{m}, m.d.PublicOrigin, m.d.Logger))
}

type connector struct{ m *Module }

func (c connector) Open(ctx context.Context, kick func(string)) (*app.Client, error) {
	member, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead)
	if err != nil {
		return nil, err
	}
	g, err := c.m.grant(ctx, member.TenantID, member.UserID)
	if err != nil {
		return nil, err
	}
	cl := app.NewClient(member.TenantID, member.UserID, g.Admin, g.Inboxes, kick)
	if err := c.m.hub.Register(cl); err != nil {
		return nil, err
	}
	c.m.seen(ctx, member.TenantID, []uuid.UUID{member.UserID})
	return cl, nil
}

func (c connector) Close(cl *app.Client) { c.m.hub.Unregister(cl) }

func (m *Module) grant(ctx context.Context, tenant, user uuid.UUID) (Grant, error) {
	var g Grant
	err := m.runr.WithTenant(tenantCtx(ctx, tenant), func(ctx context.Context) error {
		var err error
		g, err = m.d.Access.Resolve(ctx, user)
		return err
	})
	return g, err
}

func (m *Module) refreshLoop(ctx context.Context) {
	t := time.NewTicker(RefreshEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, c := range m.hub.Clients() {
				if c.Visitor() {
					continue // a visitor's access is its token, checked when the socket opens
				}
				gctx, cancel := context.WithTimeout(ctx, 3*time.Second)
				g, err := m.grant(gctx, c.Tenant, c.User)
				cancel()
				switch {
				case errors.Is(err, ErrForbidden):
					c.Kick("access removed")
				case err == nil:
					c.SetAccess(g.Admin, g.Inboxes)
				}
				// Any other error keeps the previous access until the next round or MaxAge.
			}
		}
	}
}

// presenceLoop reports the connected people of each company every PresenceEvery.
func (m *Module) presenceLoop(ctx context.Context) {
	t := time.NewTicker(PresenceEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			byTenant := map[uuid.UUID][]uuid.UUID{}
			visitors := map[uuid.UUID][]uuid.UUID{}
			seen := map[[2]uuid.UUID]bool{}
			for _, c := range m.hub.Clients() {
				if c.Visitor() {
					visitors[c.Tenant] = append(visitors[c.Tenant], c.User)
					continue
				}
				k := [2]uuid.UUID{c.Tenant, c.User}
				if !seen[k] {
					seen[k] = true
					byTenant[c.Tenant] = append(byTenant[c.Tenant], c.User)
				}
			}
			for tenant, users := range byTenant {
				m.seen(ctx, tenant, users)
			}
			for tenant, ids := range visitors {
				m.visitorsSeen(ctx, tenant, ids)
			}
		}
	}
}

// seen reports the people as present. A failure is logged and never closes a socket: the
// next round reports them again.
func (m *Module) seen(ctx context.Context, tenant uuid.UUID, users []uuid.UUID) {
	if m.d.Presence == nil {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := m.runr.WithTenant(tenantCtx(sctx, tenant), func(ctx context.Context) error {
		return m.d.Presence.Seen(ctx, users)
	})
	if err != nil {
		m.d.Logger.LogAttrs(ctx, slog.LevelWarn, "realtime presence failed",
			slog.String("tenant_id", tenant.String()), slog.Int("users", len(users)), slog.String("error", err.Error()))
	}
}
