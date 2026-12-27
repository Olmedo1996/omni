package domain

import (
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The states of a run.
const (
	RunActive    = "active"
	RunCompleted = "completed"
	RunHandedOff = "handed_off"
	RunStopped   = "stopped"
	RunFailed    = "failed"
)

// Why a run ended, as the conversation's timeline says it (spec 0063 §7).
const (
	ReasonCompleted = "completed"
	ReasonHandoff   = "handoff"
	ReasonAssistant = "assistant"
	ReasonNoAnswer  = "no_answer"
	ReasonFailed    = "failed"
	ReasonLoop      = "loop"
)

// MaxAnswerLen is the longest open answer kept.
const MaxAnswerLen = 500

// Run is one conversation walking one version of a flow.
type Run struct {
	ID, TenantID, FlowID, VersionID, ConversationID uuid.UUID
	State                                           string
	// NodeID is the block it is at; Waiting says it waits there for the contact or a time,
	// until WaitUntil.
	NodeID    string
	Waiting   bool
	WaitUntil *time.Time
	// Retries are the repeats of the current question after an answer that did not fit.
	Retries int
	// ReadSeq is the last message of the contact the run read: an answer is a newer one.
	ReadSeq int64
	// Steps are the blocks it walked, all told.
	Steps   int
	Answers map[string]string
	Reason  string
	// StartedAt and EndedAt bound it; EndedAt is nil while active.
	StartedAt time.Time
	EndedAt   *time.Time
}

// Started reports whether the run left its Start block.
func (r Run) Started() bool { return r.Steps > 0 }

// The kinds of input that move a run.
const (
	// InputStart walks from the Start block.
	InputStart = "start"
	// InputAnswer is a message of the contact while the run waits for one.
	InputAnswer = "answer"
	// InputTimeout is the time of the block it waits at coming.
	InputTimeout = "timeout"
	// InputResume runs the block the run paused at again (Probar, after a condition the
	// person answered).
	InputResume = "resume"
)

// Input is what moves a run.
type Input struct {
	Kind string
	// Text is the contact's message and ChosenKey the position ("1" to "10") of the option it
	// chose, "" for none.
	Text      string
	ChosenKey string
}

// Send is a message of a block to the contact. Key tells sends of one run apart (a retry of
// a job sends the same key and nothing twice).
type Send struct {
	Key        string
	Text       string
	Options    []Option
	ListButton string
}

// Handoff is what a Pass to a person block does.
type Handoff struct {
	Key     string
	Text    string
	TeamID  *uuid.UUID
	Answers map[string]string
}

// Env does what the blocks ask. In a job it acts on the conversation; in Probar it records.
type Env interface {
	// Render fills the variables of canned replies (spec 0024) in a text.
	Render(text string) string
	// Send sends a message; problem says why it could not go out ("" when it went).
	Send(s Send) (problem string, err error)
	// Matches evaluates the group of a Condition block. ErrPause stops the run there.
	Matches(conditions json.RawMessage) (bool, error)
	// Apply runs the actions of an Action block; attended is false when one of them gave the
	// conversation to a person, which ends the run.
	Apply(key string, actions []Action) (attended bool, err error)
	// Save keeps an open answer where the block says, besides the flow's answers.
	Save(d NodeData, value string) error
	Handoff(h Handoff) error
	// Assistant hands the conversation to the AI assistant; false when it went to people.
	Assistant() (bool, error)
	// End ends the run in the conversation for reason; resolve resolves a completed one.
	End(reason string, resolve bool) error
}

// ErrPause is returned by an Env that cannot answer now (Probar asks the person).
var ErrPause = errors.New("flows: paused")

// Outcome is what an advance did.
type Outcome struct {
	Run Run
	// Visited are the blocks walked, in order.
	Visited []string
	// Paused: the Env paused at Run.NodeID.
	Paused bool
	// Moved: anything changed.
	Moved bool
}

// Advance moves a run with an input along the graph, until it waits, pauses or ends
// (spec 0063 §4). now is the time of the move. It never walks more than
// MaxStepsWithoutWait blocks: then it ends the run with reason loop.
func Advance(g Graph, r Run, in Input, now time.Time, env Env) (Outcome, error) {
	out := Outcome{Run: r}
	if r.State != RunActive {
		return out, nil
	}
	cur, ok := g.Node(r.NodeID)
	if !ok {
		return finish(out, env, RunFailed, ReasonFailed, false, now)
	}
	if r.Answers == nil {
		out.Run.Answers = map[string]string{}
	}
	var handle string
	switch in.Kind {
	case InputStart:
		if r.Started() || r.Waiting {
			return out, nil
		}
		return walk(g, out, cur, "", now, env)
	case InputResume:
		if r.Waiting {
			return out, nil
		}
		return walk(g, out, cur, "", now, env)
	case InputAnswer:
		if !r.Waiting {
			return out, nil
		}
		switch cur.Type {
		case NodeQuestion:
			opt, ok := chosen(cur.Data.Options, in)
			switch {
			case ok:
				if cur.Data.Key != "" {
					out.Run.Answers[cur.Data.Key] = opt.Title
				}
				handle = opt.ID
			case hasEdge(g, cur.ID, HandleOther):
				handle = HandleOther
			case r.Retries < 1:
				return repeat(out, cur, cur.Data.Text, now, env)
			default:
				return handOver(out, now, env)
			}
		case NodeAsk:
			v, ok := CheckAnswer(cur.Data.Validate, in.Text)
			switch {
			case ok:
				out.Run.Answers[cur.Data.Key] = v
				if err := env.Save(cur.Data, v); err != nil {
					return out, err
				}
				handle = HandleNext
			case r.Retries < MaxInvalid:
				text := cur.Data.Retry
				if strings.TrimSpace(text) == "" {
					text = cur.Data.Text
				}
				return repeat(out, cur, text, now, env)
			case hasEdge(g, cur.ID, HandleInvalid):
				handle = HandleInvalid
			default:
				return handOver(out, now, env)
			}
		default:
			return out, nil // a Wait block waits for its time, whatever the contact writes
		}
	case InputTimeout:
		if !r.Waiting || r.WaitUntil == nil || now.Before(*r.WaitUntil) {
			return out, nil
		}
		switch {
		case cur.Type == NodeWait:
			handle = HandleNext
		case hasEdge(g, cur.ID, HandleTimeout):
			handle = HandleTimeout
		default:
			out.Run.Waiting, out.Run.WaitUntil = false, nil
			return finish(out, env, RunCompleted, ReasonNoAnswer, false, now)
		}
	default:
		return out, nil
	}
	out.Run.Waiting, out.Run.WaitUntil, out.Run.Retries = false, nil, 0
	return walk(g, out, cur, handle, now, env)
}

// walk runs node (when handle is "") or the block its exit handle leads to, and on.
func walk(g Graph, out Outcome, node Node, handle string, now time.Time, env Env) (Outcome, error) {
	out.Moved = true
	for i := 0; ; i++ {
		if handle != "" {
			next, ok := g.Next(node.ID, handle)
			if !ok {
				return finish(out, env, RunFailed, ReasonFailed, false, now)
			}
			if node, ok = g.Node(next); !ok {
				return finish(out, env, RunFailed, ReasonFailed, false, now)
			}
		}
		if i >= MaxStepsWithoutWait {
			return finish(out, env, RunFailed, ReasonLoop, false, now)
		}
		out.Run.NodeID = node.ID
		out.Run.Steps++
		out.Visited = append(out.Visited, node.ID)
		d := node.Data
		key := strconv.Itoa(out.Run.Steps)
		switch node.Type {
		case NodeStart:
			handle = HandleNext
		case NodeMessage:
			problem, err := env.Send(Send{Key: key, Text: render(env, d.Text, out.Run.Answers)})
			if err != nil {
				return out, err
			}
			if problem != "" {
				return finish(out, env, RunFailed, ReasonFailed, false, now)
			}
			handle = HandleNext
		case NodeQuestion, NodeAsk:
			s := Send{Key: key, Text: render(env, d.Text, out.Run.Answers)}
			if node.Type == NodeQuestion {
				s.Options, s.ListButton = d.Options, strings.TrimSpace(d.ListButton)
			}
			problem, err := env.Send(s)
			if err != nil {
				return out, err
			}
			if problem != "" {
				return finish(out, env, RunFailed, ReasonFailed, false, now)
			}
			until := now.Add(d.Timeout())
			out.Run.Waiting, out.Run.WaitUntil, out.Run.Retries = true, &until, 0
			return out, nil
		case NodeCondition:
			ok, err := env.Matches(d.Conditions)
			if errors.Is(err, ErrPause) {
				out.Run.Steps-- // the block runs again on resume
				out.Visited = out.Visited[:len(out.Visited)-1]
				out.Paused = true
				return out, nil
			}
			if err != nil {
				return out, err
			}
			handle = HandleNo
			if ok {
				handle = HandleYes
			}
		case NodeAction:
			attended, err := env.Apply(key, d.Actions)
			if err != nil {
				return out, err
			}
			if !attended {
				// An assignment gave the conversation to a person: the conversation ended the run.
				out.Run.State, out.Run.Reason = RunStopped, "assigned"
				end := now
				out.Run.EndedAt = &end
				return out, nil
			}
			handle = HandleNext
		case NodeWait:
			until := now.Add(time.Duration(d.Minutes) * time.Minute)
			out.Run.Waiting, out.Run.WaitUntil, out.Run.Retries = true, &until, 0
			return out, nil
		case NodeHandoff:
			if err := env.Handoff(Handoff{Key: key, Text: render(env, d.Text, out.Run.Answers), TeamID: d.TeamID, Answers: out.Run.Answers}); err != nil {
				return out, err
			}
			return ended(out, RunHandedOff, ReasonHandoff, now), nil
		case NodeAssistant:
			ok, err := env.Assistant()
			if err != nil {
				return out, err
			}
			if !ok {
				return ended(out, RunHandedOff, ReasonHandoff, now), nil
			}
			return ended(out, RunHandedOff, ReasonAssistant, now), nil
		case NodeEnd:
			return finish(out, env, RunCompleted, ReasonCompleted, d.Resolve, now)
		default:
			return finish(out, env, RunFailed, ReasonFailed, false, now)
		}
	}
}

// repeat sends the block's question again and keeps waiting, with a fresh time limit.
func repeat(out Outcome, n Node, text string, now time.Time, env Env) (Outcome, error) {
	out.Moved = true
	out.Run.Retries++
	s := Send{Key: strconv.Itoa(out.Run.Steps) + "." + strconv.Itoa(out.Run.Retries), Text: render(env, text, out.Run.Answers)}
	if n.Type == NodeQuestion {
		s.Options, s.ListButton = n.Data.Options, strings.TrimSpace(n.Data.ListButton)
	}
	problem, err := env.Send(s)
	if err != nil {
		return out, err
	}
	if problem != "" {
		return finish(out, env, RunFailed, ReasonFailed, false, now)
	}
	until := now.Add(n.Data.Timeout())
	out.Run.WaitUntil = &until
	return out, nil
}

// handOver gives the conversation to people when a question got no answer it can use.
func handOver(out Outcome, now time.Time, env Env) (Outcome, error) {
	out.Moved = true
	out.Run.Waiting, out.Run.WaitUntil = false, nil
	if err := env.Handoff(Handoff{Key: strconv.Itoa(out.Run.Steps) + ".h", Answers: out.Run.Answers}); err != nil {
		return out, err
	}
	return ended(out, RunHandedOff, ReasonHandoff, now), nil
}

func finish(out Outcome, env Env, state, reason string, resolve bool, now time.Time) (Outcome, error) {
	out.Moved = true
	if err := env.End(reason, resolve); err != nil {
		return out, err
	}
	return ended(out, state, reason, now), nil
}

func ended(out Outcome, state, reason string, now time.Time) Outcome {
	out.Run.State, out.Run.Reason = state, reason
	out.Run.Waiting, out.Run.WaitUntil = false, nil
	out.Run.EndedAt = &now
	return out
}

func hasEdge(g Graph, node, handle string) bool {
	_, ok := g.Next(node, handle)
	return ok
}

// chosen is the option of the question the contact chose: by the key the conversations
// module matched (spec 0062), which is its position when the question went out.
func chosen(opts []Option, in Input) (Option, bool) {
	i, err := strconv.Atoi(in.ChosenKey)
	if err != nil || i < 1 || i > len(opts) {
		return Option{}, false
	}
	return opts[i-1], true
}

// render fills the canned reply variables and then {{answers.key}} with the flow's answers.
func render(env Env, text string, answers map[string]string) string {
	text = env.Render(text)
	for k, v := range answers {
		text = strings.ReplaceAll(text, "{{answers."+k+"}}", v)
		text = strings.ReplaceAll(text, "{{ answers."+k+" }}", v)
	}
	return text
}

// CheckAnswer checks an open answer against what the block validates and returns it as kept.
func CheckAnswer(validate, text string) (string, bool) {
	v := strings.TrimSpace(text)
	if v == "" || utf8.RuneCountInString(v) > MaxAnswerLen {
		return "", false
	}
	switch validate {
	case ValidateEmail:
		a, err := mail.ParseAddress(v)
		if err != nil || a.Address != v || !strings.Contains(v, "@") || strings.ContainsAny(v, " <>") {
			return "", false
		}
		return strings.ToLower(v), true
	case ValidatePhone:
		var b strings.Builder
		for i, r := range v {
			switch {
			case r >= '0' && r <= '9':
				b.WriteRune(r)
			case r == '+' && i == 0:
				b.WriteRune(r)
			case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			default:
				return "", false
			}
		}
		p := b.String()
		digits := strings.TrimPrefix(p, "+")
		if len(digits) < 6 || len(digits) > 15 {
			return "", false
		}
		return p, true
	case ValidateNumber:
		if _, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err != nil {
			return "", false
		}
		return v, true
	}
	return v, true
}
