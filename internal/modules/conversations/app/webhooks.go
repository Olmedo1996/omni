package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Events of conversations that outgoing webhooks hear (spec 0043 §5.5).
const (
	WebhookConversationCreated       = "conversation.created"
	WebhookConversationStatusChanged = "conversation.status_changed"
	WebhookConversationAssigned      = "conversation.assigned"
	WebhookMessageCreated            = "message.created"
)

// Webhooks is the outgoing webhooks module (spec 0043), set late with UseWebhooks. Both run
// in the transaction of ctx: a delivery exists only if the change commits. inbox filters
// which webhooks get the event.
type Webhooks interface {
	Wants(ctx context.Context, event string) (bool, error)
	Publish(ctx context.Context, event string, inbox uuid.UUID, data any) error
}

// UseWebhooks connects the outgoing webhooks module.
func (s *Service) UseWebhooks(w Webhooks) { s.webhooks = w }

// webhookOf maps a timeline kind to the webhook event it is, or "".
func webhookOf(kind string) string {
	switch kind {
	case domain.EventCreated:
		return WebhookConversationCreated
	case domain.EventResolved, domain.EventReopened, domain.EventSnoozed:
		return WebhookConversationStatusChanged
	case domain.EventClaimed, domain.EventAssigned, domain.EventTransferred, domain.EventUnassigned,
		domain.EventTeamChanged, domain.EventAutoAssigned, domain.EventReturnedToQueue:
		return WebhookConversationAssigned
	}
	return ""
}

// WebhookConversation is a conversation in the body of a webhook (omni.v1).
type WebhookConversation struct {
	ID               uuid.UUID      `json:"id"`
	Number           int64          `json:"number"`
	InboxID          uuid.UUID      `json:"inbox_id"`
	ContactID        uuid.UUID      `json:"contact_id"`
	Status           string         `json:"status"`
	Priority         string         `json:"priority"`
	AssigneeID       *uuid.UUID     `json:"assignee_id"`
	TeamID           *uuid.UUID     `json:"team_id"`
	SnoozedUntil     *time.Time     `json:"snoozed_until"`
	CustomAttributes map[string]any `json:"custom_attributes"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	ResolvedAt       *time.Time     `json:"resolved_at"`
}

// WebhookMessage is a message in the body of a webhook (omni.v1). Notes never go out.
type WebhookMessage struct {
	ID             uuid.UUID  `json:"id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	Direction      string     `json:"direction"`
	SenderType     string     `json:"sender_type"`
	SenderID       *uuid.UUID `json:"sender_id"`
	Body           string     `json:"body"`
	ContentType    string     `json:"content_type"`
	CreatedAt      time.Time  `json:"created_at"`
}

func toWebhookConversation(c domain.Conversation) WebhookConversation {
	attrs := c.CustomAttributes
	if attrs == nil {
		attrs = map[string]any{}
	}
	return WebhookConversation{
		ID: c.ID, Number: c.Number, InboxID: c.InboxID, ContactID: c.ContactID, Status: string(c.Status),
		Priority: string(c.Priority), AssigneeID: c.AssigneeID, TeamID: c.TeamID, SnoozedUntil: c.SnoozedUntil,
		CustomAttributes: attrs, CreatedAt: c.CreatedAt.UTC(), UpdatedAt: c.UpdatedAt.UTC(), ResolvedAt: c.ResolvedAt,
	}
}

// publishEvent tells the webhooks about a timeline event, in its transaction.
func (s *Service) publishEvent(ctx context.Context, repo Repository, e domain.Event) error {
	ev := webhookOf(e.Kind)
	if s.webhooks == nil || ev == "" {
		return nil
	}
	want, err := s.webhooks.Wants(ctx, ev)
	if err != nil || !want {
		return err
	}
	c, err := repo.Get(ctx, e.ConversationID)
	if err != nil {
		return err
	}
	return s.webhooks.Publish(ctx, ev, c.InboxID, map[string]any{
		"conversation": toWebhookConversation(c),
		"change":       map[string]any{"kind": e.Kind, "actor_type": e.ActorType, "actor_id": e.ActorID},
	})
}

// publishMessage tells the webhooks about a stored message, in its transaction.
func (s *Service) publishMessage(ctx context.Context, m domain.Message) error {
	if s.webhooks == nil || m.Kind != domain.KindMessage {
		return nil
	}
	want, err := s.webhooks.Wants(ctx, WebhookMessageCreated)
	if err != nil || !want {
		return err
	}
	c, err := s.d.Repo.Get(ctx, m.ConversationID)
	if err != nil {
		return err
	}
	ct := m.ContentType
	if ct == "" {
		ct = domain.ContentText
	}
	return s.webhooks.Publish(ctx, WebhookMessageCreated, c.InboxID, map[string]any{
		"conversation": toWebhookConversation(c),
		"message": WebhookMessage{
			ID: m.ID, ConversationID: m.ConversationID, Direction: string(m.Direction), SenderType: m.SenderType,
			SenderID: m.SenderID, Body: m.Body, ContentType: ct, CreatedAt: m.CreatedAt.UTC(),
		},
	})
}
