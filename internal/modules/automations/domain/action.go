package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ActionType is a kind of action of a rule (§5.3): the actions of macros (spec 0024) plus
// snooze and automatic assignment.
type ActionType string

// The actions.
const (
	ActionSendMessage ActionType = "send_message"
	ActionAddNote     ActionType = "add_note"
	ActionAddTags     ActionType = "add_tags"
	ActionRemoveTags  ActionType = "remove_tags"
	ActionSetPriority ActionType = "set_priority"
	ActionSetTeam     ActionType = "set_team"
	ActionAssign      ActionType = "assign"
	ActionUnassign    ActionType = "unassign"
	ActionAutoAssign  ActionType = "auto_assign"
	ActionResolve     ActionType = "resolve"
	ActionSnooze      ActionType = "snooze"
	// ActionApplySLA applies an SLA policy (spec 0034).
	ActionApplySLA ActionType = "apply_sla"
	// ActionAIClassify lets the AI choose existing tags and a priority (spec 0040). It runs in
	// a job of its own after the rule: its result in the history starts as queued.
	ActionAIClassify ActionType = "ai_classify"
	// ActionAIAssist hands the conversation to the AI assistant, which answers the customer
	// until it hands it to people (spec 0048).
	ActionAIAssist ActionType = "ai_assist"
	// ActionStartFlow hands the conversation to a published flow (spec 0063).
	ActionStartFlow ActionType = "start_flow"
)

// SnoozeNextOpening snoozes until the next opening of the inbox's business hours.
const SnoozeNextOpening = "next_opening"

// Action is one step of a rule. Only the fields of its type are set.
type Action struct {
	Type     ActionType `json:"type"`
	Body     string     `json:"body,omitempty"`
	Tags     []string   `json:"tags,omitempty"`
	Priority string     `json:"priority,omitempty"`
	TeamID   *uuid.UUID `json:"team_id,omitempty"`   // set_team; nil = out of its team
	UserID   *uuid.UUID `json:"user_id,omitempty"`   // assign
	Hours    int        `json:"hours,omitempty"`     // snooze, unless Until
	Until    string     `json:"until,omitempty"`     // snooze: next_opening
	PolicyID *uuid.UUID `json:"policy_id,omitempty"` // apply_sla
	FlowID   *uuid.UUID `json:"flow_id,omitempty"`   // start_flow
	// Options make the message of send_message a message with options (spec 0062).
	Options *Options `json:"options,omitempty"`
}

// Options are the choices of a message a rule sends (spec 0062 §5): the conversations
// module checks them again when the message goes.
type Options struct {
	Items      []Option `json:"items"`
	ListButton string   `json:"list_button,omitempty"`
}

// Option is one choice of a message with options.
type Option struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// Limits of options (spec 0062 §5).
const (
	MaxOptions           = 10
	MaxOptionTitle       = 20
	MaxOptionDescription = 72
	MaxListButton        = 20
	MaxOptionsBody       = 1024
)

// normalizeOptions trims the options and checks their limits; "" when they are fine.
func normalizeOptions(o *Options) (*Options, string) {
	if o == nil {
		return nil, ""
	}
	if len(o.Items) == 0 || len(o.Items) > MaxOptions {
		return nil, "options"
	}
	out := &Options{ListButton: strings.TrimSpace(o.ListButton), Items: make([]Option, len(o.Items))}
	if utf8.RuneCountInString(out.ListButton) > MaxListButton || hasControl(out.ListButton, false) {
		return nil, "options"
	}
	seen := map[string]bool{}
	for i, it := range o.Items {
		t, d := strings.TrimSpace(it.Title), strings.TrimSpace(it.Description)
		f := Fold(t)
		if t == "" || utf8.RuneCountInString(t) > MaxOptionTitle || hasControl(t, false) || seen[f] ||
			utf8.RuneCountInString(d) > MaxOptionDescription || hasControl(d, false) {
			return nil, "options"
		}
		seen[f] = true
		out.Items[i] = Option{Title: t, Description: d}
	}
	return out, ""
}

// NormalizeActions validates the actions and returns them normalised: 1 to MaxActions; at
// most one send_message, one add_note and one snooze; resolve at most once and last, never
// with snooze. The variables of a text are checked by the caller.
func NormalizeActions(in []Action) ([]Action, error) {
	if len(in) == 0 || len(in) > MaxActions {
		return nil, invalid("actions", "count")
	}
	out := make([]Action, len(in))
	counts := map[ActionType]int{}
	for i, a := range in {
		n, code := normalizeAction(a)
		if code != "" {
			return nil, invalid(fmt.Sprintf("actions[%d]", i), code)
		}
		counts[a.Type]++
		if a.Type == ActionResolve && i != len(in)-1 {
			return nil, invalid(fmt.Sprintf("actions[%d]", i), "resolve_last")
		}
		out[i] = n
	}
	switch {
	case counts[ActionSendMessage] > 1 || counts[ActionAddNote] > 1 || counts[ActionResolve] > 1 || counts[ActionSnooze] > 1 ||
		counts[ActionApplySLA] > 1 || counts[ActionAIClassify] > 1 || counts[ActionAIAssist] > 1 || counts[ActionStartFlow] > 1:
		return nil, invalid("actions", "repeated")
	case counts[ActionResolve] > 0 && counts[ActionSnooze] > 0:
		return nil, invalid("actions", "resolve_and_snooze")
	case counts[ActionAIAssist] > 0 && counts[ActionResolve]+counts[ActionSnooze]+counts[ActionAssign]+counts[ActionAutoAssign] > 0:
		// The assistant attends a pending conversation with nobody on it.
		return nil, invalid("actions", "ai_assist_conflict")
	case counts[ActionStartFlow] > 0 && counts[ActionResolve]+counts[ActionSnooze]+counts[ActionAssign]+counts[ActionAutoAssign]+counts[ActionAIAssist] > 0:
		// A flow, like the assistant, attends a pending conversation with nobody on it.
		return nil, invalid("actions", "start_flow_conflict")
	}
	return out, nil
}

func normalizeAction(a Action) (Action, string) {
	switch a.Type {
	case ActionSendMessage, ActionAddNote:
		body := strings.TrimRight(a.Body, " \t\r\n")
		switch {
		case strings.TrimSpace(body) == "":
			return Action{}, "required"
		case utf8.RuneCountInString(body) > MaxBodyLen || hasControl(body, true):
			return Action{}, "invalid"
		}
		if a.Options != nil {
			if a.Type != ActionSendMessage || utf8.RuneCountInString(body) > MaxOptionsBody {
				return Action{}, "options"
			}
			o, code := normalizeOptions(a.Options)
			if code != "" {
				return Action{}, code
			}
			return Action{Type: a.Type, Body: body, Options: o}, ""
		}
		return Action{Type: a.Type, Body: body}, ""
	case ActionAddTags, ActionRemoveTags:
		var tags []string
		seen := map[string]bool{}
		for _, t := range a.Tags {
			t = strings.ToLower(strings.TrimSpace(t))
			if t == "" || seen[t] {
				continue
			}
			if utf8.RuneCountInString(t) > MaxTagLen || hasControl(t, false) {
				return Action{}, "invalid"
			}
			seen[t] = true
			tags = append(tags, t)
		}
		if len(tags) == 0 || len(tags) > MaxTagsPerAction {
			return Action{}, "invalid"
		}
		return Action{Type: a.Type, Tags: tags}, ""
	case ActionSetPriority:
		for _, p := range priorities {
			if a.Priority == p {
				return Action{Type: a.Type, Priority: p}, ""
			}
		}
		return Action{}, "invalid"
	case ActionSetTeam:
		return Action{Type: a.Type, TeamID: a.TeamID}, ""
	case ActionAssign:
		if a.UserID == nil || *a.UserID == uuid.Nil {
			return Action{}, "required"
		}
		return Action{Type: a.Type, UserID: a.UserID}, ""
	case ActionApplySLA:
		if a.PolicyID == nil || *a.PolicyID == uuid.Nil {
			return Action{}, "required"
		}
		return Action{Type: a.Type, PolicyID: a.PolicyID}, ""
	case ActionStartFlow:
		if a.FlowID == nil || *a.FlowID == uuid.Nil {
			return Action{}, "required"
		}
		return Action{Type: a.Type, FlowID: a.FlowID}, ""
	case ActionUnassign, ActionAutoAssign, ActionResolve, ActionAIClassify, ActionAIAssist:
		return Action{Type: a.Type}, ""
	case ActionSnooze:
		switch {
		case a.Until == SnoozeNextOpening:
			return Action{Type: a.Type, Until: SnoozeNextOpening}, ""
		case a.Until == "" && a.Hours >= 1 && a.Hours <= MaxSnoozeHours:
			return Action{Type: a.Type, Hours: a.Hours}, ""
		}
		return Action{}, "invalid"
	}
	return Action{}, "invalid"
}

// ActionRefs collects the people and teams the actions name.
func ActionRefs(actions []Action) References {
	var r References
	for _, a := range actions {
		if a.UserID != nil {
			r.Users = append(r.Users, *a.UserID)
		}
		if a.TeamID != nil {
			r.Teams = append(r.Teams, *a.TeamID)
		}
		if a.PolicyID != nil {
			r.Policies = append(r.Policies, *a.PolicyID)
		}
		if a.FlowID != nil {
			r.Flows = append(r.Flows, *a.FlowID)
		}
	}
	return r
}

// Skip reasons of an action that could not be applied, as the history shows them (§4).
const (
	ReasonForbidden          = "forbidden"
	ReasonNotAssignable      = "not_assignable"
	ReasonUnknownTeam        = "unknown_team"
	ReasonResolved           = "conversation_resolved"
	ReasonReplyWindowClosed  = "reply_window_closed"
	ReasonContactBlocked     = "contact_blocked"
	ReasonTooManyTags        = "too_many_tags"
	ReasonInvalid            = "invalid"
	ReasonNoOpeningScheduled = "no_opening"
	// The AI classification (spec 0040): no model, AI off, budget used up, the provider
	// failed, or nothing usable came back.
	ReasonAINotConfigured = "ai_not_configured"
	ReasonAIDisabled      = "ai_disabled"
	ReasonAIBudget        = "ai_budget_reached"
	ReasonAIProvider      = "ai_provider_error"
	ReasonAINoResult      = "ai_no_result"
	// ReasonOwned: the assistant was not given the conversation because a person has it
	// (spec 0048).
	ReasonOwned = "conversation_owned"
)

// Outcomes of a run (§8).
const (
	OutcomeActed        = "acted"
	OutcomeNoMatch      = "no_match"
	OutcomeSkippedLoop  = "skipped_loop"
	OutcomeSkippedDepth = "skipped_depth"
	OutcomeSkippedRate  = "skipped_rate"
)

// ActionResult is what one action did in a run: applied, already so (unchanged) or skipped
// with its reason.
type ActionResult struct {
	Index  int        `json:"index"`
	Type   ActionType `json:"type"`
	Result string     `json:"result"` // applied, unchanged, skipped
	Reason string     `json:"reason,omitempty"`
}

// Results of an action.
const (
	ResultApplied   = "applied"
	ResultUnchanged = "unchanged"
	ResultSkipped   = "skipped"
	// ResultQueued is an AI classification waiting for its job (spec 0040).
	ResultQueued = "queued"
)
