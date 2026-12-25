package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"time"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Deps are what the service needs.
type Deps struct {
	Auth     Authorizer
	Tx       Tx
	Repo     Repository
	Sealer   Sealer
	Sender   Sender
	Enqueuer Enqueuer
	// Inboxes checks the inboxes a webhook filters by; nil accepts any.
	Inboxes Inboxes
	// Alerts is nil where no email can go out (tests): a pause is then only logged.
	Alerts Alerts
	// AllowPrivate accepts destinations in a private network (WEBHOOK_ALLOW_PRIVATE_NETWORK).
	AllowPrivate bool
	Clock        clock.Clock
	IDs          IDs
	Logger       *slog.Logger
}

// Service implements the use cases.
type Service struct{ d Deps }

// NewService wires the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now().UTC() }

func aad(tenant, id uuid.UUID) []byte { return credcrypt.AAD(tenant, id, domain.SecretPurpose) }

// Listed is a webhook with its newest delivery.
type Listed struct {
	domain.Webhook
	Last *domain.Delivery
}

// List returns the webhooks of the company.
func (s *Service) List(ctx context.Context) ([]Listed, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []Listed
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ws, err := s.d.Repo.List(ctx)
		if err != nil {
			return err
		}
		last, err := s.d.Repo.LastDeliveries(ctx)
		if err != nil {
			return err
		}
		out = make([]Listed, 0, len(ws))
		for _, w := range ws {
			l := Listed{Webhook: w}
			if d, ok := last[w.ID]; ok {
				l.Last = &d
			}
			out = append(out, l)
		}
		return nil
	})
	return out, err
}

// Get returns one webhook.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Webhook, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Webhook{}, err
	}
	var w domain.Webhook
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		w, err = s.d.Repo.Get(ctx, id)
		return err
	})
	return w, err
}

// checkInboxes refuses inboxes that are not of the company (422 inbox_ids unknown).
func (s *Service) checkInboxes(ctx context.Context, ids []uuid.UUID) error {
	if s.d.Inboxes == nil {
		return nil
	}
	for _, id := range ids {
		ok, err := s.d.Inboxes.Exists(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "inbox_ids", Code: "unknown"}}}
		}
	}
	return nil
}

func (s *Service) seal(tenant, id uuid.UUID, secret string) ([]byte, int16, error) {
	return s.d.Sealer.Seal([]byte(secret), aad(tenant, id))
}

// Create adds a webhook and returns it with its signing secret, shown only now.
func (s *Service) Create(ctx context.Context, in domain.Input) (domain.Webhook, string, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	norm, verr := in.Normalize(s.d.AllowPrivate)
	if verr != nil {
		return domain.Webhook{}, "", verr
	}
	secret, err := domain.NewSecret()
	if err != nil {
		return domain.Webhook{}, "", err
	}
	id, now, by := s.d.IDs.New(), s.now(), a.UserID
	blob, key, err := s.seal(a.TenantID, id, secret)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	var w domain.Webhook
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.Count(ctx)
		if err != nil {
			return err
		}
		if n >= domain.MaxWebhooks {
			return domain.ErrLimitReached
		}
		if err := s.checkInboxes(ctx, norm.InboxIDs); err != nil {
			return err
		}
		w, err = s.d.Repo.Insert(ctx, domain.Webhook{
			ID: id, TenantID: a.TenantID, Name: norm.Name, URL: norm.URL, Events: norm.Events, InboxIDs: norm.InboxIDs,
			Status: domain.StatusActive, CreatedBy: &by, CreatedAt: now, UpdatedAt: now,
		}, Secrets{Current: blob, KeyID: key})
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "webhook.created", TargetType: audit.TargetWebhook, TargetID: w.ID,
			TargetLabel: w.Name, Changes: audit.DiffValues(auditView{}, viewOf(w), nil)})
	})
	if err != nil {
		return domain.Webhook{}, "", err
	}
	s.d.Logger.InfoContext(ctx, "webhook created", "tenant_id", a.TenantID, "webhook_id", id, "user_id", a.UserID)
	return w, secret, nil
}

// auditView is what the audit log keeps of a webhook (spec 0050): the destination without its
// query, which can carry a token.
type auditView struct {
	Name     string      `json:"name"`
	URL      string      `json:"url"`
	Events   []string    `json:"events"`
	InboxIDs []uuid.UUID `json:"inbox_ids"`
}

func viewOf(w domain.Webhook) auditView {
	u := w.URL
	if p, err := url.Parse(u); err == nil {
		p.RawQuery, p.Fragment, p.User = "", "", nil
		u = p.String()
	}
	return auditView{Name: w.Name, URL: u, Events: w.Events, InboxIDs: w.InboxIDs}
}

// Update changes the name, destination, events and inboxes of a webhook.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int32, in domain.Input) (domain.Webhook, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Webhook{}, err
	}
	norm, verr := in.Normalize(s.d.AllowPrivate)
	if verr != nil {
		return domain.Webhook{}, verr
	}
	var w domain.Webhook
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := s.checkInboxes(ctx, norm.InboxIDs); err != nil {
			return err
		}
		before := viewOf(cur)
		cur.Name, cur.URL, cur.Events, cur.InboxIDs = norm.Name, norm.URL, norm.Events, norm.InboxIDs
		w, err = s.d.Repo.Update(ctx, cur, version, s.now())
		if err != nil {
			return err
		}
		if ch := audit.DiffValues(before, viewOf(w), nil); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "webhook.updated", TargetType: audit.TargetWebhook, TargetID: w.ID, TargetLabel: w.Name, Changes: ch})
		}
		return nil
	})
	if err == nil {
		s.d.Logger.InfoContext(ctx, "webhook changed", "tenant_id", a.TenantID, "webhook_id", id, "user_id", a.UserID)
	}
	return w, err
}

// Delete removes a webhook and its deliveries.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		ok, err := s.d.Repo.Delete(ctx, id)
		if err == nil && !ok {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "webhook.deleted", TargetType: audit.TargetWebhook, TargetID: id, TargetLabel: cur.Name})
	})
	if err == nil {
		s.d.Logger.InfoContext(ctx, "webhook deleted", "tenant_id", a.TenantID, "webhook_id", id, "user_id", a.UserID)
	}
	return err
}

// Rotate gives a webhook a new signing secret; the previous one keeps signing next to it for
// a day (spec 0043 §5.8). The new secret is shown only now.
func (s *Service) Rotate(ctx context.Context, id uuid.UUID, version int32) (domain.Webhook, string, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	secret, err := domain.NewSecret()
	if err != nil {
		return domain.Webhook{}, "", err
	}
	blob, key, err := s.seal(a.TenantID, id, secret)
	if err != nil {
		return domain.Webhook{}, "", err
	}
	now := s.now()
	until := now.Add(domain.PrevSecretFor)
	var w domain.Webhook
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		w, err = s.d.Repo.Rotate(ctx, id, version, Secrets{Current: blob, KeyID: key, PrevUntil: &until}, now)
		if err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "webhook.secret_rotated", TargetType: audit.TargetWebhook, TargetID: id, TargetLabel: w.Name,
			Changes: []audit.Change{{Field: "secret", Secret: true}}})
	})
	if err != nil {
		return domain.Webhook{}, "", err
	}
	s.d.Logger.InfoContext(ctx, "webhook secret rotated", "tenant_id", a.TenantID, "webhook_id", id, "user_id", a.UserID)
	return w, secret, nil
}

// Resume turns a paused webhook back on; its failures count again from zero.
func (s *Service) Resume(ctx context.Context, id uuid.UUID) (domain.Webhook, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Webhook{}, err
	}
	var w domain.Webhook
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, _, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if cur.Status == domain.StatusActive {
			w = cur
			return nil
		}
		w, err = s.d.Repo.SetStatus(ctx, id, domain.StatusActive, nil, nil, s.now())
		return err
	})
	if err == nil {
		s.d.Logger.InfoContext(ctx, "webhook resumed", "tenant_id", a.TenantID, "webhook_id", id, "user_id", a.UserID)
	}
	return w, err
}

// Page is a page of deliveries.
type Page struct {
	Items []domain.Delivery
	Next  *Cursor
}

// MaxPage bounds a page of deliveries.
const MaxPage = 50

// Deliveries returns the deliveries of a webhook, newest first.
func (s *Service) Deliveries(ctx context.Context, webhook uuid.UUID, after *Cursor, limit int) (Page, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return Page{}, err
	}
	if limit <= 0 || limit > MaxPage {
		limit = MaxPage
	}
	var p Page
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Get(ctx, webhook); err != nil {
			return err
		}
		items, err := s.d.Repo.Deliveries(ctx, webhook, after, limit+1)
		if err != nil {
			return err
		}
		if len(items) > limit {
			items = items[:limit]
			l := items[limit-1]
			p.Next = &Cursor{At: l.CreatedAt, ID: l.ID}
		}
		p.Items = items
		return nil
	})
	return p, err
}

// Redeliver sends a finished delivery again, with the same id and body, in a new round.
func (s *Service) Redeliver(ctx context.Context, webhook, delivery uuid.UUID) (domain.Delivery, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Delivery{}, err
	}
	var d domain.Delivery
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Delivery(ctx, delivery)
		if err != nil {
			return err
		}
		if cur.WebhookID != webhook {
			return domain.ErrNotFound
		}
		if cur.Status == domain.DeliveryPending {
			return domain.ErrPending
		}
		d, err = s.d.Repo.Redeliver(ctx, delivery, s.now())
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrPending
		}
		if err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueAttempt(ctx, AttemptJob{TenantID: a.TenantID, DeliveryID: d.ID, Round: d.Round, Attempt: 1}, s.now())
	})
	return d, err
}

// Test sends a webhook.test event now, waits for the answer and returns the delivery.
func (s *Service) Test(ctx context.Context, id uuid.UUID) (domain.Delivery, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Delivery{}, err
	}
	var d domain.Delivery
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		w, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		d, err = s.insert(ctx, a.TenantID, w.ID, domain.EventTest, map[string]any{
			"webhook": map[string]any{"id": w.ID, "name": w.Name},
		})
		return err
	})
	if err != nil {
		return domain.Delivery{}, err
	}
	if err := s.Attempt(ctx, AttemptJob{TenantID: a.TenantID, DeliveryID: d.ID, Round: 0, Attempt: 1}); err != nil {
		return domain.Delivery{}, err
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		d, err = s.d.Repo.Delivery(ctx, d.ID)
		return err
	})
	return d, err
}

// Body is the envelope of every delivery (spec 0043 §5.7).
type Body struct {
	Version   string    `json:"version"`
	Event     string    `json:"event"`
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	TenantID  uuid.UUID `json:"tenant_id"`
	Data      any       `json:"data"`
}

// insert stores a delivery of event with data, in the transaction of ctx.
func (s *Service) insert(ctx context.Context, tenant, webhook uuid.UUID, event string, data any) (domain.Delivery, error) {
	id, now := s.d.IDs.New(), s.now()
	b, err := json.Marshal(Body{Version: domain.Version, Event: event, ID: id, CreatedAt: now, TenantID: tenant, Data: data})
	if err != nil {
		return domain.Delivery{}, err
	}
	return s.d.Repo.InsertDelivery(ctx, domain.Delivery{
		ID: id, TenantID: tenant, WebhookID: webhook, Event: event, Body: string(b), Status: domain.DeliveryPending,
		CreatedAt: now, UpdatedAt: now,
	})
}

// Event is something other modules tell webhooks about. InboxID is uuid.Nil for an event of
// no inbox (a contact's). Data is what goes in the body's data, built by the module that owns it.
type Event struct {
	Kind    string
	InboxID uuid.UUID
	Data    any
}

// Wants says whether an active webhook of the company of ctx hears kind, in its transaction,
// so a module builds the data of an event only when someone gets it.
func (s *Service) Wants(ctx context.Context, kind string) (bool, error) {
	ws, err := s.d.Repo.Subscribed(ctx, kind)
	return len(ws) > 0, err
}

// Publish stores a delivery of e for each active webhook that hears it and queues its first
// try, in the transaction of ctx: the deliveries exist only if the change commits.
func (s *Service) Publish(ctx context.Context, e Event) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	ws, err := s.d.Repo.Subscribed(ctx, e.Kind)
	if err != nil {
		return err
	}
	for _, w := range ws {
		if !w.Hears(e.Kind, e.InboxID) {
			continue
		}
		d, err := s.insert(ctx, tenant, w.ID, e.Kind, e.Data)
		if err != nil {
			return err
		}
		if err := s.d.Enqueuer.EnqueueAttempt(ctx, AttemptJob{TenantID: tenant, DeliveryID: d.ID, Round: 0, Attempt: 1}, s.now()); err != nil {
			return err
		}
	}
	return nil
}

// Purge deletes the finished deliveries older than the retention, company by company.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "webhooks: list companies to purge old deliveries", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := s.now().Add(-domain.Retention)
	var total int64
	for _, t := range tenants {
		if err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.Purge(ctx, before)
			total += n
			return err
		}); err != nil {
			return total, err
		}
	}
	return total, nil
}
