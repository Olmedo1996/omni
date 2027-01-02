package app

import (
	"context"
	"math"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
)

// The groups of the tone report (spec 0076): urgent is any reading with urgency; the others are
// the tone of a reading without it, and unread the conversations the AI never read.
var toneGroups = []string{"urgent", "negative", "neutral", "positive", "unread"}

// ToneGroup is one group of the tone report.
type ToneGroup struct {
	Tone          string
	Conversations int64
	Resolved      int64
	// ReplySeconds is the average time to the first reply of the answered ones; nil with none.
	ReplySeconds *int64
}

// ToneReport is the customer's tone in the conversations created in a range (spec 0076), as the
// AI last read it, and the priorities it raised for the tone.
type ToneReport struct {
	Range          domain.Range
	TimeZone       string
	Conversations  int64
	Groups         []ToneGroup
	PriorityRaises int64
}

// Tone is the tone report of a range, narrowed to a team or an inbox.
func (s *Service) Tone(ctx context.Context, q Query) (ToneReport, error) {
	a, err := s.begin(ctx, s.d.Auth.Reports)
	if err != nil {
		return ToneReport{}, err
	}
	var out ToneReport
	err = s.read(ctx, a, "tone", func(ctx context.Context, loc *time.Location, today time.Time) error {
		r, err := domain.ParseRange(q.From, q.To, today)
		if err != nil {
			return err
		}
		since, until := r.Instants(loc)
		rows, err := s.d.Repo.ToneRows(ctx, a.TenantID, q.Filter.Team, q.Filter.Inbox, since, until)
		if err != nil {
			return err
		}
		raises, err := s.d.Repo.TonePriorityRaises(ctx, a.TenantID, q.Filter.Team, q.Filter.Inbox, since, until)
		if err != nil {
			return err
		}
		out = summarizeTone(rows)
		out.Range, out.TimeZone, out.PriorityRaises = r, loc.String(), raises
		return nil
	})
	return out, err
}

// summarizeTone puts the rows into the groups, always all of them and in their order.
func summarizeTone(rows []ToneRow) ToneReport {
	type acc struct {
		conv, resolved, replied int64
		seconds                 float64
	}
	by := map[string]*acc{}
	for _, g := range toneGroups {
		by[g] = &acc{}
	}
	var out ToneReport
	for _, r := range rows {
		g := r.Tone
		switch {
		case r.Urgent:
			g = "urgent"
		case g == "none" || g == "":
			g = "unread"
		}
		a, ok := by[g]
		if !ok {
			continue
		}
		a.conv += r.Conversations
		a.resolved += r.Resolved
		a.replied += r.Replied
		a.seconds += r.ReplySeconds * float64(r.Replied)
		out.Conversations += r.Conversations
	}
	for _, g := range toneGroups {
		a := by[g]
		tg := ToneGroup{Tone: g, Conversations: a.conv, Resolved: a.resolved}
		if a.replied > 0 {
			avg := int64(math.Round(a.seconds / float64(a.replied)))
			tg.ReplySeconds = &avg
		}
		out.Groups = append(out.Groups, tg)
	}
	return out
}
