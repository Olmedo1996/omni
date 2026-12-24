package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParseRange(t *testing.T) {
	today := day("2026-12-19")
	r, err := ParseRange("2026-12-13", "2026-12-19", today)
	if err != nil || r.Days() != 7 {
		t.Fatalf("seven days: %v %v", r, err)
	}
	prev := r.Previous()
	if !prev.From.Equal(day("2026-12-06")) || !prev.To.Equal(day("2026-12-12")) {
		t.Errorf("previous %v", prev)
	}
	for _, c := range []struct{ from, to, field string }{
		{"x", "2026-12-19", "from"},
		{"2026-12-19", "y", "to"},
		{"2026-12-19", "2026-12-18", "to"},   // backwards
		{"2026-12-19", "2026-12-20", "to"},   // future
		{"2025-12-18", "2026-12-19", "from"}, // 367 days
	} {
		_, err := ParseRange(c.from, c.to, today)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Code != "invalid_range" || fe.Field != c.field {
			t.Errorf("%s..%s: %v", c.from, c.to, err)
		}
	}
	if _, err := ParseRange("2025-12-19", "2026-12-19", today); err != nil {
		t.Errorf("366 days: %v", err)
	}
}

func TestInstants(t *testing.T) {
	loc, err := time.LoadLocation("America/Argentina/Buenos_Aires")
	if err != nil {
		t.Skip("no time zone data")
	}
	since, until := Range{From: day("2026-12-14"), To: day("2026-12-14")}.Instants(loc)
	if !since.Equal(time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)) || !until.Equal(time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("instants %v %v", since, until)
	}
	// 22:30 on Monday in Buenos Aires is Tuesday in UTC, but Monday for the company.
	if d := Date(time.Date(2026, 12, 15, 1, 30, 0, 0, time.UTC), loc); !d.Equal(day("2026-12-14")) {
		t.Errorf("company day %v", d)
	}
}

func TestGroupsAndBuckets(t *testing.T) {
	week := Range{From: day("2026-12-13"), To: day("2026-12-19")}
	if !GroupAllowed(GroupDay, week) || GroupAllowed(GroupWeek, week) || GroupAllowed(GroupMonth, week) {
		t.Error("a week groups by day only")
	}
	year := Range{From: day("2026-01-01"), To: day("2026-12-19")}
	if GroupAllowed(GroupDay, year) || DefaultGroup(year) != GroupWeek {
		t.Error("a year groups by week by default")
	}
	if n := len(Buckets(GroupDay, week)); n != 7 {
		t.Errorf("daily buckets %d", n)
	}
	// 2026-12-13 is a Sunday: its week starts on Monday the 7th, cut to the range.
	month := Range{From: day("2026-11-13"), To: day("2026-12-19")}
	b := Buckets(GroupWeek, month)
	if !b[0].Equal(month.From) || !b[1].Equal(day("2026-11-16")) {
		t.Errorf("weekly buckets %v", b[:2])
	}
	if got := BucketOf(GroupMonth, day("2026-12-19"), year); !got.Equal(day("2026-12-01")) {
		t.Errorf("month bucket %v", got)
	}
}

func TestFilterAndSums(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if n := (Filter{Agent: &a, Team: &b}).Count(); n != 2 {
		t.Errorf("two filters counted %d", n)
	}
	if d, id := (Filter{Team: &b}).Dimension(); d != DimensionTeam || id != b {
		t.Errorf("team dimension %s %s", d, id)
	}
	if d, id := (Filter{}).Dimension(); d != DimensionAll || id != uuid.Nil {
		t.Errorf("company dimension %s %s", d, id)
	}
	s := Sums{Count: 2, Seconds: 600, BizSeconds: 120}.Add(Sums{Count: 1, Seconds: 300})
	if avg := s.Average(false); avg == nil || *avg != 300 {
		t.Errorf("average %v", avg)
	}
	if avg := s.Average(true); avg == nil || *avg != 40 {
		t.Errorf("business average %v", avg)
	}
	// Sums added in another order differ in the last digit; the average does not.
	x := Sums{Count: 3, Seconds: 0.1 + 0.2 + 0.058199}
	y := Sums{Count: 3, Seconds: 0.058199 + 0.2 + 0.1}
	if *x.Average(false) != *y.Average(false) || *x.Average(false) != 0.1194 {
		t.Errorf("averages %v and %v, want 0.1194", *x.Average(false), *y.Average(false))
	}
	if (Sums{}).Average(false) != nil {
		t.Error("an empty average is not nil")
	}
}
