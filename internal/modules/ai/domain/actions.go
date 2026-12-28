package domain

import (
	"encoding/json"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of the actions of the assistant (spec 0064 §5.3).
const (
	MaxActionsPerTurn  = 5
	MaxAllowedLabels   = 50
	MaxAllowedAttrs    = 20
	MaxAllowedTeams    = 20
	MaxTeamWhen        = 200
	MaxResolveMessage  = 500
	MaxHandoffNote     = 1000
	MaxActionValue     = 200
	MaxLabelLength     = 32
	maxActionNameShown = 60
)

// Kinds of a built-in action, as the model names them and the timeline records them.
const (
	ActionLabel     = "label"
	ActionPriority  = "priority"
	ActionContact   = "contact"
	ActionAttribute = "attribute"
)

// Actions are what the assistant may do in a conversation besides answering (spec 0064 §4.2).
// Each is off until the administrator turns it on; within each, only the allowed values.
type Actions struct {
	Labels         LabelsAction     `json:"labels"`
	Priority       Toggle           `json:"priority"`
	ContactFields  Toggle           `json:"contact_fields"`
	ConversationAt AttributesAction `json:"conversation_attributes"`
	Teams          TeamsAction      `json:"teams"`
	Resolve        ResolveAction    `json:"resolve"`
	// HandoffNote is on unless the administrator turns it off: Off, not On, so that a
	// company that never saved the actions has it.
	HandoffNote NoteAction `json:"handoff_note"`
}

// Toggle is an action with nothing to choose.
type Toggle struct {
	Enabled bool `json:"enabled"`
}

// LabelsAction lets it add the labels of Allowed.
type LabelsAction struct {
	Enabled bool     `json:"enabled"`
	Allowed []string `json:"allowed"`
}

// AttributesAction lets it fill the conversation attributes of Allowed (keys, spec 0038).
type AttributesAction struct {
	Enabled bool     `json:"enabled"`
	Allowed []string `json:"allowed"`
}

// TeamsAction lets it hand the conversation to one of the teams, each with when to use it.
type TeamsAction struct {
	Enabled bool         `json:"enabled"`
	Allowed []TeamChoice `json:"allowed"`
}

// TeamChoice is a team the assistant may hand over to and when.
type TeamChoice struct {
	TeamID uuid.UUID `json:"team_id"`
	When   string    `json:"when"`
}

// ResolveAction lets it resolve when the customer says the matter is settled, saying Message
// first.
type ResolveAction struct {
	Enabled bool   `json:"enabled"`
	Message string `json:"message"`
}

// NoteAction is the internal note to the team when it hands over.
type NoteAction struct {
	Off bool `json:"off"`
}

// Any is whether at least one action besides the handoff note is on.
func (a Actions) Any() bool {
	return a.Labels.Enabled || a.Priority.Enabled || a.ContactFields.Enabled || a.ConversationAt.Enabled ||
		a.Teams.Enabled || a.Resolve.Enabled
}

// Normalize trims what the administrator typed and drops empty and repeated values.
func (a Actions) Normalize() Actions {
	a.Labels.Allowed = uniq(a.Labels.Allowed, strings.ToLower)
	a.ConversationAt.Allowed = uniq(a.ConversationAt.Allowed, func(s string) string { return s })
	teams := make([]TeamChoice, 0, len(a.Teams.Allowed))
	seen := map[uuid.UUID]bool{}
	for _, t := range a.Teams.Allowed {
		if t.TeamID == uuid.Nil || seen[t.TeamID] {
			continue
		}
		seen[t.TeamID] = true
		teams = append(teams, TeamChoice{TeamID: t.TeamID, When: strings.TrimSpace(t.When)})
	}
	a.Teams.Allowed = teams
	a.Resolve.Message = strings.TrimSpace(a.Resolve.Message)
	return a
}

func uniq(in []string, norm func(string) string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = norm(strings.TrimSpace(v))
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// validate checks the actions an administrator saves.
func (a Actions) validate() []FieldError {
	var fields []FieldError
	bad := func(f, code string) { fields = append(fields, FieldError{Field: "actions." + f, Code: code}) }
	if len(a.Labels.Allowed) > MaxAllowedLabels {
		bad("labels", "length")
	}
	for _, l := range a.Labels.Allowed {
		if utf8.RuneCountInString(l) > MaxLabelLength {
			bad("labels", "length")
			break
		}
	}
	if a.Labels.Enabled && len(a.Labels.Allowed) == 0 {
		bad("labels", "required")
	}
	if len(a.ConversationAt.Allowed) > MaxAllowedAttrs {
		bad("conversation_attributes", "length")
	}
	for _, k := range a.ConversationAt.Allowed {
		if len(k) > MaxAttributeKey {
			bad("conversation_attributes", "invalid")
			break
		}
	}
	if a.ConversationAt.Enabled && len(a.ConversationAt.Allowed) == 0 {
		bad("conversation_attributes", "required")
	}
	if len(a.Teams.Allowed) > MaxAllowedTeams {
		bad("teams", "length")
	}
	for _, t := range a.Teams.Allowed {
		if utf8.RuneCountInString(t.When) > MaxTeamWhen {
			bad("teams", "length")
			break
		}
	}
	if a.Teams.Enabled && len(a.Teams.Allowed) == 0 {
		bad("teams", "required")
	}
	if n := utf8.RuneCountInString(a.Resolve.Message); n > MaxResolveMessage || (a.Resolve.Enabled && n == 0) {
		bad("resolve", "length")
	}
	return fields
}

// ActionsFromJSON reads the stored actions; anything unreadable is all off.
func ActionsFromJSON(b []byte) Actions {
	var a Actions
	if len(b) == 0 || json.Unmarshal(b, &a) != nil {
		return Actions{}
	}
	return a.Normalize()
}

// ActionsPrompt tells the model what it may do this turn, with the allowed values; teams by
// a number of the list, never their ids. It is empty when only the handoff note is on and the
// note goes with the handoff answer.
func ActionsPrompt(a Actions, teamName func(uuid.UUID) string) string {
	var b strings.Builder
	if !a.HandoffNote.Off {
		b.WriteString("\n\nWhen you hand over, add \"note\": a short internal note for the team with what the customer needs and what was already tried.")
	}
	if !a.Any() {
		return b.String()
	}
	b.WriteString("\n\nBesides answering you may take these actions, only when the conversation calls for them. Put them in \"actions\" of a reply: a list of {\"kind\":...} objects, at most 5:")
	if a.Labels.Enabled {
		fmt.Fprintf(&b, "\n- {\"kind\":\"label\",\"value\":\"<label>\"} adds a label, only one of: %s.", strings.Join(a.Labels.Allowed, ", "))
	}
	if a.Priority.Enabled {
		b.WriteString("\n- {\"kind\":\"priority\",\"value\":\"low|medium|high|urgent\"} sets how urgent the conversation is.")
	}
	if a.ContactFields.Enabled {
		b.WriteString("\n- {\"kind\":\"contact\",\"field\":\"name|email|phone\",\"value\":\"...\"} saves a detail the customer gave about themselves in this conversation.")
	}
	if a.ConversationAt.Enabled {
		fmt.Fprintf(&b, "\n- {\"kind\":\"attribute\",\"key\":\"<key>\",\"value\":...} fills a field of the conversation, only one of: %s.", strings.Join(a.ConversationAt.Allowed, ", "))
	}
	if a.Teams.Enabled {
		b.WriteString("\n\nInstead of answering you may hand the conversation to a team with {\"action\":\"handoff\",\"reason\":\"team\",\"team\":<number>}. The teams:")
		for i, t := range a.Teams.Allowed {
			name := truncate(teamName(t.TeamID), maxActionNameShown)
			if t.When != "" {
				fmt.Fprintf(&b, "\n%d. %s: %s", i+1, name, t.When)
			} else {
				fmt.Fprintf(&b, "\n%d. %s", i+1, name)
			}
		}
	}
	if a.Resolve.Enabled {
		b.WriteString("\n\nWhen the customer says the matter is settled and needs nothing else, answer {\"action\":\"resolve\"} and the conversation is closed with the company's goodbye.")
	}
	return b.String()
}

// ActionRequest is an action the model asked for.
type ActionRequest struct {
	Kind  string
	Field string // contact: name, email or phone; attribute: its key
	Value json.RawMessage
}

// Text is the value as text, for actions whose value is a string.
func (r ActionRequest) Text() string {
	var s string
	if json.Unmarshal(r.Value, &s) == nil {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(string(r.Value))
}

// Name is what the timeline shows of the action: its kind and the label, priority, field or key.
func (r ActionRequest) Name() string {
	switch r.Kind {
	case ActionContact, ActionAttribute:
		return truncate(r.Field, MaxAttributeKey)
	}
	return truncate(r.Text(), MaxActionValue)
}

// Permitted is an action that the settings allow, with its value checked.
type Permitted struct {
	ActionRequest
	// Label and Priority carry the value of those kinds.
	Label, Priority string
}

var actionPriorities = []string{"low", "medium", "high", "urgent"}

// Permit splits what the model asked for into what the settings allow and what they do not.
// The list in the prompt is no protection: every value is checked here (spec 0064 §5.3).
func Permit(a Actions, asked []ActionRequest) (ok []Permitted, refused []ActionRequest) {
	for i, r := range asked {
		if i >= MaxActionsPerTurn {
			refused = append(refused, asked[i:]...)
			break
		}
		switch r.Kind {
		case ActionLabel:
			l := strings.ToLower(r.Text())
			if a.Labels.Enabled && slices.Contains(a.Labels.Allowed, l) {
				ok = append(ok, Permitted{ActionRequest: r, Label: l})
				continue
			}
		case ActionPriority:
			p := strings.ToLower(r.Text())
			if a.Priority.Enabled && slices.Contains(actionPriorities, p) {
				ok = append(ok, Permitted{ActionRequest: r, Priority: p})
				continue
			}
		case ActionContact:
			if a.ContactFields.Enabled && validContactField(r.Field, r.Text()) {
				ok = append(ok, Permitted{ActionRequest: r})
				continue
			}
		case ActionAttribute:
			if a.ConversationAt.Enabled && slices.Contains(a.ConversationAt.Allowed, r.Field) && len(r.Value) > 0 && len(r.Value) <= 2*MaxActionValue {
				ok = append(ok, Permitted{ActionRequest: r})
				continue
			}
		}
		refused = append(refused, r)
	}
	return ok, refused
}

var phonePattern = regexp.MustCompile(`^\+?[0-9 ().-]{6,20}$`)

func validContactField(field, v string) bool {
	if v == "" || utf8.RuneCountInString(v) > MaxActionValue {
		return false
	}
	switch field {
	case "name":
		return true
	case "email":
		addr, err := mail.ParseAddress(v)
		return err == nil && addr.Address == v
	case "phone":
		return phonePattern.MatchString(v)
	}
	return false
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
