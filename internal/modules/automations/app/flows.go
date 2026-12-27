package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
)

// FlowMatches evaluates the group of a Condition block of a flow (spec 0063) on the
// conversation, in the transaction of ctx (a job of its company). The group was normalized
// with domain.NormalizeFlowGroup; no message is read.
func (s *Service) FlowMatches(ctx context.Context, conversation uuid.UUID, g domain.Group) (bool, error) {
	cf, err := s.d.Conversations.Facts(ctx, conversation, nil)
	if err != nil {
		return false, err
	}
	cf.HasMessage, cf.MessageText, cf.MessageHasFiles, cf.ChosenOption = false, "", false, ""
	f, err := s.facts(ctx, cf, domain.Rule{Conditions: g})
	if err != nil {
		return false, err
	}
	return g.Matches(f), nil
}
