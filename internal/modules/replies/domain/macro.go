package domain

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ActionType is a kind of macro action (spec 0024 §5.4).
type ActionType string

// The catalogue. Automations (a later spec) reuse it.
const (
	ActionSendMessage ActionType = "send_message"
	ActionAddNote     ActionType = "add_note"
	ActionAddTags     ActionType = "add_tags"
	ActionRemoveTags  ActionType = "remove_tags"
	ActionSetPriority ActionType = "set_priority"
	ActionSetTeam     ActionType = "set_team"
	ActionAssign      ActionType = "assign"
	ActionResolve     ActionType = "resolve"
)

// AssignTo says who an assign action gives the conversation to.
type AssignTo string

// The targets of an assign action.
const (
	AssignMe     AssignTo = "me"     // whoever applies the macro
	AssignUser   AssignTo = "user"   // a given person
	AssignNobody AssignTo = "nobody" // back to the queue
)

// Priorities a set_priority action may set (spec 0018).
var priorities = map[string]bool{"none": true, "low": true, "medium": true, "high": true, "urgent": true}

// Tag limits, the same as conversation tags (spec 0018).
const (
	MaxTagsPerAction = 10
	MaxTagLen        = 32
)

// Action is one step of a macro. Only the fields of its type are set; it is stored as
// JSON with the same names.
type Action struct {
	Type     ActionType `json:"type"`
	Body     string     `json:"body,omitempty"`
	Tags     []string   `json:"tags,omitempty"`
	Priority string     `json:"priority,omitempty"`
	TeamID   *uuid.UUID `json:"team_id,omitempty"` // set_team: nil = out of its team
	To       AssignTo   `json:"to,omitempty"`
	UserID   *uuid.UUID `json:"user_id,omitempty"` // assign to a person
}

// Macro is a named, ordered list of actions.
type Macro struct {
	ID, TenantID uuid.UUID
	OwnerID      *uuid.UUID // nil = shared
	Name         string
	Actions      []Action
	Version      int32
	UpdatedBy    *uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Scope of the macro.
func (m Macro) Scope() Scope {
	if m.OwnerID == nil {
		return ScopeShared
	}
	return ScopePersonal
}

// References returns every team and person the actions name, whatever their type, to check
// that they exist in the company before the actions are normalised: an id of another
// company is an invalid action even where the type ignores it.
func References(actions []Action) (teams, users []uuid.UUID) {
	for _, a := range actions {
		if a.TeamID != nil {
			teams = append(teams, *a.TeamID)
		}
		if a.UserID != nil {
			users = append(users, *a.UserID)
		}
	}
	return teams, users
}

// NewMacroName validates and trims the name of a macro.
func NewMacroName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if c := checkLine(n, MaxNameLen); c != "" {
		return "", &ValidationError{Fields: []FieldError{{"name", c}}}
	}
	return n, nil
}

// NewActions validates the actions of a macro and returns them normalised: 1 to
// MaxActions, at most one send_message and one add_note, resolve at most once and last,
// known variables only, and the parameters of each type and nothing else.
func NewActions(in []Action) ([]Action, error) {
	if len(in) == 0 || len(in) > MaxActions {
		return nil, &ValidationError{Fields: []FieldError{{"actions", "count"}}}
	}
	out := make([]Action, len(in))
	counts := map[ActionType]int{}
	for i, a := range in {
		n, err := normalize(a)
		if err != nil {
			return nil, err
		}
		counts[a.Type]++
		if a.Type == ActionResolve && i != len(in)-1 {
			return nil, ErrInvalidAction
		}
		out[i] = n
	}
	if counts[ActionSendMessage] > 1 || counts[ActionAddNote] > 1 || counts[ActionResolve] > 1 {
		return nil, ErrInvalidAction
	}
	return out, nil
}

func normalize(a Action) (Action, error) {
	switch a.Type {
	case ActionSendMessage, ActionAddNote:
		body := strings.TrimRight(a.Body, " \t\r\n")
		if checkText(body) != "" {
			return Action{}, ErrInvalidAction
		}
		if CheckVariables(body) != "" {
			return Action{}, ErrUnknownVariable
		}
		return Action{Type: a.Type, Body: body}, nil
	case ActionAddTags, ActionRemoveTags:
		tags, ok := NormalizeTags(a.Tags)
		if !ok || len(tags) == 0 {
			return Action{}, ErrInvalidAction
		}
		return Action{Type: a.Type, Tags: tags}, nil
	case ActionSetPriority:
		if !priorities[a.Priority] {
			return Action{}, ErrInvalidAction
		}
		return Action{Type: a.Type, Priority: a.Priority}, nil
	case ActionSetTeam:
		if a.TeamID != nil && *a.TeamID == uuid.Nil {
			return Action{}, ErrInvalidAction
		}
		return Action{Type: a.Type, TeamID: a.TeamID}, nil
	case ActionAssign:
		switch a.To {
		case AssignMe, AssignNobody:
			return Action{Type: a.Type, To: a.To}, nil
		case AssignUser:
			if a.UserID == nil || *a.UserID == uuid.Nil {
				return Action{}, ErrInvalidAction
			}
			return Action{Type: a.Type, To: a.To, UserID: a.UserID}, nil
		}
		return Action{}, ErrInvalidAction
	case ActionResolve:
		return Action{Type: a.Type}, nil
	}
	return Action{}, ErrInvalidAction
}

// NormalizeTags trims and lowercases the tags and drops empty and repeated ones, like the
// tags of a conversation. ok is false for a tag longer than MaxTagLen or more than
// MaxTagsPerAction tags.
func NormalizeTags(in []string) ([]string, bool) {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if utf8.RuneCountInString(t) > MaxTagLen {
			return nil, false
		}
		seen[t] = true
		out = append(out, t)
	}
	return out, len(out) <= MaxTagsPerAction
}

// EncodeActions is the stored form of the actions.
func EncodeActions(a []Action) ([]byte, error) { return json.Marshal(a) }

// DecodeActions reads the stored form.
func DecodeActions(b []byte) ([]Action, error) {
	var a []Action
	err := json.Unmarshal(b, &a)
	return a, err
}

// Outcome of one action when a macro is applied.
type Outcome string

// The outcomes: applied changed something; unchanged means it was already so.
const (
	OutcomeApplied   Outcome = "applied"
	OutcomeUnchanged Outcome = "unchanged"
)

// Problem is why one action cannot be applied to a conversation.
type Problem struct {
	Index  int
	Action ActionType
	Reason string
}

// Reasons of a problem (spec 0024 §4).
const (
	ReasonVariableMissing    = "variable_missing"
	ReasonForbidden          = "forbidden"
	ReasonNotAssignable      = "not_assignable"
	ReasonUnknownTeam        = "unknown_team"
	ReasonConversationClosed = "conversation_resolved"
	ReasonReplyWindowClosed  = "reply_window_closed"
	ReasonContactBlocked     = "contact_blocked"
	ReasonNotAssignee        = "not_assignee"
	ReasonTooManyTags        = "too_many_tags"
	ReasonInvalid            = "invalid"
)

// NotApplicableError lists every action that cannot be applied; nothing was.
type NotApplicableError struct{ Problems []Problem }

func (e *NotApplicableError) Error() string {
	parts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		parts[i] = string(p.Action) + ": " + p.Reason
	}
	return "replies: macro not applicable (" + strings.Join(parts, ", ") + ")"
}
