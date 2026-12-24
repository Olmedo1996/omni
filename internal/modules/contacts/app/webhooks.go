package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// Events of contacts that outgoing webhooks hear (spec 0043 §5.5).
const (
	WebhookContactCreated = "contact.created"
	WebhookContactUpdated = "contact.updated"
)

// Webhooks is the outgoing webhooks module (spec 0043), set late with UseWebhooks. Both run
// in the transaction of ctx: a delivery exists only if the change commits.
type Webhooks interface {
	Wants(ctx context.Context, event string) (bool, error)
	Publish(ctx context.Context, event string, data any) error
}

// UseWebhooks tells w about created and changed contacts, from the history every change writes.
func (s *Service) UseWebhooks(w Webhooks) {
	if w != nil {
		s.d.Repo = webhookRepo{Repository: s.d.Repo, w: w}
	}
}

// webhookEvent maps a history entry to the webhook event it is, or "".
func webhookEvent(k domain.EventKind) string {
	switch k {
	case domain.EventCreated:
		return WebhookContactCreated
	case domain.EventUpdated, domain.EventAttributesChanged:
		return WebhookContactUpdated
	}
	return ""
}

// WebhookContact is a contact in the body of a webhook (omni.v1).
type WebhookContact struct {
	ID               uuid.UUID      `json:"id"`
	Name             *string        `json:"name"`
	Email            *string        `json:"email"`
	Phone            *string        `json:"phone"`
	CustomAttributes map[string]any `json:"custom_attributes"`
	Blocked          bool           `json:"blocked"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// webhookRepo publishes the webhook event of each history entry, in its transaction.
type webhookRepo struct {
	Repository
	w Webhooks
}

func (r webhookRepo) InsertEvent(ctx context.Context, n NewEvent) error {
	if err := r.Repository.InsertEvent(ctx, n); err != nil {
		return err
	}
	ev := webhookEvent(n.Kind)
	if ev == "" {
		return nil
	}
	want, err := r.w.Wants(ctx, ev)
	if err != nil || !want {
		return err
	}
	c, err := r.Repository.GetContact(ctx, n.ContactID, LockNone)
	if err != nil {
		return err
	}
	attrs := c.CustomAttributes
	if attrs == nil {
		attrs = map[string]any{}
	}
	return r.w.Publish(ctx, ev, map[string]any{"contact": WebhookContact{
		ID: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, CustomAttributes: attrs, Blocked: c.IsBlocked(),
		CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(),
	}})
}
