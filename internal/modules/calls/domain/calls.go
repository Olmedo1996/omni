// Package domain holds the rules of calls (spec 0069) that need no infrastructure: the states
// of a call, why one was missed, the call settings of an inbox and which day hours apply.
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Status is the state of a call.
type Status string

// The states of a call. Every one but Ringing and InProgress is final.
const (
	StatusRinging    Status = "ringing"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
	StatusMissed     Status = "missed"
	StatusRejected   Status = "rejected" // the customer rejected a call the business started
	StatusFailed     Status = "failed"
	StatusNoAnswer   Status = "no_answer" // the customer did not answer a call the business started
)

// Live reports whether the call still rings or is in progress.
func (s Status) Live() bool { return s == StatusRinging || s == StatusInProgress }

// Reason says why a call ended without being answered, or why it ended badly.
type Reason string

// The reasons.
const (
	ReasonNobodyAnswered   Reason = "nobody_answered"
	ReasonNobodyAvailable  Reason = "nobody_available"
	ReasonRejected         Reason = "rejected" // every agent who rang rejected it
	ReasonOutsideHours     Reason = "outside_hours"
	ReasonCallsOff         Reason = "calls_off"
	ReasonCustomerRejected Reason = "customer_rejected"
	ReasonAgentLost        Reason = "agent_lost" // the agent's panel closed during the call
	ReasonProviderFailed   Reason = "provider_failed"
	ReasonCancelled        Reason = "cancelled" // the agent hung up a call they started before it was answered
)

// SendsMissedMessage reports whether a call missed for r gets the inbox's WhatsApp message:
// every missed call but those of an inbox with calls off.
func (r Reason) SendsMissedMessage() bool {
	switch r {
	case ReasonNobodyAnswered, ReasonNobodyAvailable, ReasonRejected, ReasonOutsideHours:
		return true
	}
	return false
}

// Directions of a call.
const (
	Inbound  = "inbound"
	Outbound = "outbound"
)

// ProviderWhatsApp is the only provider of spec 0069.
const ProviderWhatsApp = "whatsapp"

// Call is one call of a conversation.
type Call struct {
	ID, InboxID, ConversationID uuid.UUID
	Provider, ProviderCallID    string
	Direction                   string
	Status                      Status
	Reason                      Reason // "" when none
	StartedBy, AcceptedBy       *uuid.UUID
	RingingAt                   time.Time
	AnsweredAt, EndedAt         *time.Time
	Duration                    *int // seconds, once answered and ended
	SDPOffer                    string
	// SDPAnswer is the answer of the customer's phone to a call the agent started, kept until
	// it is answered or ends, for the agent's browser.
	SDPAnswer string
	ErrorCode string
	// Record says the inbox recorded calls when this one was answered (spec 0069 part 3);
	// Recording is how its recording stands, "" before the first part.
	Record         bool
	Recording      RecordingState
	RecordingType  string
	RecordingBytes int64
	CreatedAt      time.Time
}

// End is how a live call ends.
type End struct {
	Status    Status
	Reason    Reason
	Duration  *int
	At        time.Time
	ErrorCode string
}

// Ended returns how an answered call ends at at when the provider gives no duration: the
// time since it was answered.
func Ended(c Call, at time.Time, providerSeconds int) End {
	e := End{Status: StatusCompleted, At: at}
	switch {
	case providerSeconds > 0:
		d := providerSeconds
		e.Duration = &d
	case c.AnsweredAt != nil:
		d := int(at.Sub(*c.AnsweredAt).Round(time.Second) / time.Second)
		if d < 0 {
			d = 0
		}
		e.Duration = &d
	}
	return e
}

// Missed returns the end of a call nobody answered.
func Missed(r Reason, at time.Time) End { return End{Status: StatusMissed, Reason: r, At: at} }

// Ring is one agent a call rang.
type Ring struct {
	CallID, UserID uuid.UUID
	RangAt         time.Time
	RejectedAt     *time.Time
}

// MaxSDPLen bounds a session description.
const MaxSDPLen = 32 << 10

// ValidSDP reports whether s looks like a session description (RFC 8866): it starts with the
// version line and fits the bound. The provider checks the rest.
func ValidSDP(s string) bool {
	return len(s) > 0 && len(s) <= MaxSDPLen && strings.HasPrefix(s, "v=0") && utf8.ValidString(s)
}

// Settings are the call settings of a WhatsApp inbox.
type Settings struct {
	InboxID uuid.UUID
	Enabled bool
	// MissedMessage is what WhatsApp sends the customer after a missed call; "" sends none.
	MissedMessage      string
	UseInboxHours      bool
	CallbackPermission bool
	PermissionText     string
	Record, Transcribe bool
	Version            int
	UpdatedAt          time.Time
}

// Limits of the texts of the settings.
const (
	MaxMissedMessage  = 1000
	MaxPermissionText = 500
)

// Normalize trims the texts and checks them.
func (s Settings) Normalize() (Settings, error) {
	var bad []FieldError
	for _, t := range []struct {
		field string
		v     *string
		max   int
	}{{"missed_message", &s.MissedMessage, MaxMissedMessage}, {"permission_text", &s.PermissionText, MaxPermissionText}} {
		*t.v = strings.TrimSpace(*t.v)
		if utf8.RuneCountInString(*t.v) > t.max || strings.ContainsRune(*t.v, 0) {
			bad = append(bad, FieldError{Field: t.field, Code: "invalid"})
		}
	}
	if s.Transcribe && !s.Record {
		bad = append(bad, FieldError{Field: "transcribe", Code: "needs_record"})
	}
	if len(bad) > 0 {
		return Settings{}, &ValidationError{Fields: bad}
	}
	return s, nil
}

// ProviderChanged reports whether going from s to next changes what the provider must know.
func (s Settings) ProviderChanged(next Settings) bool {
	return s.Enabled != next.Enabled || s.UseInboxHours != next.UseInboxHours || s.CallbackPermission != next.CallbackPermission
}

// Day is the business hours of one day: closed, all day or one range ("HH:MM").
type Day struct {
	Mode, Opens, Closes string
}

// Modes of a day (those of the inbox's business hours, spec 0031).
const (
	DayClosed = "closed"
	DayAllDay = "all_day"
	DayRange  = "range"
)

// Hours are the business hours of an inbox: seven days, Sunday first. None is always open.
type Hours struct {
	Zone *time.Location
	Days []Day
}

// Open reports whether t falls in the hours.
func (h Hours) Open(t time.Time) bool {
	if len(h.Days) != 7 {
		return true
	}
	loc := h.Zone
	if loc == nil {
		loc = time.UTC
	}
	t = t.In(loc)
	d := h.Days[int(t.Weekday())]
	switch d.Mode {
	case DayAllDay:
		return true
	case DayRange:
		m := t.Hour()*60 + t.Minute()
		return m >= minutes(d.Opens) && m < minutes(d.Closes)
	}
	return false
}

func minutes(hhmm string) int {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

// Weekly is one range of a day of the week as the provider wants it: MONDAY…SUNDAY and
// "HHMM" times.
type Weekly struct{ Day, Open, Close string }

// Weekly returns the hours as ranges per day of the week, nil when they are always open.
// A day open all day runs from 0000 to 2359.
func (h Hours) Weekly() []Weekly {
	if len(h.Days) != 7 {
		return nil
	}
	names := []string{"SUNDAY", "MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY"}
	var out []Weekly
	for i, d := range h.Days {
		switch d.Mode {
		case DayAllDay:
			out = append(out, Weekly{Day: names[i], Open: "0000", Close: "2359"})
		case DayRange:
			out = append(out, Weekly{Day: names[i], Open: strings.ReplaceAll(d.Opens, ":", ""), Close: strings.ReplaceAll(d.Closes, ":", "")})
		}
	}
	return out
}

// Errors of the module.
var (
	ErrNotFound         = errors.New("calls: not found")
	ErrForbidden        = errors.New("calls: forbidden")
	ErrVersionConflict  = errors.New("calls: version conflict")
	ErrTaken            = errors.New("calls: another agent answered")
	ErrEnded            = errors.New("calls: the call ended")
	ErrAgentBusy        = errors.New("calls: the agent is in another call")
	ErrInvalidSDP       = errors.New("calls: invalid session description")
	ErrProviderFailed   = errors.New("calls: the provider refused")
	ErrProviderRejected = errors.New("calls: the provider refused the settings")
	ErrNotWhatsApp      = errors.New("calls: the inbox is not a WhatsApp inbox")
	ErrNotYours         = errors.New("calls: the call is another agent's")
	ErrCallsOff         = errors.New("calls: the inbox does not take calls")
	ErrPermissionNeeded = errors.New("calls: the customer has not allowed calls")
	ErrRecentlyAsked    = errors.New("calls: the customer was asked for permission in the last day")
	ErrNoAddress        = errors.New("calls: the contact has no WhatsApp number")
	// ErrNotYet is a provider's event about a call omni is still recording (its answer came
	// before omni stored the call): the event is tried again later.
	ErrNotYet = errors.New("calls: the call is not recorded yet")
)

// FieldError is one invalid field.
type FieldError struct{ Field, Code string }

// ValidationError lists the invalid fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "calls: validation failed" }

// Timings of the sweeps.
const (
	// RingTimeout is how long a call may ring before omni calls it missed when the provider
	// never said it ended (Meta gives up after 30 to 60 seconds).
	RingTimeout = 90 * time.Second
	// SweepEvery is how often the sweep looks for calls that rang too long or lost their agent.
	SweepEvery = 15 * time.Second
)
