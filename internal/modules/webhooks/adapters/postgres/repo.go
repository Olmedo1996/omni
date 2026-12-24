// Package postgres implements the webhooks persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), under the company of the context (RLS).
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/app"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 5 * time.Second

// Repo is the webhooks repository.
type Repo struct{}

var _ app.Repository = Repo{}

func q(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return ctx, func() {}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return ctx, cancel, sqlcgen.New(t), nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}

func toWebhook(r sqlcgen.Webhook) domain.Webhook {
	w := domain.Webhook{
		ID: r.ID, TenantID: r.TenantID, Name: r.Name, URL: r.Url, Events: r.Events, InboxIDs: r.InboxIds,
		Status: r.Status, PausedAt: r.PausedAt, FailingSince: r.FailingSince, Version: r.Version,
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.PrevUntil != nil && r.PrevUntil.After(time.Now()) {
		w.RotatedUntil = r.PrevUntil
	}
	if w.InboxIDs == nil {
		w.InboxIDs = []uuid.UUID{}
	}
	return w
}

func toSecrets(r sqlcgen.Webhook) app.Secrets {
	s := app.Secrets{Current: r.SecretEnc, KeyID: r.KeyID, Prev: r.PrevSecretEnc, PrevUntil: r.PrevUntil}
	if r.PrevKeyID.Valid {
		s.PrevKeyID = r.PrevKeyID.Int16
	}
	return s
}

func int4(p pgtype.Int4) *int32 {
	if !p.Valid {
		return nil
	}
	v := p.Int32
	return &v
}

func toInt4(p *int32) pgtype.Int4 {
	if p == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *p, Valid: true}
}

func toDelivery(r sqlcgen.WebhookDelivery) domain.Delivery {
	return domain.Delivery{
		ID: r.ID, TenantID: r.TenantID, WebhookID: r.WebhookID, Event: r.Event, Body: r.Body, Status: r.Status,
		Round: r.Round, Attempts: r.Attempts, LastStatusCode: int4(r.LastStatusCode), LastDurationMs: int4(r.LastDurationMs),
		LastError: r.LastError, NextAttemptAt: r.NextAttemptAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		DeliveredAt: r.DeliveredAt,
	}
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, w domain.Webhook, s app.Secrets) (domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, err
	}
	r, err := qs.InsertWebhook(ctx, sqlcgen.InsertWebhookParams{
		ID: w.ID, TenantID: w.TenantID, Name: w.Name, Url: w.URL, Events: w.Events, InboxIds: w.InboxIDs,
		SecretEnc: s.Current, KeyID: s.KeyID, CreatedBy: w.CreatedBy, Now: w.CreatedAt,
	})
	if err != nil {
		return domain.Webhook{}, err
	}
	return toWebhook(r), nil
}

// List implements app.Repository.
func (Repo) List(ctx context.Context) ([]domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ListWebhooks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Webhook, 0, len(rows))
	for _, r := range rows {
		out = append(out, toWebhook(r))
	}
	return out, nil
}

// Count implements app.Repository.
func (Repo) Count(ctx context.Context) (int, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.CountWebhooks(ctx)
	return int(n), err
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, id uuid.UUID) (domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, err
	}
	r, err := qs.GetWebhook(ctx, id)
	if err != nil {
		return domain.Webhook{}, notFound(err)
	}
	return toWebhook(r), nil
}

// Lock implements app.Repository.
func (Repo) Lock(ctx context.Context, id uuid.UUID) (domain.Webhook, app.Secrets, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, app.Secrets{}, err
	}
	r, err := qs.LockWebhook(ctx, id)
	if err != nil {
		return domain.Webhook{}, app.Secrets{}, notFound(err)
	}
	return toWebhook(r), toSecrets(r), nil
}

// versioned turns no row into ErrNotFound or ErrVersionConflict.
func versioned(ctx context.Context, qs *sqlcgen.Queries, id uuid.UUID, err error) error {
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, gerr := qs.GetWebhook(ctx, id); gerr != nil {
		return notFound(gerr)
	}
	return domain.ErrVersionConflict
}

// Update implements app.Repository.
func (Repo) Update(ctx context.Context, w domain.Webhook, version int32, now time.Time) (domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, err
	}
	r, err := qs.UpdateWebhook(ctx, sqlcgen.UpdateWebhookParams{
		Name: w.Name, Url: w.URL, Events: w.Events, InboxIds: w.InboxIDs, Now: now, ID: w.ID, Version: version,
	})
	if err != nil {
		return domain.Webhook{}, versioned(ctx, qs, w.ID, err)
	}
	return toWebhook(r), nil
}

// Delete implements app.Repository.
func (Repo) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.DeleteWebhook(ctx, id)
	return n > 0, err
}

// Rotate implements app.Repository.
func (Repo) Rotate(ctx context.Context, id uuid.UUID, version int32, s app.Secrets, now time.Time) (domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, err
	}
	r, err := qs.RotateSecret(ctx, sqlcgen.RotateSecretParams{
		PrevUntil: s.PrevUntil, SecretEnc: s.Current, KeyID: s.KeyID, Now: now, ID: id, Version: version,
	})
	if err != nil {
		return domain.Webhook{}, versioned(ctx, qs, id, err)
	}
	return toWebhook(r), nil
}

// SetStatus implements app.Repository.
func (Repo) SetStatus(ctx context.Context, id uuid.UUID, status string, pausedAt, failingSince *time.Time, now time.Time) (domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Webhook{}, err
	}
	r, err := qs.SetStatus(ctx, sqlcgen.SetStatusParams{Status: status, PausedAt: pausedAt, FailingSince: failingSince, Now: now, ID: id})
	if err != nil {
		return domain.Webhook{}, notFound(err)
	}
	return toWebhook(r), nil
}

// SetFailingSince implements app.Repository.
func (Repo) SetFailingSince(ctx context.Context, id uuid.UUID, at *time.Time) error {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return qs.SetFailingSince(ctx, sqlcgen.SetFailingSinceParams{FailingSince: at, ID: id})
}

// Subscribed implements app.Repository.
func (Repo) Subscribed(ctx context.Context, event string) ([]domain.Webhook, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.Subscribed(ctx, event)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Webhook, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.Webhook{ID: r.ID, InboxIDs: r.InboxIds, Status: domain.StatusActive, Events: []string{event}})
	}
	return out, nil
}

// InsertDelivery implements app.Repository.
func (Repo) InsertDelivery(ctx context.Context, d domain.Delivery) (domain.Delivery, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Delivery{}, err
	}
	now := d.CreatedAt
	r, err := qs.InsertDelivery(ctx, sqlcgen.InsertDeliveryParams{
		ID: d.ID, TenantID: d.TenantID, WebhookID: d.WebhookID, Event: d.Event, Body: d.Body, Now: &now,
	})
	if err != nil {
		return domain.Delivery{}, err
	}
	return toDelivery(r), nil
}

// Delivery implements app.Repository.
func (Repo) Delivery(ctx context.Context, id uuid.UUID) (domain.Delivery, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Delivery{}, err
	}
	r, err := qs.GetDelivery(ctx, id)
	if err != nil {
		return domain.Delivery{}, notFound(err)
	}
	return toDelivery(r), nil
}

// Deliveries implements app.Repository.
func (Repo) Deliveries(ctx context.Context, webhook uuid.UUID, after *app.Cursor, limit int) ([]domain.Delivery, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	p := sqlcgen.ListDeliveriesParams{WebhookID: webhook, Lim: int32(limit)} //nolint:gosec // bounded by the service
	if after != nil {
		at, id := after.At, after.ID
		p.AfterAt, p.AfterID = &at, &id
	}
	rows, err := qs.ListDeliveries(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Delivery, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDelivery(r))
	}
	return out, nil
}

// LastDeliveries implements app.Repository.
func (Repo) LastDeliveries(ctx context.Context) (map[uuid.UUID]domain.Delivery, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.LastDeliveries(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.Delivery, len(rows))
	for _, r := range rows {
		out[r.WebhookID] = toDelivery(r)
	}
	return out, nil
}

// Record implements app.Repository.
func (Repo) Record(ctx context.Context, a app.Attempt) (bool, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	_, err = qs.RecordAttempt(ctx, sqlcgen.RecordAttemptParams{
		Status: a.Status, Code: toInt4(a.Code), DurationMs: toInt4(a.DurationMs), Error: a.Error,
		NextAttemptAt: a.NextAt, DeliveredAt: a.DeliveredAt, Now: a.At, ID: a.DeliveryID, Round: a.Round, Attempts: a.Attempts,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Redeliver implements app.Repository.
func (Repo) Redeliver(ctx context.Context, id uuid.UUID, now time.Time) (domain.Delivery, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Delivery{}, err
	}
	r, err := qs.Redeliver(ctx, sqlcgen.RedeliverParams{Now: &now, ID: id})
	if err != nil {
		return domain.Delivery{}, notFound(err)
	}
	return toDelivery(r), nil
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	return qs.ListTenantIDs(ctx)
}

// Purge implements app.Repository.
func (Repo) Purge(ctx context.Context, before time.Time) (int64, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	return qs.PurgeDeliveries(ctx, before)
}
