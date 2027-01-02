// Package webchat is the public API of the web chat widget module (spec 0028): the widget a
// company puts on its site, its visitors and their sessions, and the settings the admins
// edit. Other modules import only this package.
package webchat

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	webchathttp "github.com/Olmedo1996/omni/internal/modules/webchat/adapters/http"
	wjobs "github.com/Olmedo1996/omni/internal/modules/webchat/adapters/jobs"
	wmail "github.com/Olmedo1996/omni/internal/modules/webchat/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/webchat/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Errors of the module.
var (
	ErrNotFound        = domain.ErrNotFound
	ErrBadKey          = domain.ErrBadKey
	ErrVersionConflict = domain.ErrVersionConflict
	// ErrSurveyClosed: the satisfaction survey no longer takes answers (spec 0079).
	ErrSurveyClosed = domain.ErrSurveyClosed
)

// Invalid is a validation error of one field, for the modules the widget calls (spec 0079).
func Invalid(field, code string) error {
	return &domain.ValidationError{Fields: []domain.FieldError{{Field: field, Code: code}}}
}

// Settings are the settings of a widget.
type Settings = domain.Settings

// What the widget needs of the attachments module (spec 0029).
type (
	// Files says whether visitors can attach files and how large they may be.
	Files = app.Files
	// FileTransfer reads and serves the files of visitors over HTTP.
	FileTransfer = webchathttp.Files
	// File is a file of a message as the visitor sees it.
	File = app.File
	// UploadScope is where a visitor's upload goes.
	UploadScope = app.UploadScope
	// ReadScope is the company of a visitor and the check of each file it asks for.
	ReadScope = app.ReadScope
	// FileRef is what the check needs of a file.
	FileRef = app.FileRef
)

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Integrations  *integrations.Module
	Inboxes       *inboxes.Module
	Contacts      *contacts.Module
	Conversations *conversations.Module
	Identity      *identity.Module
	// Assignments, when set, limits the people the widget shows to those who receive.
	Assignments *assignments.Module
	// Jobs and Mail, when set, send the email notice to visitors who left (worker role).
	Jobs  wjobs.Inserter
	Mail  mail.Sender
	Clock clock.Clock
	// Files, when set, lets visitors attach files (spec 0029).
	Files Files
}

// Module wires the use cases and adapters of the web chat widget.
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
	runner := tx.NewRunner(d.Pool, d.Logger)
	var queue app.NoticeQueue
	if d.Jobs != nil {
		queue = wjobs.Queue{Jobs: d.Jobs}
	}
	var mailer app.Mailer
	if d.Mail != nil {
		mailer = wmail.Mailer{Sender: d.Mail}
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Notices: queue, Mailer: mailer,
		Tx: runner, Repo: postgres.Repo{},
		Connections:   connectionsAdapter{d.Integrations},
		Inboxes:       inboxesAdapter{d.Inboxes},
		Agents:        agentsAdapter{assignments: d.Assignments, identity: d.Identity},
		Contacts:      contactsAdapter{d.Contacts},
		Conversations: conversationsAdapter{d.Conversations},
		Typing:        typingAdapter{},
		Files:         d.Files,
		Admin:         adminAdapter{},
		Panel:         panelAdapter{inboxes: d.Inboxes, integrations: d.Integrations, tx: runner},
		Clock:         d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// PurgeStale deletes the visitors of every company that expired or were revoked more than
// 30 days ago and returns how many (the daily job calls it).
func (m *Module) PurgeStale(ctx context.Context) (int64, error) { return m.svc.PurgeStale(ctx) }

// AddWorkers registers the email notice and the daily cleanup of visitors.
func (m *Module) AddWorkers(ws *jobs.Workers) { wjobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the module's scheduled jobs: the daily cleanup of old visitors.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{wjobs.PurgePeriodicJob()} }

// Deliverer is the outbound side of the widget: the visitor reads the agent's message from
// the conversation (by the socket or the next fetch), so nothing goes over the network and
// the message counts as sent at once. It schedules the email notice for a visitor who
// may have left.
func (m *Module) Deliverer() conversations.Deliverer { return deliverer{m} }

type deliverer struct{ m *Module }

// Deliver accepts the message; the provider id is "w:" and the message id.
func (d deliverer) Deliver(ctx context.Context, r conversations.DeliveryRequest) (string, error) {
	if r.Template != nil {
		return "", &conversations.PermanentError{Code: "invalid_template"} // the widget has no templates
	}
	if err := d.m.svc.ScheduleNotice(ctx, r.ConnectionID, r.ContactID); err != nil {
		d.m.logger.LogAttrs(ctx, slog.LevelWarn, "widget notice not scheduled",
			slog.String("message_id", r.MessageID.String()), slog.String("error", err.Error()))
	}
	return "w:" + r.MessageID.String(), nil
}

// PublicDeps are what the public routes need.
type PublicDeps struct {
	// Origin is scheme://host of the widget (WIDGET_PUBLIC_URL).
	Origin string
	// AssetsDir holds the built widget (WIDGET_ASSETS_DIR); empty serves no files.
	AssetsDir      string
	Limiter        webchathttp.Limiter
	TrustedProxies []netip.Prefix
	// Files, when set, serves the uploads and downloads of visitors (spec 0029).
	Files FileTransfer
}

// Public returns the mount of the public routes: /widget/v1 (the API of the widget and,
// with ws set, its socket) and the widget files. Each call authenticates itself with the
// widget key and the visitor token; none uses the session of the dashboard.
func (m *Module) Public(d PublicDeps, ws http.Handler) func(chi.Router) {
	srv := &webchathttp.Server{
		Svc: m.svc, Origin: d.Origin, Limiter: d.Limiter, TrustedProxies: d.TrustedProxies, Files: d.Files, Logger: m.logger,
	}
	assets := &webchathttp.Assets{Dir: d.AssetsDir, Server: srv}
	return func(r chi.Router) {
		srv.Mount(r, ws)
		assets.Mount(r)
	}
}

// RateLimits are the policies of the widget for the keyed limiter.
func RateLimits() map[string]ratelimit.Limit { return webchathttp.Limits() }

// WidgetKey is the public key of the widget of an inbox of the company of ctx (the help
// center's «Escribinos» button, spec 0049); ErrNotFound when the inbox is not a widget.
func (m *Module) WidgetKey(ctx context.Context, inbox uuid.UUID) (string, error) {
	return m.svc.WidgetKey(ctx, inbox)
}

// Panel returns the settings routes of the panel (spec 0028 §7), behind the API
// middlewares. origin is WIDGET_PUBLIC_URL, empty when the server has none: then the
// installation answers 503 widget_not_configured.
func (m *Module) Panel(origin string) func(chi.Router) {
	return func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(webchathttp.PanelBodyLimit)
			webchathttp.HandlerWithOptions(webchathttp.NewStrictHandlerWithOptions(
				webchathttp.NewPanel(m.svc, origin), nil, webchathttp.StrictHTTPServerOptions{
					RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
					ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
				}), webchathttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
		})
	}
}

// VisitorAuth authenticates the socket of a widget visitor for the realtime module: the
// widget key in the query (it is public) and the token as a subprotocol, since a browser
// sets no header on a WebSocket.
func (m *Module) VisitorAuth() realtime.VisitorAuth { return visitorAuth{m} }

type visitorAuth struct{ m *Module }

func (a visitorAuth) AuthenticateVisitor(r *http.Request) (realtime.VisitorGrant, error) {
	var token string
	for _, h := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, p := range strings.Split(h, ",") {
			if t, ok := strings.CutPrefix(strings.TrimSpace(p), realtime.VisitorTokenPrefix); ok {
				token = t
			}
		}
	}
	g, err := a.m.svc.Grant(r.Context(), app.Caller{Key: r.URL.Query().Get("key"), Origin: r.Header.Get("Origin"), Token: token})
	if err != nil {
		return realtime.VisitorGrant{}, webchathttp.ToHTTP(err)
	}
	return realtime.VisitorGrant{Tenant: g.TenantID, Visitor: g.VisitorID, Inbox: g.InboxID, Contact: g.ContactID}, nil
}

// Visitors answers the conversation panel whether the visitor of a conversation is
// connected, and where it wrote from (spec 0028). Bootstrap hands it to conversations.
func (m *Module) Visitors() conversations.Visitors { return visitors{m} }

type visitors struct{ m *Module }

func (v visitors) Visitor(ctx context.Context, connection, contact uuid.UUID) (conversations.VisitorInfo, bool, error) {
	p, found, err := v.m.svc.VisitorOf(ctx, connection, contact)
	return conversations.VisitorInfo{Online: p.Online, PageURL: p.PageURL, Browser: p.Browser}, found, err
}

// VerifiedIdentifier is the identifier the company's site signed (HMAC) for the contact on
// the connection, "" when none, in the transaction of ctx (spec 0064: the AI's actions).
func (m *Module) VerifiedIdentifier(ctx context.Context, connection, contact uuid.UUID) (string, error) {
	return m.svc.VerifiedIdentifier(ctx, connection, contact)
}

// VisitorsSeen records that these visitors have the widget open; the realtime module
// calls it in a transaction of their company.
func (m *Module) VisitorsSeen(ctx context.Context, visitors []uuid.UUID) error {
	return m.svc.VisitorsSeen(ctx, visitors)
}

// MoveContactVisitors gives every visitor session of from to to and returns their ids, in the
// transaction of ctx (spec 0037: the contacts module merges two contacts).
func (m *Module) MoveContactVisitors(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.MoveVisitors(ctx, from, to, nil)
}

// MoveContactVisitorsBack gives the visitors of ids that are still on from back to to.
func (m *Module) MoveContactVisitorsBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := m.svc.MoveVisitors(ctx, from, to, ids)
	return err
}
