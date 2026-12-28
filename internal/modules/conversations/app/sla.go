package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Timeline kinds of spec 0034.
const (
	EventSLAApplied = "sla_applied"
	EventSLARemoved = "sla_removed"
	EventSLAMissed  = "sla_missed"
)

// TriggerSLAMissed is the event rules hear when a target of an SLA is missed (spec 0034 §15 P7).
const TriggerSLAMissed = "sla_missed"

// SLALine is an SLA line of a conversation's history (spec 0034 §7): the policy in TargetID,
// the missed target in Reason. A person, a rule or, with neither, the system did it.
type SLALine struct {
	Conversation uuid.UUID
	Kind         string
	Policy       uuid.UUID
	Reason       string
	UserID       *uuid.UUID
	RuleID       *uuid.UUID
	RuleName     string
	At           time.Time
}

// SLAEvent records an SLA line in the transaction of ctx and announces the conversation. A
// missed target also notifies (spec 0030) and lets rules react (spec 0031).
func (s *Service) SLAEvent(ctx context.Context, l SLALine) error {
	switch l.Kind {
	case EventSLAApplied, EventSLARemoved, EventSLAMissed:
	default:
		return errors.New("conversations: not an SLA line")
	}
	c, err := s.d.Repo.Get(ctx, l.Conversation)
	if err != nil {
		return err
	}
	policy := l.Policy
	e := domain.Event{ID: s.d.IDs.New(), ConversationID: c.ID, Kind: l.Kind, ActorType: domain.ActorSystem,
		TargetID: &policy, Reason: l.Reason, CreatedAt: l.At}
	switch {
	case l.UserID != nil:
		e.ActorType, e.ActorID = domain.ActorUser, l.UserID
	case l.RuleID != nil:
		name := l.RuleName
		e.ActorType, e.ActorID, e.ActorLabel = domain.ActorAutomation, l.RuleID, &name
	}
	if err := s.d.Repo.InsertEvent(ctx, e); err != nil {
		return err
	}
	if l.Kind == EventSLAMissed {
		if s.d.Notifier != nil {
			if err := s.d.Notifier.Notify(ctx, NotifyEvent{Kind: EventSLAMissed, ConversationID: c.ID, EventID: e.ID,
				ActorType: domain.ActorSystem, TargetID: &policy, At: l.At}); err != nil {
				return err
			}
		}
		if err := s.automate(ctx, AutomationEvent{Kind: TriggerSLAMissed, ConversationID: c.ID, EventID: e.ID, At: l.At, SLATarget: l.Reason}); err != nil {
			return err
		}
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// CanSee reports whether the person of ctx may see the conversation, in the transaction of ctx.
func (s *Service) CanSee(ctx context.Context, conversation uuid.UUID) (bool, error) {
	_, ok, err := s.Visible(ctx, conversation)
	return ok, err
}

// Visible returns the conversation when the person of ctx may see it, in the transaction of
// ctx; false when it is not there or out of their scope (spec 0056).
func (s *Service) Visible(ctx context.Context, conversation uuid.UUID) (domain.Conversation, bool, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return domain.Conversation{}, false, err
	}
	c, err := s.d.Repo.Get(ctx, conversation)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Conversation{}, false, nil
	}
	if err != nil {
		return domain.Conversation{}, false, err
	}
	switch err := s.visible(ctx, a, c); {
	case errors.Is(err, domain.ErrNotFound):
		return domain.Conversation{}, false, nil
	case err != nil:
		return domain.Conversation{}, false, err
	}
	return c, true, nil
}

// SLATarget is one target of a running SLA: running, paused, hit or missed, with its due date
// when it has one.
type SLATarget struct {
	Status string
	DueAt  *time.Time
}

// SLASummary is the SLA a conversation runs now (spec 0034 §9), shown in the list and the
// conversation.
type SLASummary struct {
	PolicyID                                uuid.UUID
	PolicyName                              string
	StartedAt                               time.Time
	FirstResponse, NextResponse, Resolution SLATarget
}

// SLAReader is the SLA module (spec 0034), set late with UseSLA: the running SLA of each
// conversation that has one, read in the transaction of ctx.
type SLAReader interface {
	Running(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]SLASummary, error)
	// AtRisk lists the conversations whose SLA is at risk now (never nil).
	AtRisk(ctx context.Context) ([]uuid.UUID, error)
	// Breached lists the conversations whose running SLA missed a target (spec 0038 filter).
	Breached(ctx context.Context) ([]uuid.UUID, error)
}

// UseSLA connects the SLA module, which imports this one.
func (s *Service) UseSLA(r SLAReader) { s.d.SLA = r }

func (s *Service) slaOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]SLASummary, error) {
	if s.d.SLA == nil || len(ids) == 0 {
		return nil, nil
	}
	return s.d.SLA.Running(ctx, ids)
}
