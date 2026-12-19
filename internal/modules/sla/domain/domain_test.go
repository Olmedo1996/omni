package domain

import (
	"errors"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func at(min int) time.Time       { return t0.Add(time.Duration(min) * time.Minute) }
func ptr(t time.Time) *time.Time { return &t }

func TestNormalize(t *testing.T) {
	p, err := Policy{Name: "  Empresa  ", Targets: Targets{FirstResponse: 900}}.Normalize()
	if err != nil || p.Name != "Empresa" {
		t.Fatalf("valid: %v %q", err, p.Name)
	}
	for name, bad := range map[string]Policy{
		"no target":  {Name: "x"},
		"too short":  {Name: "x", Targets: Targets{Resolution: 30}},
		"too long":   {Name: "x", Targets: Targets{Resolution: MaxTarget + 1}},
		"empty name": {Name: " ", Targets: Targets{Resolution: 600}},
		"control":    {Name: "a\x00b", Targets: Targets{Resolution: 600}},
	} {
		var v *ValidationError
		if _, err := bad.Normalize(); !errors.As(err, &v) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFirstResponse(t *testing.T) {
	tg := Targets{FirstResponse: 15 * 60}
	cases := []struct {
		name   string
		in     Input
		status Status
		misses int
	}{
		{"running", Input{Targets: tg, StartedAt: t0, Now: at(5)}, StatusRunning, 0},
		{"missed while waiting", Input{Targets: tg, StartedAt: t0, Now: at(16)}, StatusMissed, 1},
		{"answered in time", Input{Targets: tg, StartedAt: t0, FirstReplyAt: ptr(at(10)), Now: at(30)}, StatusHit, 0},
		{"answered late", Input{Targets: tg, StartedAt: t0, FirstReplyAt: ptr(at(20)), Now: at(30)}, StatusMissed, 1},
		{"answered before applying", Input{Targets: tg, StartedAt: t0, FirstReplyAt: ptr(at(-5)), Now: at(30)}, "", 0},
		{"resolved in time without a reply", Input{Targets: tg, StartedAt: t0, EndedAt: ptr(at(5)), EndReason: EndResolved, Now: at(60)}, StatusHit, 0},
		{"resolved late", Input{Targets: tg, StartedAt: t0, EndedAt: ptr(at(20)), EndReason: EndResolved, Now: at(60)}, StatusMissed, 1},
	}
	for _, c := range cases {
		r := Evaluate(c.in, AllDay{})
		if r.FirstResponse.Status != c.status || len(r.Misses) != c.misses {
			t.Errorf("%s: %v with %d misses", c.name, r.FirstResponse.Status, len(r.Misses))
		}
	}
	r := Evaluate(Input{Targets: tg, StartedAt: t0, Now: at(5)}, AllDay{})
	if r.NextCheck == nil || !r.NextCheck.Equal(at(15)) {
		t.Errorf("next check: %v", r.NextCheck)
	}
	if m := Evaluate(Input{Targets: tg, StartedAt: t0, Now: at(16)}, AllDay{}).Misses[0]; !m.MissedAt.Equal(at(15)) {
		t.Errorf("missed at the deadline: %v", m.MissedAt)
	}
}

func TestNextResponse(t *testing.T) {
	tg := Targets{NextResponse: 30 * 60}
	in := Input{Targets: tg, StartedAt: t0, FirstReplyAt: ptr(at(1)), Waits: []Interval{
		{From: at(10), To: ptr(at(20))}, // answered in 10 min
		{From: at(30), To: ptr(at(90))}, // answered after 60 min: missed
		{From: at(100)},                 // waiting
	}, Now: at(110)}
	r := Evaluate(in, AllDay{})
	if r.NextResponse.Status != StatusRunning || !r.NextResponse.DueAt.Equal(at(130)) {
		t.Fatalf("current wait: %+v", r.NextResponse)
	}
	if len(r.Misses) != 1 || r.Misses[0].Kind != NextResponse || !r.Misses[0].WaitStartedAt.Equal(at(30)) {
		t.Fatalf("misses: %+v", r.Misses)
	}
	in.Now = at(140)
	if r := Evaluate(in, AllDay{}); r.NextResponse.Status != StatusMissed || len(r.Misses) != 2 {
		t.Fatalf("second miss: %+v %d", r.NextResponse, len(r.Misses))
	}
	// Evaluating again gives the same misses: recording them twice changes nothing.
	a, b := Evaluate(in, AllDay{}), Evaluate(in, AllDay{})
	if len(a.Misses) != len(b.Misses) || !a.Misses[1].DueAt.Equal(b.Misses[1].DueAt) {
		t.Fatal("not deterministic")
	}
}

func TestResolutionPauses(t *testing.T) {
	tg := Targets{Resolution: 60 * 60}
	// 30 min running, 2 h pending, then running again: the deadline moves by the pause.
	in := Input{Targets: tg, StartedAt: t0, Pauses: []Interval{{From: at(30), To: ptr(at(150))}}, Now: at(160)}
	r := Evaluate(in, AllDay{})
	if r.Resolution.Status != StatusRunning || !r.Resolution.DueAt.Equal(at(180)) {
		t.Fatalf("after a pause: %+v", r.Resolution)
	}
	in.Pauses = []Interval{{From: at(30)}}
	if r := Evaluate(in, AllDay{}); r.Resolution.Status != StatusPaused || r.Resolution.DueAt != nil || r.NextCheck != nil {
		t.Fatalf("paused: %+v", r.Resolution)
	}
	in.Pauses, in.Now = nil, at(61)
	r = Evaluate(in, AllDay{})
	if r.Resolution.Status != StatusMissed || !r.Misses[0].MissedAt.Equal(at(60)) {
		t.Fatalf("missed: %+v %+v", r.Resolution, r.Misses)
	}
	in.Now, in.EndedAt, in.EndReason = at(200), ptr(at(50)), EndResolved
	if r := Evaluate(in, AllDay{}); r.Resolution.Status != StatusHit || r.Outcome != StatusHit {
		t.Fatalf("resolved in time: %+v %v", r.Resolution, r.Outcome)
	}
	in.EndReason = EndRemoved
	if r := Evaluate(in, AllDay{}); r.Outcome != "" {
		t.Fatalf("removed has no outcome: %v", r.Outcome)
	}
}

// openNine is an inbox open from 9 to 18 every day, in UTC.
type openNine struct{}

func (openNine) day(t time.Time) (time.Time, time.Time) {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return d.Add(9 * time.Hour), d.Add(18 * time.Hour)
}

func (o openNine) Add(from time.Time, seconds float64) (time.Time, bool) {
	left := time.Duration(seconds * float64(time.Second))
	for d := from; ; d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, time.UTC) {
		open, closes := o.day(d)
		if open.Before(d) {
			open = d
		}
		if closes.After(open) {
			if closes.Sub(open) >= left {
				return open.Add(left), true
			}
			left -= closes.Sub(open)
		}
	}
}

func (o openNine) Between(from, to time.Time) float64 {
	total := 0.0
	for d := from; d.Before(to); d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, time.UTC) {
		open, closes := o.day(d)
		if open.Before(d) {
			open = d
		}
		if closes.After(to) {
			closes = to
		}
		if closes.After(open) {
			total += closes.Sub(open).Seconds()
		}
	}
	return total
}

func TestBusinessHours(t *testing.T) {
	// A message at 20:00 with 15 min of first response: due at 9:15 the next day.
	start := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	r := Evaluate(Input{Targets: Targets{FirstResponse: 900, Resolution: 3600}, StartedAt: start, Now: start.Add(time.Hour)}, openNine{})
	want := time.Date(2026, 12, 19, 9, 15, 0, 0, time.UTC)
	if r.FirstResponse.Status != StatusRunning || !r.FirstResponse.DueAt.Equal(want) {
		t.Fatalf("first response: %+v", r.FirstResponse)
	}
	if !r.Resolution.DueAt.Equal(time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("resolution: %+v", r.Resolution)
	}
}
