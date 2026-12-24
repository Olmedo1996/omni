// Package domain holds the rules of automation that need no infrastructure: events, the
// typed conditions and how they are evaluated, the closed list of actions, business hours,
// limits and errors (spec 0031).
package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Event is what a rule reacts to (§5.1).
type Event string

// The events of §5.1.
const (
	EventConversationCreated  Event = "conversation_created"
	EventMessageReceived      Event = "message_received"
	EventConversationAssigned Event = "conversation_assigned"
	EventConversationResolved Event = "conversation_resolved"
	EventConversationReopened Event = "conversation_reopened"
	// EventSLAMissed is a target of an SLA missed (spec 0034 §15 P7).
	EventSLAMissed Event = "sla_missed"
	// EventCSATReceived is a customer's rating of a satisfaction survey (spec 0042).
	EventCSATReceived Event = "csat_received"
)

// Valid reports whether e is one of the events.
func (e Event) Valid() bool {
	switch e {
	case EventConversationCreated, EventMessageReceived, EventConversationAssigned, EventConversationResolved, EventConversationReopened,
		EventSLAMissed, EventCSATReceived:
		return true
	}
	return false
}

// Limits (§5.6, §5.4).
const (
	MaxRules          = 100
	MaxNameLen        = 80
	MaxDescriptionLen = 500
	MaxConditions     = 20
	MaxValues         = 20
	MaxValueLen       = 100
	MaxActions        = 10
	MaxBodyLen        = 4096
	MaxTagsPerAction  = 10
	MaxTagLen         = 32
	MaxSnoozeHours    = 720
	// MaxDepth: events this deep are not evaluated (§5.4).
	MaxDepth = 3
	// MaxRunsPerHour a rule acts on one conversation (§5.4).
	MaxRunsPerHour = 5
	// TestSample and TestShown are how many conversations a test reads and shows (§4).
	TestSample = 100
	TestShown  = 20
	// RunsKeptForDays is the retention of the history (§8).
	RunsKeptForDays = 30
)

// Rule is an automation rule of a company.
type Rule struct {
	ID, TenantID   uuid.UUID
	Name           string
	Description    string
	Event          Event
	Conditions     Group
	Actions        []Action
	Position       int
	StopAfterMatch bool
	Active         bool
	Version        int32
	UpdatedBy      *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Fields are what a person writes of a rule.
type Fields struct {
	Name           string
	Description    string
	Event          Event
	Conditions     Group
	Actions        []Action
	StopAfterMatch bool
}

// Normalize validates the fields and returns them trimmed. A reference (inbox, person,
// team) is checked against the company by the caller.
func (f Fields) Normalize() (Fields, error) {
	f.Name = strings.TrimSpace(f.Name)
	f.Description = strings.TrimSpace(f.Description)
	var errs []FieldError
	switch n := utf8.RuneCountInString(f.Name); {
	case n == 0:
		errs = append(errs, FieldError{"name", "required"})
	case n > MaxNameLen || hasControl(f.Name, false):
		errs = append(errs, FieldError{"name", "invalid"})
	}
	if utf8.RuneCountInString(f.Description) > MaxDescriptionLen || hasControl(f.Description, true) {
		errs = append(errs, FieldError{"description", "invalid"})
	}
	if !f.Event.Valid() {
		errs = append(errs, FieldError{"event", "invalid"})
	}
	if len(errs) > 0 {
		return Fields{}, &ValidationError{Fields: errs}
	}
	g, err := f.Conditions.normalize(f.Event, 0, new(int), "conditions")
	if err != nil {
		return Fields{}, err
	}
	f.Conditions = g
	acts, err := NormalizeActions(f.Actions)
	if err != nil {
		return Fields{}, err
	}
	f.Actions = acts
	return f, nil
}

// Snapshot is the stored copy of a version of a rule, kept with each run (§5.6).
type Snapshot struct {
	Event      Event    `json:"event"`
	Conditions Group    `json:"conditions"`
	Actions    []Action `json:"actions"`
}

// SnapshotOf returns the stored copy of r.
func SnapshotOf(r Rule) ([]byte, error) {
	return json.Marshal(Snapshot{Event: r.Event, Conditions: r.Conditions, Actions: r.Actions})
}

func hasControl(s string, newlines bool) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		if newlines && (r == '\n' || r == '\r' || r == '\t') {
			return false
		}
		return unicode.IsControl(r)
	}) >= 0
}

// FieldError is one invalid field with a short code; Field is a path such as
// conditions.groups[0].conditions[2].values.
type FieldError struct{ Field, Code string }

// ValidationError lists invalid fields. It never carries the values.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "automations: invalid rule" }

// Errors of the use cases.
var (
	ErrNotFound        = errors.New("automations: not found")
	ErrNameTaken       = errors.New("automations: name taken")
	ErrVersionConflict = errors.New("automations: version conflict")
	ErrLimitReached    = errors.New("automations: limit reached")
	ErrInvalidOrder    = errors.New("automations: invalid order")
	ErrForbidden       = errors.New("automations: forbidden")
	// ErrJobTenantMismatch: the company of a job's metadata is not the one of its args.
	ErrJobTenantMismatch = errors.New("automations: job tenant does not match its args")
)
