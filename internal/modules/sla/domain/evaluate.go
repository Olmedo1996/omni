package domain

import (
	"slices"
	"time"
)

// Hours counts time on the clock of a policy: business hours of the inbox, or the whole day.
type Hours interface {
	// Add is the instant at which seconds have passed since from; false when it never comes
	// (an inbox closed every day).
	Add(from time.Time, seconds float64) (time.Time, bool)
	// Between is how many seconds between from and to count.
	Between(from, to time.Time) float64
}

// AllDay is the clock without business hours.
type AllDay struct{}

// Add implements Hours.
func (AllDay) Add(from time.Time, seconds float64) (time.Time, bool) {
	return from.Add(time.Duration(seconds * float64(time.Second))), true
}

// Between implements Hours.
func (AllDay) Between(from, to time.Time) float64 {
	if !to.After(from) {
		return 0
	}
	return to.Sub(from).Seconds()
}

// Interval is a span of time; To is nil while it lasts.
type Interval struct {
	From time.Time
	To   *time.Time
}

// End reasons of a cycle.
const (
	EndResolved = "resolved"
	EndRemoved  = "removed"
	EndReplaced = "replaced"
)

// Input is one cycle of an applied policy and what happened in it (§5.4).
type Input struct {
	Targets   Targets
	StartedAt time.Time
	EndedAt   *time.Time
	EndReason string
	// FirstReplyAt is the first human reply of the conversation's cycle; a reply before the
	// policy was applied does not count for it.
	FirstReplyAt *time.Time
	// Waits are the times the contact waited after a human reply (next response).
	Waits []Interval
	// Pauses are the times the conversation was pending or snoozed (resolution, §15 P5).
	Pauses []Interval
	Now    time.Time
}

// Status of a target.
type Status string

// Statuses of a target. "" is a target the policy does not have, or one not started yet.
const (
	StatusRunning Status = "running"
	StatusPaused  Status = "paused"
	StatusHit     Status = "hit"
	StatusMissed  Status = "missed"
)

// Target is what a target looks like now: its status and, while it runs, its deadline.
type Target struct {
	Status Status
	DueAt  *time.Time
}

// Miss is a target that was missed: at most once per kind in a cycle, and once per wait for
// the next response (§5.6).
type Miss struct {
	Kind          Kind
	WaitStartedAt *time.Time
	DueAt         time.Time
	MissedAt      time.Time
}

// Result is the evaluation of a cycle.
type Result struct {
	FirstResponse Target
	NextResponse  Target
	Resolution    Target
	Misses        []Miss
	// Outcome is "" while the cycle runs or when it was removed; hit or missed once resolved.
	Outcome Status
	// NextCheck is the nearest deadline still running: when to look again.
	NextCheck *time.Time
}

// Evaluate works out a cycle (§5.4–5.7). It is deterministic: the same input gives the same
// misses, so recording them again changes nothing.
func Evaluate(in Input, h Hours) Result {
	var r Result
	until := in.Now
	if in.EndedAt != nil && in.EndedAt.Before(until) {
		until = *in.EndedAt
	}
	ended := in.EndedAt != nil

	if t := in.Targets.FirstResponse; t > 0 {
		r.FirstResponse = firstResponse(in, h, float64(t), until, ended, &r.Misses)
	}
	if t := in.Targets.NextResponse; t > 0 {
		r.NextResponse = nextResponse(in, h, float64(t), until, &r.Misses)
	}
	if t := in.Targets.Resolution; t > 0 {
		r.Resolution = resolution(in, h, float64(t), until, ended, &r.Misses)
	}
	for _, t := range []Target{r.FirstResponse, r.NextResponse, r.Resolution} {
		if t.Status == StatusRunning && t.DueAt != nil && (r.NextCheck == nil || t.DueAt.Before(*r.NextCheck)) {
			d := *t.DueAt
			r.NextCheck = &d
		}
	}
	if ended && in.EndReason == EndResolved {
		r.Outcome = StatusHit
		if len(r.Misses) > 0 {
			r.Outcome = StatusMissed
		}
	}
	if ended {
		r.NextCheck = nil
	}
	return r
}

func firstResponse(in Input, h Hours, secs float64, until time.Time, ended bool, misses *[]Miss) Target {
	reply := in.FirstReplyAt
	if reply != nil && reply.Before(in.StartedAt) {
		return Target{} // answered before the policy applied: it does not count
	}
	due, ok := h.Add(in.StartedAt, secs)
	if !ok {
		return Target{Status: StatusRunning} // an inbox closed every day never runs out
	}
	switch {
	case reply != nil && !reply.After(due):
		return Target{Status: StatusHit, DueAt: &due}
	case reply != nil || until.After(due) || (!ended && !in.Now.Before(due)):
		*misses = append(*misses, Miss{Kind: FirstResponse, DueAt: due, MissedAt: due})
		return Target{Status: StatusMissed, DueAt: &due}
	case ended:
		return Target{Status: StatusHit, DueAt: &due}
	}
	return Target{Status: StatusRunning, DueAt: &due}
}

func nextResponse(in Input, h Hours, secs float64, until time.Time, misses *[]Miss) Target {
	waits := slices.Clone(in.Waits)
	slices.SortFunc(waits, func(a, b Interval) int { return a.From.Compare(b.From) })
	out := Target{}
	missed := false
	for _, w := range waits {
		if w.From.Before(in.StartedAt) || w.From.After(until) {
			continue
		}
		due, ok := h.Add(w.From, secs)
		if !ok {
			out = Target{Status: StatusRunning}
			continue
		}
		end := w.To
		if end == nil && in.EndedAt != nil {
			end = in.EndedAt
		}
		from := w.From
		switch {
		case end != nil && end.After(due), end == nil && !in.Now.Before(due):
			*misses = append(*misses, Miss{Kind: NextResponse, WaitStartedAt: &from, DueAt: due, MissedAt: due})
			missed = true
			out = Target{Status: StatusMissed, DueAt: &due}
		case end == nil:
			out = Target{Status: StatusRunning, DueAt: &due}
		default:
			out = Target{Status: StatusHit}
		}
	}
	if missed && out.Status != StatusRunning {
		out.Status = StatusMissed
	}
	return out
}

func resolution(in Input, h Hours, secs float64, until time.Time, ended bool, misses *[]Miss) Target {
	pauses := slices.Clone(in.Pauses)
	slices.SortFunc(pauses, func(a, b Interval) int { return a.From.Compare(b.From) })
	type seg struct{ from, to time.Time }
	var segs []seg
	cur := in.StartedAt
	paused := false
	for _, p := range pauses {
		if !p.From.Before(until) {
			break
		}
		if p.From.After(cur) {
			segs = append(segs, seg{cur, p.From})
		}
		if p.To == nil || !p.To.Before(until) {
			paused = true
			cur = until
			break
		}
		if p.To.After(cur) {
			cur = *p.To
		}
	}
	if !paused && until.After(cur) {
		segs = append(segs, seg{cur, until})
	}
	acc := 0.0
	for _, s := range segs {
		n := h.Between(s.from, s.to)
		if acc+n >= secs {
			if m, ok := h.Add(s.from, secs-acc); ok {
				*misses = append(*misses, Miss{Kind: Resolution, DueAt: m, MissedAt: m})
				return Target{Status: StatusMissed, DueAt: &m}
			}
		}
		acc += n
	}
	switch {
	case ended:
		return Target{Status: StatusHit}
	case paused:
		return Target{Status: StatusPaused}
	}
	// Running: the deadline is counted from the start of the current stretch.
	from := in.StartedAt
	accBefore := 0.0
	if len(segs) > 0 {
		last := segs[len(segs)-1]
		from = last.from
		accBefore = acc - h.Between(last.from, last.to)
	}
	due, ok := h.Add(from, secs-accBefore)
	if !ok {
		return Target{Status: StatusRunning}
	}
	return Target{Status: StatusRunning, DueAt: &due}
}
