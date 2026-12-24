package app

import (
	"context"
	"errors"
	"strconv"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// classifyTags is how many of the company's tags the AI may choose from.
const classifyTags = 100

// Classify is the job of an ai_classify action (spec 0040): it asks the AI, outside any
// transaction, then adds the chosen tags (never removing the ones people set) and sets the
// priority as the rule, and writes the result into the rule's history. A retry after the
// result was written does nothing.
func (s *Service) Classify(ctx context.Context, j ClassifyJob) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != j.TenantID {
		return domain.ErrJobTenantMismatch
	}
	if s.d.Classifier == nil {
		return s.finishClassify(ctx, j, domain.ResultSkipped, domain.ReasonAINotConfigured, nil)
	}
	var tags []string
	pending := false
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		details, err := s.d.Repo.RunDetails(ctx, j.RunID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if j.Index >= len(details) || details[j.Index].Result != domain.ResultQueued {
			return nil
		}
		pending = true
		tags, err = s.d.Conversations.CompanyTags(ctx, classifyTags)
		return err
	}); err != nil || !pending {
		return err
	}
	key := j.RunID.String() + ":" + strconv.Itoa(j.Index)
	chosen, priority, reason, err := s.d.Classifier.Classify(ctx, j.ConversationID, j.RuleID, key, tags)
	if err != nil {
		return err
	}
	if reason != "" {
		return s.finishClassify(ctx, j, domain.ResultSkipped, reason, nil)
	}
	var steps []Step
	if len(chosen) > 0 {
		steps = append(steps, Step{Kind: StepAddTags, Tags: chosen})
	}
	if priority != "" && priority != "none" {
		steps = append(steps, Step{Kind: StepSetPriority, Priority: priority})
	}
	if len(steps) == 0 {
		return s.finishClassify(ctx, j, domain.ResultSkipped, domain.ReasonAINoResult, nil)
	}
	return s.finishClassify(ctx, j, "", "", steps)
}

// finishClassify applies the steps (when any) as the rule and writes the action's result, in
// one transaction under the conversation's row lock, unless an earlier attempt did.
func (s *Service) finishClassify(ctx context.Context, j ClassifyJob, result, reason string, steps []Step) error {
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Conversations.Lock(ctx, j.ConversationID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil
			}
			return err
		}
		details, err := s.d.Repo.RunDetails(ctx, j.RunID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if j.Index >= len(details) || details[j.Index].Result != domain.ResultQueued {
			return nil
		}
		if len(steps) > 0 {
			out, err := s.d.Conversations.Apply(ctx, Run{RuleID: j.RuleID, RuleName: j.RuleName, Depth: j.Depth}, j.ConversationID, steps)
			if err != nil {
				return err
			}
			result = domain.ResultUnchanged
			for _, sr := range out {
				switch {
				case sr.Applied:
					result, reason = domain.ResultApplied, ""
				case sr.Problem != "" && result != domain.ResultApplied:
					result, reason = domain.ResultSkipped, sr.Problem
				}
			}
		}
		details[j.Index].Result, details[j.Index].Reason = result, reason
		actionsApplied.Add(ctx, 1, metricAttrs(string(domain.ActionAIClassify), result))
		return s.d.Repo.SetRunDetails(ctx, j.RunID, details)
	})
}
