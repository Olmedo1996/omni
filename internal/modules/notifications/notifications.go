// Package notifications is the public API of the notifications module (spec 0030): the
// notices of each person in a company, their preferences, the delayed email and the browser
// push. Other modules import only this package; the conversations module tells it what
// happened through the conversations.Notifier port, wired in bootstrap.
package notifications

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	nhttp "github.com/Olmedo1996/omni/internal/modules/notifications/adapters/http"
	njobs "github.com/Olmedo1996/omni/internal/modules/notifications/adapters/jobs"
	nmail "github.com/Olmedo1996/omni/internal/modules/notifications/adapters/mail"
	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/notifications/adapters/push"
	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types other modules and bootstrap use.
type (
	// Directory reads the other modules for the fan-out and the center (bootstrap).
	Directory = app.Directory
	// Access is what a person sees: every inbox or a list of them.
	Access = app.Access
	// Brief is what the center shows of a conversation.
	Brief = app.Brief
	// Recipient is a person an email goes to.
	Recipient = app.Recipient
	// Conversation is what the fan-out needs to know about a conversation now.
	Conversation = domain.Conversation
	// Mailer sends the notification emails.
	Mailer = app.Mailer
	// Email is one notification email.
	Email = app.Email
	// Pusher sends browser pushes.
	Pusher = app.Pusher
	// Push is the payload of one browser push.
	Push = app.Push
	// Subscription is a browser push subscription.
	Subscription = domain.Subscription
	// Sealer encrypts push subscriptions at rest (*credcrypt.Keyring).
	Sealer = app.Sealer
	// Reason is why a person got a notice.
	Reason = domain.Reason
)

// Errors other modules and adapters return.
var (
	ErrNotFound            = domain.ErrNotFound
	ErrSubscriptionExpired = domain.ErrSubscriptionExpired
)

// Reasons of a notice.
const (
	ReasonAssigned        = domain.ReasonAssigned
	ReasonNewMessage      = domain.ReasonNewMessage
	ReasonNewConversation = domain.ReasonNewConversation
	ReasonMention         = domain.ReasonMention
	ReasonSLAMissed       = domain.ReasonSLAMissed
	ReasonReminder        = domain.ReasonReminder
	ReasonOrderPaid       = domain.ReasonOrderPaid
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = njobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Jobs   Inserter
	// Directory may also be set later with UseDirectory.
	Directory Directory
	// Mailer is nil where no email is sent; Pusher is nil without VAPID keys.
	Mailer Mailer
	Pusher Pusher
	Sealer Sealer
	// PublicURL is the address of the panel, for links in emails and pushes.
	PublicURL string
	// EmailDelay is NOTIFY_EMAIL_DELAY (5 minutes when zero).
	EmailDelay time.Duration
	// AnyPushHost accepts any push endpoint (PUSH_ALLOW_ANY_ENDPOINT).
	AnyPushHost bool
	Clock       clock.Clock
}

// Module wires the use cases and adapters of notifications.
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
	ad := app.Deps{
		Auth: authAdapter{}, Tx: runner, Repo: postgres.Repo{}, Directory: d.Directory,
		Jobs: njobs.Enqueuer{Jobs: d.Jobs}, Publisher: publisher{}, Mailer: d.Mailer, Sealer: d.Sealer,
		PublicURL: d.PublicURL, EmailDelay: d.EmailDelay, AnyPushHost: d.AnyPushHost,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	}
	if d.Pusher != nil {
		ad.Pusher, ad.PushConfigured, ad.PublicKey = d.Pusher, true, d.Pusher.PublicKey()
	}
	return &Module{svc: app.NewService(ad), logger: d.Logger}
}

// NewMailer sends the notification emails with sender.
func NewMailer(sender mail.Sender) Mailer { return nmail.Mailer{Sender: sender} }

// NewPusher signs browser pushes with a VAPID key pair (ADR-0045). subject is the https
// address of the panel; anyHost accepts any push endpoint (PUSH_ALLOW_ANY_ENDPOINT).
func NewPusher(publicKey, privateKey, subject string, anyHost bool) (Pusher, error) {
	return push.New(push.Config{PublicKey: publicKey, PrivateKey: privateKey, Subject: subject, AnyHost: anyHost})
}

// UseDirectory sets the reads of other modules (bootstrap, once they exist).
func (m *Module) UseDirectory(d Directory) { m.svc.UseDirectory(d) }

// Notifier is what the conversations module calls when something happens (its
// conversations.Notifier port).
func (m *Module) Notifier() conversations.Notifier { return notifier{m.svc} }

// Mount registers the notifications HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(nhttp.Middleware)
		nhttp.HandlerWithOptions(nhttp.NewStrictHandlerWithOptions(
			nhttp.NewServer(m.svc), nil, nhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), nhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the fan-out, email, push and sweep workers.
func (m *Module) AddWorkers(ws *jobs.Workers) { njobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the daily retention sweep and the reminders
// whose time came (spec 0052).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{njobs.SweepPeriodicJob(), njobs.RemindersPeriodicJob()}
}

// FireReminders turns the reminders whose time came into notices (the periodic job calls it).
func (m *Module) FireReminders(ctx context.Context) (int, error) { return m.svc.FireReminders(ctx) }

// Sweep applies the retention to every company (the daily job calls it).
func (m *Module) Sweep(ctx context.Context) (int64, error) { return m.svc.Sweep(ctx) }

// authAdapter is the app.Auth over the tenancy module: any member of the active company.
type authAdapter struct{}

var _ app.Auth = authAdapter{}

func (authAdapter) Member(ctx context.Context) (app.Actor, error) {
	mb, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead) // an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: mb.TenantID, UserID: mb.UserID, Admin: mb.Role == tenancy.RoleAdmin}, nil
}

// publisher sends the per-person realtime event on commit.
type publisher struct{}

var _ app.Publisher = publisher{}

func (publisher) NotificationsChanged(ctx context.Context, tenant, user uuid.UUID) error {
	return realtime.Publish(ctx, realtime.Event{Type: realtime.NotificationChanged, TenantID: tenant, UserID: user})
}

// notifier adapts the service to the conversations.Notifier port.
type notifier struct{ s *app.Service }

var _ conversations.Notifier = notifier{}

func (n notifier) Notify(ctx context.Context, e conversations.NotifyEvent) error {
	// A rule (spec 0031) is not a person: its notices read as done by the system.
	if e.ActorType == "automation" {
		e.ActorType, e.ActorID = "system", nil
	}
	return n.s.Enqueue(ctx, domain.Event{
		Kind: e.Kind, ConversationID: e.ConversationID, EventID: e.EventID, ActorType: e.ActorType,
		ActorID: e.ActorID, TargetID: e.TargetID, Seq: e.Seq, Note: e.Note, Mentions: e.Mentions, At: e.At,
	})
}

func (n notifier) Mentionable(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	return n.s.Mentionable(ctx, inbox, user)
}

func (n notifier) ConversationRead(ctx context.Context, conversation, user uuid.UUID, seq int64) error {
	return n.s.ConversationRead(ctx, conversation, user, seq)
}
