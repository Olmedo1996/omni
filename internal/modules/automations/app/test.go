package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
)

// TestMatch is a conversation a rule would act on, with the actions it would take.
type TestMatch struct {
	ConversationID uuid.UUID
	Number         int64
	ContactName    string
	Actions        []domain.Action
}

// TestResult is what testing a rule found (§4): of Sample conversations, Matched would
// match; Items are the first ones.
type TestResult struct {
	Sample, Matched int
	Items           []TestMatch
}

// Test evaluates the conditions of a rule, saved or not, against the latest conversations
// of the company, without changing anything (§4, P6). For a message event each one is read
// with the last message of its contact.
func (s *Service) Test(ctx context.Context, f domain.Fields) (TestResult, error) {
	if _, err := s.d.Auth.Authorize(ctx); err != nil {
		return TestResult{}, err
	}
	f, err := s.validate(f)
	if err != nil {
		return TestResult{}, err
	}
	var out TestResult
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.checkRefs(ctx, f); err != nil {
			return err
		}
		ids, err := s.d.Conversations.RecentIDs(ctx, domain.TestSample)
		if err != nil {
			return err
		}
		r := domain.Rule{Event: f.Event, Conditions: f.Conditions, Actions: f.Actions}
		out.Sample = len(ids)
		for _, id := range ids {
			cf, err := s.d.Conversations.Facts(ctx, id, nil)
			if err != nil {
				return err
			}
			if f.Event != domain.EventMessageReceived {
				cf.HasMessage, cf.MessageText, cf.MessageHasFiles = false, "", false
			}
			facts, err := s.facts(ctx, cf, r)
			if err != nil {
				return err
			}
			if !r.Conditions.Matches(facts) {
				continue
			}
			out.Matched++
			if len(out.Items) < domain.TestShown {
				name, _, _, err := s.d.Directory.Contact(ctx, cf.ContactID)
				if err != nil {
					return err
				}
				out.Items = append(out.Items, TestMatch{ConversationID: id, Number: cf.Number, ContactName: name, Actions: f.Actions})
			}
		}
		return nil
	})
	return out, err
}
