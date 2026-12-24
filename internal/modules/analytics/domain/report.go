// Package domain holds the rules of reports (spec 0033): the facts and metrics, the ranges
// of days and their buckets, and the filters. Pure: no I/O.
package domain

import (
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

// Kinds of fact (§5.1); a daily aggregate's metric is the kind it sums.
const (
	FactCreated   = "conversation_created"
	FactReopened  = "conversation_reopened"
	FactResolved  = "conversation_resolved"
	FactFirst     = "first_response"
	FactReply     = "reply"
	FactReceived  = "message_received"
	FactSent      = "message_sent"
	DimensionAll  = "all"
	DimensionUser = "agent"
	DimensionTeam = "team"
	DimensionBox  = "inbox"
)

// Metric is a metric of the API: its fact, whether it is a time (average and median) and the
// date it counts by (§5.2).
type Metric struct {
	Name, Fact, CountedBy string
	Time                  bool
}

// Metrics of the API, in display order.
var Metrics = []Metric{
	{Name: "conversations_created", Fact: FactCreated, CountedBy: "created"},
	{Name: "conversations_resolved", Fact: FactResolved, CountedBy: "resolved"},
	{Name: "conversations_reopened", Fact: FactReopened, CountedBy: "reopened"},
	{Name: "messages_received", Fact: FactReceived, CountedBy: "message"},
	{Name: "messages_sent", Fact: FactSent, CountedBy: "message"},
	{Name: "first_response_time", Fact: FactFirst, CountedBy: "replied", Time: true},
	{Name: "resolution_time", Fact: FactResolved, CountedBy: "resolved", Time: true},
	{Name: "customer_waiting_time", Fact: FactReply, CountedBy: "replied", Time: true},
}

// MetricByName finds a metric of the API.
func MetricByName(name string) (Metric, bool) {
	for _, m := range Metrics {
		if m.Name == name {
			return m, true
		}
	}
	return Metric{}, false
}

// Errors of the module.
var (
	ErrTimeout   = errors.New("reports: timeout")
	ErrForbidden = errors.New("reports: forbidden")
)

// FieldError is a request field that is not valid: invalid_range or invalid_filter.
type FieldError struct{ Code, Field string }

func (e *FieldError) Error() string { return "reports: " + e.Code + ": " + e.Field }

// RateLimitedError is returned when a person asks too fast (§7).
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "reports: rate limited" }

// MaxDays bounds a range (§5.4).
const MaxDays = 366

// Range is a span of whole days of the company, both included.
type Range struct{ From, To time.Time }

// Days is how many days the range covers.
func (r Range) Days() int { return int(r.To.Sub(r.From).Hours()/24) + 1 }

// Previous is the range of the same length just before (§5.4).
func (r Range) Previous() Range {
	n := r.Days()
	return Range{From: r.From.AddDate(0, 0, -n), To: r.From.AddDate(0, 0, -1)}
}

// Instants are the first instant of From and the first instant after To, in loc.
func (r Range) Instants(loc *time.Location) (time.Time, time.Time) {
	since := time.Date(r.From.Year(), r.From.Month(), r.From.Day(), 0, 0, 0, 0, loc)
	until := time.Date(r.To.Year(), r.To.Month(), r.To.Day()+1, 0, 0, 0, 0, loc)
	return since, until
}

// Date is the calendar day of t in loc, as a date at midnight UTC.
func Date(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ParseRange reads from and to ("YYYY-MM-DD"), with today the company's day: from not after
// to, to not after today, at most MaxDays days.
func ParseRange(from, to string, today time.Time) (Range, error) {
	f, err1 := time.Parse(time.DateOnly, from)
	t, err2 := time.Parse(time.DateOnly, to)
	switch {
	case err1 != nil:
		return Range{}, &FieldError{"invalid_range", "from"}
	case err2 != nil:
		return Range{}, &FieldError{"invalid_range", "to"}
	case t.Before(f), t.After(today):
		return Range{}, &FieldError{"invalid_range", "to"}
	}
	r := Range{From: f, To: t}
	if r.Days() > MaxDays {
		return Range{}, &FieldError{"invalid_range", "from"}
	}
	return r, nil
}

// Groupings of a series.
const (
	GroupDay   = "day"
	GroupWeek  = "week"
	GroupMonth = "month"
)

// GroupAllowed says whether a range may be grouped that way (§5.4): by day up to 92 days, by
// week from 14 days, by month from 60 days.
func GroupAllowed(group string, r Range) bool {
	n := r.Days()
	switch group {
	case GroupDay:
		return n <= 92
	case GroupWeek:
		return n >= 14
	case GroupMonth:
		return n >= 60
	}
	return false
}

// DefaultGroup is by day for ranges a day grouping allows, otherwise by week.
func DefaultGroup(r Range) string {
	if GroupAllowed(GroupDay, r) {
		return GroupDay
	}
	return GroupWeek
}

// BucketOf is the first day of the bucket of day: the day, its Monday or the first of its
// month. A bucket never starts before the range.
func BucketOf(group string, day time.Time, r Range) time.Time {
	var b time.Time
	switch group {
	case GroupWeek:
		back := (int(day.Weekday()) + 6) % 7 // days since Monday
		b = day.AddDate(0, 0, -back)
	case GroupMonth:
		b = time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	default:
		b = day
	}
	if b.Before(r.From) {
		return r.From
	}
	return b
}

// Buckets are the first days of every bucket of the range, in order.
func Buckets(group string, r Range) []time.Time {
	var out []time.Time
	for d := r.From; !d.After(r.To); d = d.AddDate(0, 0, 1) {
		b := BucketOf(group, d, r)
		if len(out) == 0 || !out[len(out)-1].Equal(b) {
			out = append(out, b)
		}
	}
	return out
}

// Filter narrows a report to an agent, a team and an inbox; any of them may be set.
type Filter struct{ Agent, Team, Inbox *uuid.UUID }

// Count is how many of the three are set. With more than one, the report reads the facts:
// each daily aggregate has one dimension.
func (f Filter) Count() int {
	n := 0
	for _, v := range []*uuid.UUID{f.Agent, f.Team, f.Inbox} {
		if v != nil {
			n++
		}
	}
	return n
}

// Dimension is the daily aggregate a filter of one (or none) reads: the company, or the one
// it names.
func (f Filter) Dimension() (string, uuid.UUID) {
	switch {
	case f.Agent != nil:
		return DimensionUser, *f.Agent
	case f.Team != nil:
		return DimensionTeam, *f.Team
	case f.Inbox != nil:
		return DimensionBox, *f.Inbox
	}
	return DimensionAll, uuid.Nil
}

// Sums are the sums of one metric over a span.
type Sums struct {
	Count               int64
	Seconds, BizSeconds float64
}

// Add adds o.
func (s Sums) Add(o Sums) Sums {
	return Sums{Count: s.Count + o.Count, Seconds: s.Seconds + o.Seconds, BizSeconds: s.BizSeconds + o.BizSeconds}
}

// Average is the mean seconds, or nil without facts; business reads the business seconds.
func (s Sums) Average(business bool) *float64 {
	if s.Count == 0 {
		return nil
	}
	v := s.Seconds
	if business {
		v = s.BizSeconds
	}
	// Rounded to the microsecond: the sums are floats added in whatever order the rollup
	// read the facts, so two rollups of the same facts can differ in the last digit.
	v = math.Round(v/float64(s.Count)*1e6) / 1e6
	return &v
}
