package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
)

// WebhookCSATReceived is the event outgoing webhooks hear when a customer rates (spec 0043).
const WebhookCSATReceived = "csat.received"

// Webhooks is the outgoing webhooks module (spec 0043), set late with UseWebhooks. Both run
// in the transaction of ctx.
type Webhooks interface {
	Wants(ctx context.Context, event string) (bool, error)
	Publish(ctx context.Context, event string, inbox uuid.UUID, data any) error
}

// UseWebhooks connects the outgoing webhooks module.
func (s *Service) UseWebhooks(w Webhooks) { s.webhooks = w }

// WebhookRating is an answer in the body of a webhook (omni.v1).
type WebhookRating struct {
	SurveyID       uuid.UUID  `json:"survey_id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	InboxID        uuid.UUID  `json:"inbox_id"`
	AssigneeID     *uuid.UUID `json:"assignee_id"`
	TeamID         *uuid.UUID `json:"team_id"`
	Rating         int        `json:"rating"`
	Comment        string     `json:"comment"`
	AnsweredAt     time.Time  `json:"answered_at"`
}

func (s *Service) publishRating(ctx context.Context, sv domain.Survey, r domain.Response) error {
	if s.webhooks == nil {
		return nil
	}
	want, err := s.webhooks.Wants(ctx, WebhookCSATReceived)
	if err != nil || !want {
		return err
	}
	return s.webhooks.Publish(ctx, WebhookCSATReceived, sv.InboxID, map[string]any{"csat": WebhookRating{
		SurveyID: sv.ID, ConversationID: sv.ConversationID, InboxID: sv.InboxID, AssigneeID: sv.AssigneeID,
		TeamID: sv.TeamID, Rating: r.Rating, Comment: r.Comment, AnsweredAt: r.UpdatedAt.UTC(),
	}})
}
