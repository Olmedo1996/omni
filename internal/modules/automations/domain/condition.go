package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Group is a set of conditions joined by «todas» (all) or «alguna» (any), with at most one
// level of groups inside (§5.2). An empty group always matches.
type Group struct {
	Match      string      `json:"match"`
	Conditions []Condition `json:"conditions"`
	Groups     []Group     `json:"groups,omitempty"`
}

// How a group joins its parts.
const (
	MatchAll = "all"
	MatchAny = "any"
)

// Condition is one typed test on the conversation, its contact or the message of the event.
type Condition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
}

// The fields of §5.2.
const (
	FieldMessageText     = "message.text"
	FieldMessageHasFiles = "message.has_files"
	FieldInbox           = "inbox"
	FieldChannel         = "channel"
	FieldStatus          = "status"
	FieldPriority        = "priority"
	FieldTags            = "tags"
	FieldAssignee        = "assignee"
	FieldTeam            = "team"
	FieldContactName     = "contact.name"
	FieldContactEmail    = "contact.email"
	FieldContactPhone    = "contact.phone"
	FieldBusinessHours   = "business_hours"
	FieldFirstForContact = "first_conversation"
	// FieldSLATarget is the missed target of an SLA (spec 0034), only with sla_missed.
	FieldSLATarget = "sla_target"
	// FieldCSATRating is the rating of a survey (spec 0042), only with csat_received.
	FieldCSATRating = "csat_rating"
	// FieldChosenOption is the title of the option the message chose (spec 0062).
	FieldChosenOption = "message.chosen_option"
	// FieldTone is the customer's tone as the AI last read it (spec 0075): positive, neutral,
	// negative, or urgent for a reading with urgency.
	FieldTone = "tone"
	// FieldDealStage is the stage the deal moved to (spec 0077), only with deal_stage_changed.
	FieldDealStage = "deal_stage"
)

// The operators.
const (
	OpContainsAny = "contains_any"
	OpContainsNon = "contains_none"
	OpStartsWith  = "starts_with"
	OpContains    = "contains"
	OpIs          = "is"
	OpIn          = "in"
	OpNotIn       = "not_in"
	OpHasAny      = "has_any"
	OpHasNone     = "has_none"
	OpNone        = "none"
	OpPresent     = "present"
	OpAbsent      = "absent"
)

// valueKind is what the values of a field are.
type valueKind int

const (
	kindNone  valueKind = iota // no values
	kindWords                  // free text, 1 to MaxValues
	kindOne                    // free text, exactly one
	kindIDs                    // uuids, 1 to MaxValues
	kindEnum                   // one or more of a closed list
	kindBool                   // "true" or "false"
	kindHours                  // "inside" or "outside"
	kindTags                   // tags
)

type opSpec struct {
	values valueKind
	enum   []string
}

type fieldSpec struct {
	ops         map[string]opSpec
	messageOnly bool  // only with message_received
	only        Event // only with this event, when set
}

var (
	channels   = []string{"whatsapp", "telegram", "messenger", "instagram", "webchat", "simulator"}
	statuses   = []string{"open", "pending", "snoozed", "resolved"}
	priorities = []string{"none", "low", "medium", "high", "urgent"}
	slaTargets = []string{"first_response", "next_response", "resolution"}
	ratings    = []string{"1", "2", "3", "4", "5"}
	tones      = []string{"positive", "neutral", "negative", "urgent"}
	contactOps = map[string]opSpec{OpContains: {values: kindOne}, OpStartsWith: {values: kindOne}, OpPresent: {}, OpAbsent: {}}
)

var fields = map[string]fieldSpec{
	FieldMessageText: {messageOnly: true, ops: map[string]opSpec{
		OpContainsAny: {values: kindWords}, OpContainsNon: {values: kindWords}, OpStartsWith: {values: kindWords},
	}},
	FieldMessageHasFiles: {messageOnly: true, ops: map[string]opSpec{OpIs: {values: kindBool}}},
	FieldChosenOption:    {messageOnly: true, ops: map[string]opSpec{OpIn: {values: kindWords}, OpPresent: {}, OpAbsent: {}}},
	FieldInbox:           {ops: map[string]opSpec{OpIn: {values: kindIDs}, OpNotIn: {values: kindIDs}}},
	FieldChannel:         {ops: map[string]opSpec{OpIn: {values: kindEnum, enum: channels}}},
	FieldStatus:          {ops: map[string]opSpec{OpIn: {values: kindEnum, enum: statuses}}},
	FieldPriority:        {ops: map[string]opSpec{OpIn: {values: kindEnum, enum: priorities}}},
	FieldTags:            {ops: map[string]opSpec{OpHasAny: {values: kindTags}, OpHasNone: {values: kindTags}}},
	FieldAssignee:        {ops: map[string]opSpec{OpIn: {values: kindIDs}, OpNone: {}}},
	FieldTeam:            {ops: map[string]opSpec{OpIn: {values: kindIDs}, OpNone: {}}},
	FieldContactName:     {ops: contactOps},
	FieldContactEmail:    {ops: contactOps},
	FieldContactPhone:    {ops: contactOps},
	FieldBusinessHours:   {ops: map[string]opSpec{OpIs: {values: kindHours}}},
	FieldFirstForContact: {ops: map[string]opSpec{OpIs: {values: kindBool}}},
	FieldSLATarget:       {only: EventSLAMissed, ops: map[string]opSpec{OpIn: {values: kindEnum, enum: slaTargets}}},
	FieldCSATRating:      {only: EventCSATReceived, ops: map[string]opSpec{OpIn: {values: kindEnum, enum: ratings}}},
	FieldTone:            {ops: map[string]opSpec{OpIn: {values: kindEnum, enum: tones}, OpNotIn: {values: kindEnum, enum: tones}, OpAbsent: {}}},
	FieldDealStage:       {only: EventDealStageChanged, ops: map[string]opSpec{OpIn: {values: kindIDs}, OpNotIn: {values: kindIDs}}},
}

// normalize validates the group at depth (0 = the root), counting conditions in total.
func (g Group) normalize(event Event, depth int, total *int, path string) (Group, error) {
	if g.Match == "" {
		g.Match = MatchAll
	}
	if g.Match != MatchAll && g.Match != MatchAny {
		return Group{}, invalid(path+".match", "invalid")
	}
	if depth > 0 && len(g.Groups) > 0 {
		return Group{}, invalid(path+".groups", "too_deep")
	}
	out := Group{Match: g.Match, Conditions: make([]Condition, 0, len(g.Conditions))}
	for i, c := range g.Conditions {
		*total++
		if *total > MaxConditions {
			return Group{}, invalid("conditions", "too_many")
		}
		n, err := c.normalize(event, fmt.Sprintf("%s.conditions[%d]", path, i))
		if err != nil {
			return Group{}, err
		}
		out.Conditions = append(out.Conditions, n)
	}
	for i, sub := range g.Groups {
		n, err := sub.normalize(event, depth+1, total, fmt.Sprintf("%s.groups[%d]", path, i))
		if err != nil {
			return Group{}, err
		}
		out.Groups = append(out.Groups, n)
	}
	return out, nil
}

func (c Condition) normalize(event Event, path string) (Condition, error) {
	f, ok := fields[c.Field]
	if !ok {
		return Condition{}, invalid(path+".field", "invalid")
	}
	if (f.messageOnly && event != EventMessageReceived) || (f.only != "" && event != f.only) {
		return Condition{}, invalid(path+".field", "not_for_event")
	}
	op, ok := f.ops[c.Op]
	if !ok {
		return Condition{}, invalid(path+".op", "invalid")
	}
	vals, code := normalizeValues(op, c.Values)
	if code != "" {
		return Condition{}, invalid(path+".values", code)
	}
	return Condition{Field: c.Field, Op: c.Op, Values: vals}, nil
}

func normalizeValues(op opSpec, in []string) ([]string, string) {
	if op.values == kindNone {
		if len(in) > 0 {
			return nil, "invalid"
		}
		return nil, ""
	}
	var out []string
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		switch op.values {
		case kindIDs:
			id, err := uuid.Parse(v)
			if err != nil {
				return nil, "invalid"
			}
			v = id.String()
		case kindEnum:
			if !slices.Contains(op.enum, v) {
				return nil, "invalid"
			}
		case kindBool:
			if v != "true" && v != "false" {
				return nil, "invalid"
			}
		case kindHours:
			if v != "inside" && v != "outside" {
				return nil, "invalid"
			}
		case kindTags:
			v = strings.ToLower(v)
			if utf8.RuneCountInString(v) > MaxTagLen {
				return nil, "invalid"
			}
		}
		if v == "" || utf8.RuneCountInString(v) > MaxValueLen || hasControl(v, false) {
			return nil, "invalid"
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	switch {
	case len(out) == 0:
		return nil, "required"
	case len(out) > MaxValues:
		return nil, "too_many"
	case (op.values == kindOne || op.values == kindBool || op.values == kindHours) && len(out) != 1:
		return nil, "invalid"
	}
	return out, ""
}

func invalid(field, code string) error {
	return &ValidationError{Fields: []FieldError{{field, code}}}
}

// References are the inboxes, people and teams a group names, for the caller to check that
// they belong to the company.
type References struct {
	Inboxes, Users, Teams []uuid.UUID
	// Policies are the SLA policies of apply_sla actions (spec 0034); missing also when archived.
	Policies []uuid.UUID
	// Flows are the flows of start_flow actions (spec 0063); missing also when not published
	// or archived.
	Flows []uuid.UUID
}

// Refs collects the references of g.
func (g Group) Refs() References {
	var r References
	g.walk(func(c Condition) {
		var into *[]uuid.UUID
		switch c.Field {
		case FieldInbox:
			into = &r.Inboxes
		case FieldAssignee:
			into = &r.Users
		case FieldTeam:
			into = &r.Teams
		default:
			return
		}
		for _, v := range c.Values {
			if id, err := uuid.Parse(v); err == nil && !slices.Contains(*into, id) {
				*into = append(*into, id)
			}
		}
	})
	return r
}

func (g Group) walk(fn func(Condition)) {
	for _, c := range g.Conditions {
		fn(c)
	}
	for _, sub := range g.Groups {
		sub.walk(fn)
	}
}

// UsesHours reports whether g reads the business hours.
func (g Group) UsesHours() bool {
	uses := false
	g.walk(func(c Condition) { uses = uses || c.Field == FieldBusinessHours })
	return uses
}

// UsesStatus reports whether a condition reads the status of the conversation (spec 0052:
// a wait then still acts on a resolved conversation).
func (g Group) UsesStatus() bool {
	uses := false
	g.walk(func(c Condition) { uses = uses || c.Field == FieldStatus })
	return uses
}

// UsesContact reports whether g reads the contact's name, email or phone.
func (g Group) UsesContact() bool {
	uses := false
	g.walk(func(c Condition) {
		uses = uses || c.Field == FieldContactName || c.Field == FieldContactEmail || c.Field == FieldContactPhone
	})
	return uses
}

// Facts is what the conditions read (§5.2).
type Facts struct {
	InboxID      uuid.UUID
	Channel      string
	Status       string
	Priority     string
	Tags         []string
	AssigneeID   *uuid.UUID
	TeamID       *uuid.UUID
	ContactName  string
	ContactEmail string
	ContactPhone string
	// The message of the event; HasMessage false without one.
	HasMessage      bool
	MessageText     string
	MessageHasFiles bool
	// ChosenOption is the title of the option the message chose (spec 0062), "" for none.
	ChosenOption    string
	InsideHours     bool
	FirstForContact bool
	// SLATarget is the missed target of an sla_missed event, "" otherwise.
	SLATarget string
	// CSATRating is the rating of a csat_received event ("1" to "5"), "" otherwise.
	CSATRating string
	// Tone is the customer's tone as last read (positive, neutral, negative), "" before any
	// reading; ToneUrgent says the reading found urgency.
	Tone       string
	ToneUrgent bool
	// DealStage is the stage the deal of a deal_stage_changed event moved to, nil otherwise.
	DealStage *uuid.UUID
	// Missing holds the references that no longer exist in the company: a condition that
	// names one never matches (§5.2).
	Missing map[uuid.UUID]bool
}

// Matches evaluates g against f.
func (g Group) Matches(f Facts) bool {
	if len(g.Conditions) == 0 && len(g.Groups) == 0 {
		return true
	}
	all := g.Match != MatchAny
	for _, c := range g.Conditions {
		if ok := c.Matches(f); ok != all {
			return ok
		}
	}
	for _, sub := range g.Groups {
		if ok := sub.Matches(f); ok != all {
			return ok
		}
	}
	return all
}

// Matches evaluates one condition against f. A condition that names an inbox, person or
// team that no longer exists never matches (§5.2).
func (c Condition) Matches(f Facts) bool {
	if len(f.Missing) > 0 && (Group{Conditions: []Condition{c}}).Broken(f.Missing) {
		return false
	}
	switch c.Field {
	case FieldMessageText:
		if !f.HasMessage {
			return false
		}
		text := Fold(f.MessageText)
		switch c.Op {
		case OpContainsAny:
			return slices.ContainsFunc(c.Values, func(v string) bool { return strings.Contains(text, Fold(v)) })
		case OpContainsNon:
			return !slices.ContainsFunc(c.Values, func(v string) bool { return strings.Contains(text, Fold(v)) })
		case OpStartsWith:
			return slices.ContainsFunc(c.Values, func(v string) bool { return strings.HasPrefix(strings.TrimSpace(text), Fold(v)) })
		}
	case FieldMessageHasFiles:
		return f.HasMessage && f.MessageHasFiles == (c.Values[0] == "true")
	case FieldChosenOption:
		if !f.HasMessage {
			return false
		}
		switch c.Op {
		case OpPresent:
			return f.ChosenOption != ""
		case OpAbsent:
			return f.ChosenOption == ""
		case OpIn:
			chosen := Fold(f.ChosenOption)
			return chosen != "" && slices.ContainsFunc(c.Values, func(v string) bool { return Fold(v) == chosen })
		}
	case FieldInbox:
		in := c.hasID(&f.InboxID)
		return in == (c.Op == OpIn)
	case FieldChannel:
		return slices.Contains(c.Values, f.Channel)
	case FieldStatus:
		return slices.Contains(c.Values, f.Status)
	case FieldPriority:
		return slices.Contains(c.Values, f.Priority)
	case FieldTone:
		if c.Op == OpAbsent {
			return f.Tone == ""
		}
		if f.Tone == "" {
			return false
		}
		has := slices.Contains(c.Values, f.Tone) || (f.ToneUrgent && slices.Contains(c.Values, "urgent"))
		return has == (c.Op == OpIn)
	case FieldDealStage:
		if f.DealStage == nil {
			return false
		}
		return c.hasID(f.DealStage) == (c.Op == OpIn)
	case FieldTags:
		has := slices.ContainsFunc(c.Values, func(t string) bool { return slices.Contains(f.Tags, t) })
		return has == (c.Op == OpHasAny)
	case FieldAssignee:
		if c.Op == OpNone {
			return f.AssigneeID == nil
		}
		return c.hasID(f.AssigneeID)
	case FieldTeam:
		if c.Op == OpNone {
			return f.TeamID == nil
		}
		return c.hasID(f.TeamID)
	case FieldContactName:
		return textOp(c, f.ContactName)
	case FieldContactEmail:
		return textOp(c, f.ContactEmail)
	case FieldContactPhone:
		return textOp(c, f.ContactPhone)
	case FieldBusinessHours:
		return f.InsideHours == (c.Values[0] == "inside")
	case FieldFirstForContact:
		return f.FirstForContact == (c.Values[0] == "true")
	case FieldSLATarget:
		return f.SLATarget != "" && slices.Contains(c.Values, f.SLATarget)
	case FieldCSATRating:
		return f.CSATRating != "" && slices.Contains(c.Values, f.CSATRating)
	}
	return false
}

// hasID reports whether id is one of the values.
func (c Condition) hasID(id *uuid.UUID) bool {
	for _, v := range c.Values {
		if u, err := uuid.Parse(v); err == nil && id != nil && *id == u {
			return true
		}
	}
	return false
}

// Broken reports whether a condition of g names a reference that no longer exists.
func (g Group) Broken(missing map[uuid.UUID]bool) bool {
	broken := false
	g.walk(func(c Condition) {
		if c.Field != FieldInbox && c.Field != FieldAssignee && c.Field != FieldTeam {
			return
		}
		for _, v := range c.Values {
			if u, err := uuid.Parse(v); err == nil && missing[u] {
				broken = true
			}
		}
	})
	return broken
}

func textOp(c Condition, value string) bool {
	v := Fold(value)
	switch c.Op {
	case OpPresent:
		return strings.TrimSpace(v) != ""
	case OpAbsent:
		return strings.TrimSpace(v) == ""
	case OpContains:
		return strings.Contains(v, Fold(c.Values[0]))
	case OpStartsWith:
		return strings.HasPrefix(strings.TrimSpace(v), Fold(c.Values[0]))
	}
	return false
}

// Fold lowercases s and removes its accents, so that «Factura», «factura» and «FACTURÁ»
// compare equal (§5.2).
func Fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

// NormalizeFlowGroup validates the group of a Condition block of a flow (spec 0063): the
// conditions of rules that do not read the message of an event.
func NormalizeFlowGroup(g Group) (Group, error) {
	return g.normalize(EventConversationCreated, 0, new(int), "conditions")
}
