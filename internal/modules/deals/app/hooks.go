package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
)

// The events of the outgoing webhooks about deals (spec 0077).
const (
	WebhookDealCreated      = "deal.created"
	WebhookDealUpdated      = "deal.updated"
	WebhookDealStageChanged = "deal.stage_changed"
	WebhookDealWon          = "deal.won"
	WebhookDealLost         = "deal.lost"
	WebhookDealReopened     = "deal.reopened"
	WebhookDealDeleted      = "deal.deleted"
)

// Webhooks tells the outgoing webhooks of spec 0043 about a deal, in the transaction of ctx.
// Deals are of no inbox: inbox is always uuid.Nil.
type Webhooks interface {
	Wants(ctx context.Context, event string) (bool, error)
	Publish(ctx context.Context, event string, inbox uuid.UUID, data any) error
}

// StageChange is a deal that moved to another stage (spec 0077): the automation rules of the
// event deal_stage_changed act on its conversation.
type StageChange struct {
	EventID        uuid.UUID
	DealID         uuid.UUID
	ConversationID uuid.UUID
	PipelineID     uuid.UUID
	FromStageID    uuid.UUID
	StageID        uuid.UUID
}

// Automator is the automations module, set late with UseAutomator. Trigger runs in the
// transaction of ctx and queues the evaluation, which exists only if it commits.
type Automator interface {
	DealStageChanged(ctx context.Context, c StageChange) error
}

// UseWebhooks connects the outgoing webhooks.
func (s *Service) UseWebhooks(w Webhooks) { s.d.Webhooks = w }

// UseAutomator connects the automation rules.
func (s *Service) UseAutomator(a Automator) { s.d.Automator = a }

// DealData is the body of a deal event of the outgoing webhooks.
type DealData struct {
	ID              uuid.UUID  `json:"id"`
	Title           string     `json:"title"`
	PipelineID      uuid.UUID  `json:"pipeline_id"`
	PipelineName    string     `json:"pipeline_name"`
	StageID         uuid.UUID  `json:"stage_id"`
	StageName       string     `json:"stage_name"`
	FromStageID     *uuid.UUID `json:"from_stage_id,omitempty"`
	Status          string     `json:"status"`
	AmountCents     int64      `json:"amount_cents"`
	Currency        string     `json:"currency"`
	ContactID       uuid.UUID  `json:"contact_id"`
	ConversationID  *uuid.UUID `json:"conversation_id"`
	OwnerID         *uuid.UUID `json:"owner_id"`
	ExpectedCloseOn *string    `json:"expected_close_on"`
	LostReason      *string    `json:"lost_reason,omitempty"`
	ClosedAt        *time.Time `json:"closed_at"`
}

// webhookOf is the webhook event of a kind of deal event.
func webhookOf(kind string) string {
	switch kind {
	case "created":
		return WebhookDealCreated
	case "moved":
		return WebhookDealStageChanged
	case "won":
		return WebhookDealWon
	case "lost":
		return WebhookDealLost
	case "reopened":
		return WebhookDealReopened
	}
	return ""
}

// publish tells the webhooks that hear event about d, in the transaction of ctx. from is the
// stage it left, for a move.
func (s *Service) publish(ctx context.Context, event string, d domain.Deal, from *uuid.UUID) error {
	if s.d.Webhooks == nil || event == "" {
		return nil
	}
	ok, err := s.d.Webhooks.Wants(ctx, event)
	if err != nil || !ok {
		return err
	}
	p, err := s.d.Repo.Pipeline(ctx, d.PipelineID, false)
	if err != nil {
		return err
	}
	data := DealData{ID: d.ID, Title: d.Title, PipelineID: p.ID, PipelineName: p.Name, StageID: d.StageID, FromStageID: from,
		Status: string(d.Status), AmountCents: d.AmountCents, Currency: p.Currency, ContactID: d.ContactID,
		ConversationID: d.ConversationID, OwnerID: d.OwnerID, LostReason: d.LostReason, ClosedAt: d.ClosedAt}
	if st, ok := stageOf(p, d.StageID); ok {
		data.StageName = st.Name
	}
	if d.ExpectedCloseOn != nil {
		day := d.ExpectedCloseOn.Format(time.DateOnly)
		data.ExpectedCloseOn = &day
	}
	return s.d.Webhooks.Publish(ctx, event, uuid.Nil, data)
}

// automate tells the rules that a deal of a conversation changed stage.
func (s *Service) automate(ctx context.Context, event uuid.UUID, d domain.Deal, from uuid.UUID) error {
	if s.d.Automator == nil || d.ConversationID == nil || from == d.StageID {
		return nil
	}
	return s.d.Automator.DealStageChanged(ctx, StageChange{EventID: event, DealID: d.ID, ConversationID: *d.ConversationID,
		PipelineID: d.PipelineID, FromStageID: from, StageID: d.StageID})
}
