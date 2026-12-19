package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Day is the business hours of one day of the week (§5.7).
type Day struct {
	Mode   string `json:"mode"`             // closed, all_day or range
	Opens  string `json:"opens,omitempty"`  // range: "HH:MM"
	Closes string `json:"closes,omitempty"` // range: "HH:MM", after Opens
}

// Modes of a day.
const (
	DayClosed = "closed"
	DayAllDay = "all_day"
	DayRange  = "range"
)

// Schedule is the seven days, Sunday first. An empty schedule is always open.
type Schedule []Day

// MaxAutoReplyLen bounds the greeting and the out-of-office message.
const MaxAutoReplyLen = 1000

// AutoReplies is the business hours and automatic replies of an inbox (§5.7).
type AutoReplies struct {
	TimeZone    string // "" = the company's
	Hours       Schedule
	Greeting    string // "" = none
	OutOfOffice string // "" = none
	Version     int32
}

// Normalize validates the settings. loadZone checks a time zone name.
func (a AutoReplies) Normalize(loadZone func(string) error) (AutoReplies, error) {
	var errs []FieldError
	a.TimeZone = strings.TrimSpace(a.TimeZone)
	if a.TimeZone != "" && loadZone(a.TimeZone) != nil {
		errs = append(errs, FieldError{"time_zone", "invalid"})
	}
	if len(a.Hours) != 0 && len(a.Hours) != 7 {
		errs = append(errs, FieldError{"hours", "invalid"})
	}
	for i, d := range a.Hours {
		if !d.valid() {
			errs = append(errs, FieldError{fmt.Sprintf("hours[%d]", i), "invalid"})
		}
		if d.Mode != DayRange {
			a.Hours[i].Opens, a.Hours[i].Closes = "", ""
		}
	}
	for _, t := range []struct {
		field string
		v     *string
	}{{"greeting_message", &a.Greeting}, {"out_of_office_message", &a.OutOfOffice}} {
		*t.v = strings.TrimRight(*t.v, " \t\r\n")
		if strings.TrimSpace(*t.v) == "" {
			*t.v = ""
		}
		if utf8.RuneCountInString(*t.v) > MaxAutoReplyLen || hasControl(*t.v, true) {
			errs = append(errs, FieldError{t.field, "invalid"})
		}
	}
	if len(errs) > 0 {
		return AutoReplies{}, &ValidationError{Fields: errs}
	}
	return a, nil
}

func (d Day) valid() bool {
	switch d.Mode {
	case DayClosed, DayAllDay:
		return true
	case DayRange:
		o, ok1 := minutes(d.Opens)
		c, ok2 := minutes(d.Closes)
		return ok1 && ok2 && c > o
	}
	return false
}

// minutes reads "HH:MM" as minutes after midnight.
func minutes(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// Inside reports whether t falls in the business hours, read in loc.
func (s Schedule) Inside(t time.Time, loc *time.Location) bool {
	if len(s) != 7 {
		return true
	}
	t = t.In(loc)
	d := s[int(t.Weekday())]
	switch d.Mode {
	case DayAllDay:
		return true
	case DayRange:
		o, _ := minutes(d.Opens)
		c, _ := minutes(d.Closes)
		m := t.Hour()*60 + t.Minute()
		return m >= o && m < c
	}
	return false
}

// NextOpening is the next time after t at which the hours open, read in loc; false when
// the schedule is never open (every day closed). An empty schedule is always open: the
// answer is t itself.
func (s Schedule) NextOpening(t time.Time, loc *time.Location) (time.Time, bool) {
	if len(s) != 7 {
		return t, true
	}
	t = t.In(loc)
	for i := 0; i <= 7; i++ {
		day := time.Date(t.Year(), t.Month(), t.Day()+i, 0, 0, 0, 0, loc)
		d := s[int(day.Weekday())]
		var open time.Time
		switch d.Mode {
		case DayAllDay:
			open = day
		case DayRange:
			o, _ := minutes(d.Opens)
			open = day.Add(time.Duration(o) * time.Minute)
		default:
			continue
		}
		if open.After(t) {
			return open, true
		}
	}
	return time.Time{}, false
}

// Today is the calendar day of t in loc, as the out-of-office record keys it (§6).
func Today(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
