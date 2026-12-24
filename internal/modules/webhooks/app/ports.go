// Package app holds the use cases of outgoing webhooks (spec 0043, part 2): the webhooks of a
// company, the deliveries of the events they hear, their tries and retries, and the purge.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
)

// Actor is who manages webhooks: an administrator of the company.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Authorizer checks integrations.manage.
type Authorizer interface {
	Manage(ctx context.Context) (Actor, error)
}

// Tx runs fn in a transaction of the company of ctx, or of no company.
type Tx interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
	WithoutTenant(ctx context.Context, why string, fn func(ctx context.Context) error) error
}

// Secrets are the signing secrets of a webhook as stored: sealed with the keyring.
type Secrets struct {
	Current   []byte
	KeyID     int16
	Prev      []byte
	PrevKeyID int16
	PrevUntil *time.Time
}

// Attempt is the result of one try to record.
type Attempt struct {
	DeliveryID  uuid.UUID
	Round       int32
	Attempts    int32 // the tries done before this one
	Status      string
	Code        *int32
	DurationMs  *int32
	Error       *string
	NextAt      *time.Time
	DeliveredAt *time.Time
	At          time.Time
}

// Repository persists webhooks and deliveries, in the transaction of ctx.
type Repository interface {
	Insert(ctx context.Context, w domain.Webhook, s Secrets) (domain.Webhook, error)
	List(ctx context.Context) ([]domain.Webhook, error)
	Count(ctx context.Context) (int, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Webhook, error)
	Lock(ctx context.Context, id uuid.UUID) (domain.Webhook, Secrets, error)
	Update(ctx context.Context, w domain.Webhook, version int32, now time.Time) (domain.Webhook, error)
	Delete(ctx context.Context, id uuid.UUID) (bool, error)
	Rotate(ctx context.Context, id uuid.UUID, version int32, s Secrets, now time.Time) (domain.Webhook, error)
	SetStatus(ctx context.Context, id uuid.UUID, status string, pausedAt, failingSince *time.Time, now time.Time) (domain.Webhook, error)
	SetFailingSince(ctx context.Context, id uuid.UUID, at *time.Time) error
	// Subscribed returns the active webhooks that hear event.
	Subscribed(ctx context.Context, event string) ([]domain.Webhook, error)

	InsertDelivery(ctx context.Context, d domain.Delivery) (domain.Delivery, error)
	Delivery(ctx context.Context, id uuid.UUID) (domain.Delivery, error)
	Deliveries(ctx context.Context, webhook uuid.UUID, after *Cursor, limit int) ([]domain.Delivery, error)
	LastDeliveries(ctx context.Context) (map[uuid.UUID]domain.Delivery, error)
	// Record stores a try if the delivery is still at it; false when another already did.
	Record(ctx context.Context, a Attempt) (bool, error)
	Redeliver(ctx context.Context, id uuid.UUID, now time.Time) (domain.Delivery, error)

	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
	Purge(ctx context.Context, before time.Time) (int64, error)
}

// Cursor is the position after the last delivery of a page.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// Sealer seals and opens secrets (the credentials keyring).
type Sealer interface {
	Seal(plaintext, aad []byte) ([]byte, int16, error)
	Open(blob, aad []byte, keyID int16) ([]byte, error)
}

// Request is one POST to a destination.
type Request struct {
	URL     string
	Headers map[string]string
	Body    string
}

// Response is what a destination answered: Code 0 when it did not answer; Error a fixed code.
type Response struct {
	Code     int
	Duration time.Duration
	Error    string
}

// Sender POSTs to destinations, outside any transaction.
type Sender interface {
	Send(ctx context.Context, r Request) Response
}

// AttemptJob is one try of a delivery.
type AttemptJob struct {
	TenantID   uuid.UUID
	DeliveryID uuid.UUID
	Round      int32
	Attempt    int32
}

// Enqueuer queues a try in the transaction of ctx, to run at at (now or later).
type Enqueuer interface {
	EnqueueAttempt(ctx context.Context, j AttemptJob, at time.Time) error
}

// Alerts tells the administrators that a webhook was paused, in the transaction of ctx.
type Alerts interface {
	WebhookPausedTx(ctx context.Context, id uuid.UUID, name string) error
}

// Inboxes says whether an inbox exists in the company of ctx, in its transaction.
type Inboxes interface {
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
}

// IDs makes ids.
type IDs interface{ New() uuid.UUID }
