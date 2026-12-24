package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Timeline kinds of spec 0042: a survey sent, one that could not go (Reason says why) and a
// rating received (Reason holds it, "1" to "5"). TargetID names the survey.
const (
	EventCSATSent     = "csat_sent"
	EventCSATNotSent  = "csat_not_sent"
	EventCSATReceived = "csat_received"
)

// TriggerCSATReceived is the event rules hear when a customer rates a conversation.
const TriggerCSATReceived = "csat_received"

// CSATLine is a survey line of a conversation's history (spec 0042 §7), always by the system.
type CSATLine struct {
	Conversation uuid.UUID
	Kind         string
	Survey       uuid.UUID
	Reason       string
	Rating       int
	At           time.Time
}

// CSATEvent records a survey line in the transaction of ctx and announces the conversation. A
// rating lets rules react (spec 0031).
func (s *Service) CSATEvent(ctx context.Context, l CSATLine) error {
	switch l.Kind {
	case EventCSATSent, EventCSATNotSent, EventCSATReceived:
	default:
		return errors.New("conversations: not a survey line")
	}
	c, err := s.d.Repo.Get(ctx, l.Conversation)
	if err != nil {
		return err
	}
	survey := l.Survey
	e := domain.Event{ID: s.d.IDs.New(), ConversationID: c.ID, Kind: l.Kind, ActorType: domain.ActorSystem,
		TargetID: &survey, Reason: l.Reason, CreatedAt: l.At}
	if err := s.d.Repo.InsertEvent(ctx, e); err != nil {
		return err
	}
	if l.Kind == EventCSATReceived {
		if err := s.automate(ctx, AutomationEvent{Kind: TriggerCSATReceived, ConversationID: c.ID, EventID: e.ID,
			At: l.At, CSATRating: l.Rating}); err != nil {
			return err
		}
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// SendSurvey sends the satisfaction survey of a resolution to the customer as the automatic
// reply "csat" of the inbox (spec 0042 §4), in the transaction of ctx: the one message that
// goes to a resolved conversation. sent is false, with a problem, when it cannot go (reply
// window closed, blocked contact); a repeat with the same client id sends nothing again.
func (s *Service) SendSurvey(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, "", domain.ErrForbidden
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: SurveySender})
	_, created, err := s.Send(ctx, conversation, SendInput{Kind: domain.KindMessage, Body: text, ClientMessageID: clientID, survey: true})
	if reason := stepProblem(err); reason != "" {
		return false, reason, nil
	}
	return created, "", err
}

// SurveySender labels the survey message as its sender (the conversation shows "Encuesta").
const SurveySender = "csat"
