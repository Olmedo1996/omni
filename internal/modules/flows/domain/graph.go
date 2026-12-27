// Package domain holds the rules of the flows of spec 0063 that need no infrastructure: the
// graph the builder draws, its validation for publishing, the run of a conversation through
// it and the checks of open answers.
package domain

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of a flow (spec 0063 §5).
const (
	MaxNodes       = 100
	MaxEdges       = 200
	MaxNameLen     = 80
	MaxDescription = 500
	MaxText        = 1024
	MaxOptions     = 10
	MaxOptionTitle = 20
	MaxOptionDesc  = 72
	MaxListButton  = 20
	MaxKeyLen      = 40
	MaxActions     = 10
	MaxTags        = 10
	MaxTagLen      = 32
	// MaxIDLen is the length of a block's or an arrow's id, which the builder makes.
	MaxIDLen = 64
	// DefaultTimeout is how long a question waits for the contact unless it says otherwise;
	// MinTimeout and MaxTimeout bound what a block may say (the most a typed answer to
	// options counts, spec 0062).
	DefaultTimeout = 24 * time.Hour
	MinTimeout     = 5 * time.Minute
	MaxTimeout     = 7 * 24 * time.Hour
	// MaxWait is the longest Wait block.
	MaxWait = 7 * 24 * time.Hour
	// MaxStepsWithoutWait is how many blocks a run walks without waiting for the contact or
	// a time before it hands the conversation over (reason loop).
	MaxStepsWithoutWait = 50
	// MaxInvalid is how many times an open question repeats after an invalid answer.
	MaxInvalid = 2
)

// The kinds of blocks.
const (
	NodeStart     = "start"
	NodeMessage   = "message"
	NodeQuestion  = "question"
	NodeAsk       = "ask"
	NodeCondition = "condition"
	NodeAction    = "action"
	NodeWait      = "wait"
	NodeHandoff   = "handoff"
	NodeAssistant = "assistant"
	NodeEnd       = "end"
)

// The names of the exits of the blocks; a question's options exit by their own ids.
const (
	HandleNext    = "next"
	HandleOther   = "other"
	HandleTimeout = "timeout"
	HandleInvalid = "invalid"
	HandleYes     = "yes"
	HandleNo      = "no"
)

// What an open question checks the answer against.
const (
	ValidateText   = "text"
	ValidateEmail  = "email"
	ValidatePhone  = "phone"
	ValidateNumber = "number"
)

// Where an open question also keeps the answer, besides the flow's answers.
const (
	SaveNone         = ""
	SaveContactName  = "contact.name"
	SaveContactEmail = "contact.email"
	SaveContactPhone = "contact.phone"
	SaveAttribute    = "attribute"
)

// The actions of an Action block: the ones of rules that send nothing (spec 0063 §5).
const (
	ActionAddTags     = "add_tags"
	ActionRemoveTags  = "remove_tags"
	ActionSetPriority = "set_priority"
	ActionSetTeam     = "set_team"
	ActionAssign      = "assign"
)

// Graph is what the builder draws: blocks and the arrows between their exits.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Position is where a block sits on the canvas.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Node is one block.
type Node struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Position Position `json:"position"`
	Data     NodeData `json:"data"`
}

// Edge is an arrow from an exit of a block to another block.
type Edge struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	SourceHandle string `json:"source_handle"`
	Target       string `json:"target"`
}

// NodeData is what a block is set to; only the fields of its kind count.
type NodeData struct {
	// Text: message, question, ask; handoff (optional, to the contact before handing over).
	Text string `json:"text,omitempty"`
	// Options and ListButton: question.
	Options    []Option `json:"options,omitempty"`
	ListButton string   `json:"list_button,omitempty"`
	// TimeoutMinutes: question and ask (0 = DefaultTimeout).
	TimeoutMinutes int `json:"timeout_minutes,omitempty"`
	// Key names the answer in the flow's answers: question (optional) and ask.
	Key string `json:"key,omitempty"`
	// Validate, SaveTo, Attribute and Retry: ask. Retry is sent after an invalid answer.
	Validate  string `json:"validate,omitempty"`
	SaveTo    string `json:"save_to,omitempty"`
	Attribute string `json:"attribute,omitempty"`
	Retry     string `json:"retry,omitempty"`
	// Conditions: condition, a group of the conditions of rules (spec 0031).
	Conditions json.RawMessage `json:"conditions,omitempty"`
	// Actions: action.
	Actions []Action `json:"actions,omitempty"`
	// Minutes: wait.
	Minutes int `json:"minutes,omitempty"`
	// TeamID: handoff (nil = the conversation keeps its team).
	TeamID *uuid.UUID `json:"team_id,omitempty"`
	// Resolve: end.
	Resolve bool `json:"resolve,omitempty"`
}

// Option is one choice of a question; ID is its exit and never changes when it moves.
type Option struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// Action is one step of an Action block.
type Action struct {
	Type     string     `json:"type"`
	Tags     []string   `json:"tags,omitempty"`
	Priority string     `json:"priority,omitempty"`
	TeamID   *uuid.UUID `json:"team_id,omitempty"`
	UserID   *uuid.UUID `json:"user_id,omitempty"`
}

// Errors of the flows.
var (
	ErrNotFound        = errors.New("flows: not found")
	ErrVersionConflict = errors.New("flows: the flow changed")
	ErrInvalidGraph    = errors.New("flows: the graph is not valid")
	ErrArchived        = errors.New("flows: the flow is archived")
	ErrHasRuns         = errors.New("flows: the flow ran in conversations")
	ErrJobTenant       = errors.New("flows: the job is of another company")
)

// FieldError is one invalid field of a flow, named like the API.
type FieldError struct{ Field, Code string }

// ValidationError lists what is wrong with a flow's fields.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "flows: invalid flow" }

// Problem is one thing that keeps a flow from being published, on a block (NodeID) or an
// exit of it (Handle), or on the flow ("" NodeID).
type Problem struct {
	NodeID string `json:"node_id,omitempty"`
	Handle string `json:"handle,omitempty"`
	Code   string `json:"code"`
}

// PublishError lists the problems of the graph.
type PublishError struct{ Problems []Problem }

func (e *PublishError) Error() string { return "flows: the flow cannot be published" }

var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// ValidName trims a flow's name and description and checks them.
func ValidName(name, description string) (string, string, error) {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	var bad []FieldError
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxNameLen || hasControl(name) {
		bad = append(bad, FieldError{"name", "invalid"})
	}
	if utf8.RuneCountInString(description) > MaxDescription {
		bad = append(bad, FieldError{"description", "too_long"})
	}
	if len(bad) > 0 {
		return "", "", &ValidationError{Fields: bad}
	}
	return name, description, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// NewGraph is the graph of a new flow: the Start block alone.
func NewGraph() Graph {
	return Graph{Nodes: []Node{{ID: "start", Type: NodeStart, Position: Position{X: 0, Y: 0}}}, Edges: []Edge{}}
}

// DecodeGraph reads a graph and checks what a draft must hold to be saved at all: its size
// and the shape of every id (an incomplete draft is fine; Problems says what is missing).
func DecodeGraph(raw []byte) (Graph, error) {
	var g Graph
	if err := json.Unmarshal(raw, &g); err != nil {
		return Graph{}, &ValidationError{Fields: []FieldError{{"graph", "invalid"}}}
	}
	if err := g.CheckShape(); err != nil {
		return Graph{}, err
	}
	if g.Edges == nil {
		g.Edges = []Edge{}
	}
	return g, nil
}

// CheckShape checks the size of the graph and the ids of its blocks and arrows.
func (g Graph) CheckShape() error {
	switch {
	case len(g.Nodes) > MaxNodes:
		return &ValidationError{Fields: []FieldError{{"graph.nodes", "too_many"}}}
	case len(g.Edges) > MaxEdges:
		return &ValidationError{Fields: []FieldError{{"graph.edges", "too_many"}}}
	}
	for _, n := range g.Nodes {
		if !idPattern.MatchString(n.ID) {
			return &ValidationError{Fields: []FieldError{{"graph.nodes", "invalid_id"}}}
		}
	}
	for _, e := range g.Edges {
		if !idPattern.MatchString(e.ID) || !idPattern.MatchString(e.Source) || !idPattern.MatchString(e.Target) ||
			utf8.RuneCountInString(e.SourceHandle) > MaxIDLen {
			return &ValidationError{Fields: []FieldError{{"graph.edges", "invalid_id"}}}
		}
	}
	return nil
}

// Node returns the block with the id.
func (g Graph) Node(id string) (Node, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

// Start is the Start block.
func (g Graph) Start() (Node, bool) {
	for _, n := range g.Nodes {
		if n.Type == NodeStart {
			return n, true
		}
	}
	return Node{}, false
}

// Next is the block an exit of a block leads to.
func (g Graph) Next(node, handle string) (string, bool) {
	for _, e := range g.Edges {
		if e.Source == node && e.SourceHandle == handle {
			return e.Target, true
		}
	}
	return "", false
}

// Exits are the exits of a block and whether each must be connected to publish.
func (n Node) Exits() []Exit {
	switch n.Type {
	case NodeStart, NodeMessage, NodeAction, NodeWait:
		return []Exit{{HandleNext, true}}
	case NodeQuestion:
		out := make([]Exit, 0, len(n.Data.Options)+2)
		for _, o := range n.Data.Options {
			out = append(out, Exit{o.ID, true})
		}
		return append(out, Exit{HandleOther, false}, Exit{HandleTimeout, false})
	case NodeAsk:
		return []Exit{{HandleNext, true}, {HandleInvalid, false}, {HandleTimeout, false}}
	case NodeCondition:
		return []Exit{{HandleYes, true}, {HandleNo, true}}
	}
	return nil
}

// Exit is one exit of a block.
type Exit struct {
	Handle   string
	Required bool
}

// Timeout is how long a question waits for the contact.
func (d NodeData) Timeout() time.Duration {
	if d.TimeoutMinutes <= 0 {
		return DefaultTimeout
	}
	return time.Duration(d.TimeoutMinutes) * time.Minute
}

// ConditionCheck validates the group of a Condition block (the automations module knows
// the conditions of rules).
type ConditionCheck func(raw json.RawMessage) bool

// Problems are what keeps the graph from being published (spec 0063 §5), and Warnings
// what is allowed but likely a mistake (blocks no arrow reaches).
func (g Graph) Problems(check ConditionCheck) (problems, warnings []Problem) {
	add := func(node, handle, code string) {
		problems = append(problems, Problem{NodeID: node, Handle: handle, Code: code})
	}
	starts := 0
	seen := map[string]bool{}
	for _, n := range g.Nodes {
		if seen[n.ID] {
			add(n.ID, "", "duplicate_id")
			continue
		}
		seen[n.ID] = true
		if n.Type == NodeStart {
			starts++
		}
		for _, code := range n.problems(check) {
			add(n.ID, "", code)
		}
	}
	switch {
	case starts == 0:
		add("", "", "no_start")
	case starts > 1:
		add("", "", "many_starts")
	}
	used := map[[2]string]bool{}
	for _, e := range g.Edges {
		src, ok := g.Node(e.Source)
		if !ok || !seen[e.Target] {
			add(e.Source, e.SourceHandle, "unknown_block")
			continue
		}
		if t, _ := g.Node(e.Target); t.Type == NodeStart {
			add(e.Source, e.SourceHandle, "to_start")
		}
		if !hasExit(src, e.SourceHandle) {
			add(e.Source, e.SourceHandle, "unknown_exit")
			continue
		}
		k := [2]string{e.Source, e.SourceHandle}
		if used[k] {
			add(e.Source, e.SourceHandle, "exit_twice")
		}
		used[k] = true
	}
	for _, n := range g.Nodes {
		for _, x := range n.Exits() {
			if x.Required && !used[[2]string{n.ID, x.Handle}] {
				add(n.ID, x.Handle, "exit_missing")
			}
		}
	}
	if start, ok := g.Start(); ok {
		reached := map[string]bool{start.ID: true}
		queue := []string{start.ID}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			for _, e := range g.Edges {
				if e.Source == id && !reached[e.Target] {
					reached[e.Target] = true
					queue = append(queue, e.Target)
				}
			}
		}
		for _, n := range g.Nodes {
			if !reached[n.ID] {
				warnings = append(warnings, Problem{NodeID: n.ID, Code: "unreachable"})
			}
		}
	}
	return problems, warnings
}

// Refs are the teams and people the blocks name.
func (g Graph) Refs() (teams, users []uuid.UUID) {
	for _, n := range g.Nodes {
		if n.Data.TeamID != nil {
			teams = append(teams, *n.Data.TeamID)
		}
		for _, a := range n.Data.Actions {
			if a.TeamID != nil {
				teams = append(teams, *a.TeamID)
			}
			if a.UserID != nil {
				users = append(users, *a.UserID)
			}
		}
	}
	return teams, users
}

func hasExit(n Node, handle string) bool {
	for _, x := range n.Exits() {
		if x.Handle == handle {
			return true
		}
	}
	return false
}

func textProblem(text string, required bool) string {
	t := strings.TrimSpace(text)
	switch {
	case t == "" && required:
		return "text_required"
	case utf8.RuneCountInString(t) > MaxText:
		return "text_too_long"
	}
	return ""
}

// problems are the codes of what is wrong with the block's settings.
func (n Node) problems(check ConditionCheck) []string {
	var out []string
	add := func(c string) {
		if c != "" {
			out = append(out, c)
		}
	}
	d := n.Data
	timeout := func() {
		if d.TimeoutMinutes != 0 && (d.Timeout() < MinTimeout || d.Timeout() > MaxTimeout) {
			add("timeout_range")
		}
	}
	key := func(required bool) {
		switch {
		case d.Key == "" && required:
			add("key_required")
		case d.Key != "" && !keyPattern.MatchString(d.Key):
			add("key_invalid")
		}
	}
	switch n.Type {
	case NodeStart:
	case NodeMessage:
		add(textProblem(d.Text, true))
	case NodeQuestion:
		add(textProblem(d.Text, true))
		add(optionsProblem(d.Options, d.ListButton))
		timeout()
		key(false)
	case NodeAsk:
		add(textProblem(d.Text, true))
		add(textProblem(d.Retry, false))
		timeout()
		key(true)
		switch d.Validate {
		case "", ValidateText, ValidateEmail, ValidatePhone, ValidateNumber:
		default:
			add("validate_invalid")
		}
		switch d.SaveTo {
		case SaveNone:
		case SaveContactName, SaveContactEmail, SaveContactPhone:
			if (d.SaveTo == SaveContactEmail && d.Validate != ValidateEmail) || (d.SaveTo == SaveContactPhone && d.Validate != ValidatePhone) {
				add("save_to_mismatch")
			}
		case SaveAttribute:
			if !keyPattern.MatchString(d.Attribute) {
				add("attribute_required")
			}
		default:
			add("save_to_invalid")
		}
	case NodeCondition:
		if len(d.Conditions) == 0 || check == nil || !check(d.Conditions) {
			add("conditions_invalid")
		}
	case NodeAction:
		if len(d.Actions) == 0 || len(d.Actions) > MaxActions {
			add("actions_count")
		}
		for _, a := range d.Actions {
			if !a.valid() {
				add("action_invalid")
				break
			}
		}
	case NodeWait:
		if d.Minutes < 1 || time.Duration(d.Minutes)*time.Minute > MaxWait {
			add("minutes_range")
		}
	case NodeHandoff:
		add(textProblem(d.Text, false))
	case NodeAssistant:
	case NodeEnd:
	default:
		add("unknown_type")
	}
	return out
}

func optionsProblem(opts []Option, listButton string) string {
	if len(opts) == 0 || len(opts) > MaxOptions {
		return "options_count"
	}
	titles := map[string]bool{}
	ids := map[string]bool{}
	for _, o := range opts {
		t := strings.TrimSpace(o.Title)
		switch {
		case !idPattern.MatchString(o.ID) || o.ID == HandleOther || o.ID == HandleTimeout || ids[o.ID]:
			return "option_id"
		case t == "" || utf8.RuneCountInString(t) > MaxOptionTitle:
			return "option_title"
		case utf8.RuneCountInString(o.Description) > MaxOptionDesc:
			return "option_description"
		case titles[foldTitle(t)]:
			return "option_duplicate"
		}
		ids[o.ID], titles[foldTitle(t)] = true, true
	}
	if utf8.RuneCountInString(strings.TrimSpace(listButton)) > MaxListButton {
		return "list_button"
	}
	return ""
}

func foldTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

var priorities = map[string]bool{"none": true, "low": true, "medium": true, "high": true, "urgent": true}

func (a Action) valid() bool {
	switch a.Type {
	case ActionAddTags, ActionRemoveTags:
		if len(a.Tags) == 0 || len(a.Tags) > MaxTags {
			return false
		}
		for _, t := range a.Tags {
			t = strings.TrimSpace(t)
			if t == "" || utf8.RuneCountInString(t) > MaxTagLen || hasControl(t) {
				return false
			}
		}
		return true
	case ActionSetPriority:
		return priorities[a.Priority]
	case ActionSetTeam:
		return true // nil = out of its team
	case ActionAssign:
		return a.UserID != nil && *a.UserID != uuid.Nil
	}
	return false
}
