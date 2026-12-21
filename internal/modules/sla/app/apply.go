package app

import (
	"time"

	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// By is who applies or removes a policy: a person or a rule.
type By struct {
	UserID   *uuid.UUID
	RuleID   *uuid.UUID
	RuleName string
}

// Apply gives a conversation a policy, from now (administrators and supervisors who see it).
// Another running policy is replaced; its misses stay (§4).
func (s *Service) Apply(ctx context.Context, conversation, policy uuid.UUID) (Applied, error) {
	a, err := s.d.Auth.Apply(ctx)
	if err != nil {
		return Applied{}, err
	}
	var out Applied
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.canSee(ctx, conversation); err != nil {
			return err
		}
		user := a.UserID
		var err error
		out, err = s.apply(ctx, a.TenantID, conversation, policy, By{UserID: &user})
		return err
	})
	return out, err
}

// ApplyByRule is the apply_sla action of a rule (spec 0031), in the transaction of ctx, whose
// company is the rule's. A conversation that already runs the policy keeps its clocks, and a
// resolved one gets nothing: a rule never fails because of either.
func (s *Service) ApplyByRule(ctx context.Context, conversation, policy uuid.UUID, rule uuid.UUID, ruleName string) (bool, string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, "", errors.New("sla: no company in the context")
	}
	cur, found, err := s.d.Repo.ActiveSLA(ctx, conversation)
	if err != nil {
		return false, "", err
	}
	if found && cur.PolicyID == policy {
		return false, "", nil
	}
	_, err = s.apply(ctx, tenant, conversation, policy, By{RuleID: &rule, RuleName: ruleName})
	switch {
	case errors.Is(err, domain.ErrResolved):
		return false, ProblemResolved, nil
	case errors.Is(err, domain.ErrArchived), errors.Is(err, domain.ErrNotFound):
		return false, ProblemUnknownPolicy, nil
	}
	return err == nil, "", err
}

// Why a rule could not apply a policy, as the history of the rule shows it.
const (
	ProblemResolved      = "conversation_resolved"
	ProblemUnknownPolicy = "unknown_policy"
)

func (s *Service) apply(ctx context.Context, tenant, conversation, policy uuid.UUID, by By) (Applied, error) {
	st, err := s.d.Repo.ConversationState(ctx, conversation) // takes the conversation's lock
	if err != nil {
		return Applied{}, err
	}
	if st.Status == "resolved" {
		return Applied{}, domain.ErrResolved
	}
	p, err := s.d.Repo.GetPolicy(ctx, policy)
	if err != nil {
		return Applied{}, err
	}
	if p.ArchivedAt != nil {
		return Applied{}, domain.ErrArchived
	}
	now := s.d.Clock.Now()
	if cur, found, err := s.d.Repo.ActiveSLA(ctx, conversation); err != nil {
		return Applied{}, err
	} else if found {
		if err := s.end(ctx, cur, domain.EndReplaced); err != nil {
			return Applied{}, err
		}
	}
	n := NewApplied{
		ID: s.d.IDs.New(), ConversationID: conversation, PolicyID: p.ID, InboxID: st.InboxID, PolicyName: p.Name,
		Targets: p.Targets, BusinessHours: p.BusinessHours, StartedAt: now, ByType: "user", ByID: by.UserID,
	}
	if by.RuleID != nil {
		n.ByType, n.ByID = "automation", by.RuleID
	}
	if err := s.d.Repo.InsertSLA(ctx, tenant, n); err != nil {
		return Applied{}, err
	}
	// Applied while the conversation waits on the contact: the resolution clock starts paused.
	if st.Status == "pending" || st.Status == "snoozed" {
		if err := s.d.Repo.InsertPause(ctx, tenant, n.ID, now); err != nil {
			return Applied{}, err
		}
	}
	// Applied while the contact waits after a human reply: the next response runs from now.
	if p.Targets.NextResponse > 0 && st.AwaitingReplySince != nil && st.CycleRepliedAt != nil {
		if err := s.d.Repo.InsertWait(ctx, tenant, n.ID, now); err != nil {
			return Applied{}, err
		}
	}
	applied, err := s.d.Repo.GetSLA(ctx, n.ID)
	if err != nil {
		return Applied{}, err
	}
	if applied, err = s.evaluate(ctx, tenant, applied); err != nil {
		return Applied{}, err
	}
	return applied, s.timeline(ctx, TimelineEvent{Conversation: conversation, Kind: EventApplied, Policy: p.ID,
		UserID: by.UserID, RuleID: by.RuleID, RuleName: by.RuleName, At: now})
}

// Remove takes the running policy off a conversation (administrators and supervisors who
// see it). Its misses stay in the report.
func (s *Service) Remove(ctx context.Context, conversation uuid.UUID) error {
	a, err := s.d.Auth.Apply(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.canSee(ctx, conversation); err != nil {
			return err
		}
		if _, err := s.d.Repo.ConversationState(ctx, conversation); err != nil {
			return err
		}
		cur, found, err := s.d.Repo.ActiveSLA(ctx, conversation)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrNotFound
		}
		if err := s.end(ctx, cur, domain.EndRemoved); err != nil {
			return err
		}
		user := a.UserID
		return s.timeline(ctx, TimelineEvent{Conversation: conversation, Kind: EventRemoved, Policy: cur.PolicyID,
			UserID: &user, At: s.d.Clock.Now()})
	})
}

// end closes a running cycle and evaluates it a last time, so misses up to now are kept.
func (s *Service) end(ctx context.Context, cur Applied, reason string) error {
	now := s.d.Clock.Now()
	if err := s.d.Repo.EndSLA(ctx, cur.ID, reason, now); err != nil {
		return err
	}
	if err := s.d.Repo.CloseIntervals(ctx, cur.ID, now); err != nil {
		return err
	}
	tenant, _ := ptenancy.TenantID(ctx)
	ended, err := s.d.Repo.GetSLA(ctx, cur.ID)
	if err != nil {
		return err
	}
	_, err = s.evaluate(ctx, tenant, ended)
	return err
}

func (s *Service) canSee(ctx context.Context, conversation uuid.UUID) error {
	if s.d.Timeline == nil {
		return nil
	}
	ok, err := s.d.Timeline.CanSee(ctx, conversation)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Service) timeline(ctx context.Context, e TimelineEvent) error {
	if s.d.Timeline == nil {
		return nil
	}
	return s.d.Timeline.SLAEvent(ctx, e)
}

// AtRiskWithin is how soon a running target counts as at risk (§9).
const AtRiskWithin = 15 * time.Minute

// AtRiskLimit bounds the conversations of the at-risk view.
const AtRiskLimit = 500

// AtRisk lists the conversations whose SLA is at risk now (§9), in the transaction of ctx.
func (s *Service) AtRisk(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := s.d.Repo.AtRisk(ctx, s.d.Clock.Now().Add(AtRiskWithin), AtRiskLimit)
	if ids == nil && err == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

// Breached lists the conversations whose running SLA missed a target, for the filter of the
// inbox (spec 0038). It runs in the transaction of ctx and never returns nil.
func (s *Service) Breached(ctx context.Context) ([]uuid.UUID, error) {
	ids, err := s.d.Repo.Breached(ctx, AtRiskLimit)
	if ids == nil && err == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

// Current is the running SLA of each conversation, for the list and the conversation (§9).
// It runs in the transaction of ctx.
func (s *Service) Current(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]Applied, error) {
	if len(conversations) == 0 {
		return map[uuid.UUID]Applied{}, nil
	}
	return s.d.Repo.CurrentOf(ctx, conversations)
}
