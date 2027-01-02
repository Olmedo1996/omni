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
	// EventToneChanged is a new reading of the customer's tone by the AI (spec 0075): the tone
	// or its urgency changed.
	EventToneChanged Event = "tone_changed"
	// EventDealStageChanged is a deal of the conversation moved to another stage of its
	// pipeline by a person (spec 0077); won, lost and reopened are moves too.
	EventDealStageChanged Event = "deal_stage_changed"
	// EventNoTeamReply and EventNoCustomerReply wait (spec 0052 §5): nobody of the team
	// answered the contact, or the contact did not answer a person of the team, for the wait
	// of the rule.
	EventNoTeamReply     Event = "no_team_reply"
	EventNoCustomerReply Event = "no_customer_reply"
)

// Valid reports whether e is one of the events.
func (e Event) Valid() bool {
	switch e {
	case EventConversationCreated, EventMessageReceived, EventConversationAssigned, EventConversationResolved, EventConversationReopened,
		EventSLAMissed, EventCSATReceived, EventToneChanged, EventDealStageChanged, EventNoTeamReply, EventNoCustomerReply:
		return true
	}
	return false
}

// Waits reports whether rules of e carry a wait (spec 0052).
func (e Event) Waits() bool { return e == EventNoTeamReply || e == EventNoCustomerReply }

// The waits of rules (spec 0052 §5).
const (
	MinWaitMinutes = 10
	MaxWaitMinutes = 43200
	// WaitLateLimit: a wait due longer ago than this (after an outage) does not act.
	WaitLateLimit = 72 * time.Hour
	// WaitsKeptForDays is the retention of finished waits.
	WaitsKeptForDays = 30
	// WaitBatch is how many due waits one run of the job takes per company.
	WaitBatch = 200
)

// The reasons a wait did not act.
const (
	WaitEpisodeMoved = "episode_moved"
	WaitResolved     = "resolved"
	WaitExpired      = "expired"
	WaitRuleChanged  = "rule_changed"
)

// Wait is one armed wait of a rule in a conversation (spec 0052 §8).
type Wait struct {
	ID, TenantID, RuleID, ConversationID uuid.UUID
	Kind                                 Event
	EpisodeSeq                           int64
	DueAt                                time.Time
}

// WaitID is the event id a wait evaluates its rule with: one per wait, so a retry of the
// evaluation finds the run it already recorded.
func WaitID(wait uuid.UUID) uuid.UUID { return uuid.NewSHA1(wait, []byte("automation_wait")) }

// Episodes are the positions of the messages that started the open episodes of a
// conversation, 0 when there is none (spec 0052 §5).
type Episodes struct {
	// NoTeamReply: the first message of the contact after the last answer of the team.
	NoTeamReply int64
	// NoCustomerReply: the first message of a person of the team after the last message of
	// the contact.
	NoCustomerReply int64
	Resolved        bool
}

// Of is the episode of the kind of wait.
func (e Episodes) Of(kind Event) int64 {
	if kind == EventNoTeamReply {
		return e.NoTeamReply
	}
	return e.NoCustomerReply
}

// WaitVerdict says why a due wait must not act, or "" when its rule is evaluated now. now is
// when the job runs; r is the rule as it is now.
func WaitVerdict(w Wait, r Rule, e Episodes, now time.Time) string {
	switch {
	case !r.Active || r.Event != w.Kind || r.WaitMinutes == nil:
		return WaitRuleChanged
	case now.Sub(w.DueAt) > WaitLateLimit:
		return WaitExpired
	case e.Of(w.Kind) != w.EpisodeSeq:
		return WaitEpisodeMoved
	case e.Resolved && !r.Conditions.UsesStatus():
		return WaitResolved
	}
	return ""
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
	ID, TenantID uuid.UUID
	Name         string
	Description  string
	Event        Event
	Conditions   Group
	Actions      []Action
	// WaitMinutes is the wait of the two waiting events, nil for the others (spec 0052).
	WaitMinutes    *int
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
	WaitMinutes    *int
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
	switch {
	case f.Event.Waits() && f.WaitMinutes == nil:
		errs = append(errs, FieldError{"wait_minutes", "required"})
	case f.Event.Waits() && (*f.WaitMinutes < MinWaitMinutes || *f.WaitMinutes > MaxWaitMinutes):
		errs = append(errs, FieldError{"wait_minutes", "invalid"})
	case !f.Event.Waits() && f.WaitMinutes != nil:
		errs = append(errs, FieldError{"wait_minutes", "invalid"})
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
	Event       Event    `json:"event"`
	WaitMinutes *int     `json:"wait_minutes,omitempty"`
	Conditions  Group    `json:"conditions"`
	Actions     []Action `json:"actions"`
}

// SnapshotOf returns the stored copy of r.
func SnapshotOf(r Rule) ([]byte, error) {
	return json.Marshal(Snapshot{Event: r.Event, WaitMinutes: r.WaitMinutes, Conditions: r.Conditions, Actions: r.Actions})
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
