package app

import (
	"context"
	"sort"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
)

// AssistantReport is what the AI assistant did in a range of days (spec 0048 §9): the
// attentions that started then, how many it handed over (and why), how many a person took
// (answering or stopping it) and how many ended without either.
type AssistantReport struct {
	Range    domain.Range
	TimeZone string
	Attended int64
	// HandedOff is the sum of Reasons.
	HandedOff int64
	Reasons   []ReasonCount
	TakenOver int64
	// WithoutHandoff still attend, or ended by a resolution, a snooze or an assignment.
	WithoutHandoff int64
}

// ReasonCount is how many attentions the assistant handed over for one reason.
type ReasonCount struct {
	Reason string
	Count  int64
}

// Assistant is the assistant report of a range, narrowed to a team or an inbox (the agent
// filter does not apply: the assistant is nobody's).
func (s *Service) Assistant(ctx context.Context, q Query) (AssistantReport, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return AssistantReport{}, err
	}
	var out AssistantReport
	err = s.read(ctx, a, "assistant", func(ctx context.Context, loc *time.Location, today time.Time) error {
		r, err := domain.ParseRange(q.From, q.To, today)
		if err != nil {
			return err
		}
		since, until := r.Instants(loc)
		rows, err := s.d.Repo.AssistantOutcomes(ctx, a.TenantID, q.Filter.Team, q.Filter.Inbox, since, until)
		if err != nil {
			return err
		}
		out = summarizeAssistant(rows)
		out.Range, out.TimeZone = r, loc.String()
		return nil
	})
	return out, err
}

// summarizeAssistant adds up the outcomes; the reasons go from the most frequent.
func summarizeAssistant(rows []AssistantOutcome) AssistantReport {
	var out AssistantReport
	reasons := map[string]int64{}
	for _, r := range rows {
		out.Attended += r.Count
		switch r.End {
		case "assistant_handoff":
			out.HandedOff += r.Count
			reasons[r.Reason] += r.Count
		case "assistant_stopped":
			out.TakenOver += r.Count
		default:
			out.WithoutHandoff += r.Count
		}
	}
	out.Reasons = make([]ReasonCount, 0, len(reasons))
	for k, v := range reasons {
		out.Reasons = append(out.Reasons, ReasonCount{Reason: k, Count: v})
	}
	sort.Slice(out.Reasons, func(i, j int) bool {
		if out.Reasons[i].Count != out.Reasons[j].Count {
			return out.Reasons[i].Count > out.Reasons[j].Count
		}
		return out.Reasons[i].Reason < out.Reasons[j].Reason
	})
	return out
}
