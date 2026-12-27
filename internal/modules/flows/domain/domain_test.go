package domain

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func menuGraph() Graph {
	return Graph{
		Nodes: []Node{
			{ID: "start", Type: NodeStart},
			{ID: "hi", Type: NodeMessage, Data: NodeData{Text: "Hola {{contact.name}}"}},
			{ID: "menu", Type: NodeQuestion, Data: NodeData{Text: "¿Qué necesitas?", Key: "area", Options: []Option{
				{ID: "o1", Title: "Ventas"}, {ID: "o2", Title: "Soporte"},
			}}},
			{ID: "email", Type: NodeAsk, Data: NodeData{Text: "¿Tu email?", Key: "email", Validate: ValidateEmail, SaveTo: SaveContactEmail}},
			{ID: "sales", Type: NodeHandoff, Data: NodeData{Text: "Te paso con ventas"}},
			{ID: "bye", Type: NodeEnd, Data: NodeData{Resolve: true}},
		},
		Edges: []Edge{
			{ID: "e1", Source: "start", SourceHandle: HandleNext, Target: "hi"},
			{ID: "e2", Source: "hi", SourceHandle: HandleNext, Target: "menu"},
			{ID: "e3", Source: "menu", SourceHandle: "o1", Target: "email"},
			{ID: "e4", Source: "menu", SourceHandle: "o2", Target: "bye"},
			{ID: "e5", Source: "email", SourceHandle: HandleNext, Target: "sales"},
		},
	}
}

type fakeEnv struct {
	sends    []Send
	saved    []string
	handoffs []Handoff
	ends     []string
	matches  bool
	pause    bool
	assigned bool
	problem  string
	ready    bool
}

func (e *fakeEnv) Render(t string) string { return t }
func (e *fakeEnv) Send(s Send) (string, error) {
	e.sends = append(e.sends, s)
	return e.problem, nil
}
func (e *fakeEnv) Matches(json.RawMessage) (bool, error) {
	if e.pause {
		return false, ErrPause
	}
	return e.matches, nil
}
func (e *fakeEnv) Apply(string, []Action) (bool, error) { return !e.assigned, nil }
func (e *fakeEnv) Save(d NodeData, v string) error {
	e.saved = append(e.saved, d.SaveTo+"="+v)
	return nil
}
func (e *fakeEnv) Handoff(h Handoff) error {
	e.handoffs = append(e.handoffs, h)
	return nil
}
func (e *fakeEnv) Assistant() (bool, error) { return e.ready, nil }
func (e *fakeEnv) End(reason string, resolve bool) error {
	if resolve {
		reason += ":resolve"
	}
	e.ends = append(e.ends, reason)
	return nil
}

var t0 = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

func run(g Graph) Run {
	s, _ := g.Start()
	return Run{ID: uuid.New(), State: RunActive, NodeID: s.ID}
}

func TestProblems_MenuPublishes(t *testing.T) {
	p, w := menuGraph().Problems(func(json.RawMessage) bool { return true })
	if len(p) != 0 || len(w) != 0 {
		t.Fatalf("problems %v warnings %v", p, w)
	}
}

func TestProblems_FindsWhatIsMissing(t *testing.T) {
	g := menuGraph()
	g.Edges = g.Edges[:3] // the option Soporte and the ask's next lose their arrows
	g.Nodes = append(g.Nodes, Node{ID: "start2", Type: NodeStart}, Node{ID: "lonely", Type: NodeMessage})
	p, w := g.Problems(nil)
	want := map[string]bool{"many_starts": false, "exit_missing:menu:o2": false, "exit_missing:email:next": false,
		"text_required:lonely:": false, "exit_missing:lonely:next": false}
	for _, x := range p {
		k := x.Code
		if x.NodeID != "" {
			k += ":" + x.NodeID + ":" + x.Handle
		}
		if _, ok := want[k]; ok {
			want[k] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("missing problem %s in %v", k, p)
		}
	}
	unreachable := 0
	for _, x := range w {
		if x.Code == "unreachable" {
			unreachable++
		}
	}
	if unreachable < 2 {
		t.Errorf("want the extra start and the lonely block unreachable, got %v", w)
	}
}

func TestProblems_Settings(t *testing.T) {
	cases := []struct {
		n    Node
		code string
	}{
		{Node{ID: "a", Type: NodeQuestion, Data: NodeData{Text: "x"}}, "options_count"},
		{Node{ID: "a", Type: NodeQuestion, Data: NodeData{Text: "x", Options: []Option{{ID: "o", Title: "Sí"}, {ID: "p", Title: " sí "}}}}, "option_duplicate"},
		{Node{ID: "a", Type: NodeQuestion, Data: NodeData{Text: "x", Options: []Option{{ID: "other", Title: "A"}}}}, "option_id"},
		{Node{ID: "a", Type: NodeAsk, Data: NodeData{Text: "x"}}, "key_required"},
		{Node{ID: "a", Type: NodeAsk, Data: NodeData{Text: "x", Key: "Bad Key"}}, "key_invalid"},
		{Node{ID: "a", Type: NodeAsk, Data: NodeData{Text: "x", Key: "e", SaveTo: SaveContactEmail}}, "save_to_mismatch"},
		{Node{ID: "a", Type: NodeAsk, Data: NodeData{Text: "x", Key: "e", TimeoutMinutes: 1}}, "timeout_range"},
		{Node{ID: "a", Type: NodeWait}, "minutes_range"},
		{Node{ID: "a", Type: NodeAction}, "actions_count"},
		{Node{ID: "a", Type: NodeAction, Data: NodeData{Actions: []Action{{Type: ActionSetPriority, Priority: "huge"}}}}, "action_invalid"},
		{Node{ID: "a", Type: NodeCondition}, "conditions_invalid"},
		{Node{ID: "a", Type: "teleport"}, "unknown_type"},
	}
	for _, c := range cases {
		got := c.n.problems(func(json.RawMessage) bool { return true })
		found := false
		for _, g := range got {
			found = found || g == c.code
		}
		if !found {
			t.Errorf("%s %+v: want %s, got %v", c.n.Type, c.n.Data, c.code, got)
		}
	}
}

func TestAdvance_MenuThenEmailThenHandoff(t *testing.T) {
	g := menuGraph()
	env := &fakeEnv{}
	out, err := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if err != nil {
		t.Fatal(err)
	}
	r := out.Run
	if !r.Waiting || r.NodeID != "menu" || len(env.sends) != 2 || len(env.sends[1].Options) != 2 {
		t.Fatalf("after start: %+v sends %+v", r, env.sends)
	}
	if r.WaitUntil == nil || !r.WaitUntil.Equal(t0.Add(DefaultTimeout)) {
		t.Fatalf("wait until %v", r.WaitUntil)
	}
	out, _ = Advance(g, r, Input{Kind: InputAnswer, Text: "ventas", ChosenKey: "1"}, t0, env)
	r = out.Run
	if r.NodeID != "email" || !r.Waiting || r.Answers["area"] != "Ventas" {
		t.Fatalf("after the option: %+v", r)
	}
	out, _ = Advance(g, r, Input{Kind: InputAnswer, Text: "not an email"}, t0, env)
	r = out.Run
	if r.Retries != 1 || r.NodeID != "email" || env.sends[len(env.sends)-1].Key != "4.1" {
		t.Fatalf("after an invalid answer: %+v %+v", r, env.sends[len(env.sends)-1])
	}
	out, _ = Advance(g, r, Input{Kind: InputAnswer, Text: " Ana@Example.com "}, t0, env)
	r = out.Run
	if r.State != RunHandedOff || r.Reason != ReasonHandoff || len(env.handoffs) != 1 || env.saved[0] != "contact.email=ana@example.com" {
		t.Fatalf("after the email: %+v %+v %v", r, env.handoffs, env.saved)
	}
	if env.handoffs[0].Answers["email"] != "ana@example.com" || env.handoffs[0].Text != "Te paso con ventas" {
		t.Fatalf("handoff %+v", env.handoffs[0])
	}
}

func TestAdvance_OtherAnswerRepeatsOnceThenHandsOver(t *testing.T) {
	g := menuGraph()
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	out, _ = Advance(g, out.Run, Input{Kind: InputAnswer, Text: "no sé"}, t0, env)
	if out.Run.Retries != 1 || len(env.sends) != 3 {
		t.Fatalf("first unknown answer: %+v", out.Run)
	}
	out, _ = Advance(g, out.Run, Input{Kind: InputAnswer, Text: "otra cosa"}, t0, env)
	if out.Run.State != RunHandedOff || len(env.handoffs) != 1 {
		t.Fatalf("second unknown answer: %+v", out.Run)
	}
}

func TestAdvance_OtherExitWhenConnected(t *testing.T) {
	g := menuGraph()
	g.Edges = append(g.Edges, Edge{ID: "e9", Source: "menu", SourceHandle: HandleOther, Target: "bye"})
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	out, _ = Advance(g, out.Run, Input{Kind: InputAnswer, Text: "hola"}, t0, env)
	if out.Run.State != RunCompleted || env.ends[0] != "completed:resolve" {
		t.Fatalf("%+v %v", out.Run, env.ends)
	}
}

func TestAdvance_Timeout(t *testing.T) {
	g := menuGraph()
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	early, _ := Advance(g, out.Run, Input{Kind: InputTimeout}, t0.Add(time.Hour), env)
	if early.Moved || early.Run.State != RunActive {
		t.Fatalf("a timeout before its time moved the run: %+v", early.Run)
	}
	late, _ := Advance(g, out.Run, Input{Kind: InputTimeout}, t0.Add(25*time.Hour), env)
	if late.Run.State != RunCompleted || late.Run.Reason != ReasonNoAnswer || env.ends[0] != ReasonNoAnswer {
		t.Fatalf("%+v %v", late.Run, env.ends)
	}
}

func TestAdvance_WaitIgnoresMessagesUntilItsTime(t *testing.T) {
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "w", Type: NodeWait, Data: NodeData{Minutes: 30}}, {ID: "m", Type: NodeMessage, Data: NodeData{Text: "listo"}}, {ID: "x", Type: NodeEnd}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "w"}, {ID: "2", Source: "w", SourceHandle: "next", Target: "m"}, {ID: "3", Source: "m", SourceHandle: "next", Target: "x"}}}
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if !out.Run.Waiting || out.Run.NodeID != "w" {
		t.Fatalf("%+v", out.Run)
	}
	same, _ := Advance(g, out.Run, Input{Kind: InputAnswer, Text: "hola"}, t0, env)
	if same.Moved {
		t.Fatal("a message moved a Wait block")
	}
	done, _ := Advance(g, out.Run, Input{Kind: InputTimeout}, t0.Add(31*time.Minute), env)
	if done.Run.State != RunCompleted || len(env.sends) != 1 {
		t.Fatalf("%+v %+v", done.Run, env.sends)
	}
}

func TestAdvance_LoopGuard(t *testing.T) {
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "a", Type: NodeMessage, Data: NodeData{Text: "a"}}, {ID: "b", Type: NodeMessage, Data: NodeData{Text: "b"}}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "a"}, {ID: "2", Source: "a", SourceHandle: "next", Target: "b"}, {ID: "3", Source: "b", SourceHandle: "next", Target: "a"}}}
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if out.Run.State != RunFailed || out.Run.Reason != ReasonLoop || len(env.sends) >= MaxStepsWithoutWait {
		t.Fatalf("%+v sends %d", out.Run, len(env.sends))
	}
}

func TestAdvance_ConditionPausesAndResumes(t *testing.T) {
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "c", Type: NodeCondition, Data: NodeData{Conditions: json.RawMessage(`{"match":"all","conditions":[]}`)}},
		{ID: "y", Type: NodeEnd}, {ID: "n", Type: NodeHandoff}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "c"}, {ID: "2", Source: "c", SourceHandle: "yes", Target: "y"}, {ID: "3", Source: "c", SourceHandle: "no", Target: "n"}}}
	env := &fakeEnv{pause: true}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if !out.Paused || out.Run.NodeID != "c" || out.Run.State != RunActive {
		t.Fatalf("%+v", out)
	}
	env.pause, env.matches = false, false
	out, _ = Advance(g, out.Run, Input{Kind: InputResume}, t0, env)
	if out.Run.State != RunHandedOff {
		t.Fatalf("%+v", out.Run)
	}
}

func TestAdvance_SendProblemFails(t *testing.T) {
	g := menuGraph()
	env := &fakeEnv{problem: "reply_window_closed"}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if out.Run.State != RunFailed || env.ends[0] != ReasonFailed {
		t.Fatalf("%+v %v", out.Run, env.ends)
	}
}

func TestAdvance_AssignmentInActionStops(t *testing.T) {
	uid := uuid.New()
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "a", Type: NodeAction, Data: NodeData{Actions: []Action{{Type: ActionAssign, UserID: &uid}}}}, {ID: "m", Type: NodeMessage, Data: NodeData{Text: "x"}}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "a"}, {ID: "2", Source: "a", SourceHandle: "next", Target: "m"}}}
	env := &fakeEnv{assigned: true}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	if out.Run.State != RunStopped || len(env.sends) != 0 {
		t.Fatalf("%+v", out.Run)
	}
}

func TestAdvance_AssistantNotReadyHandsOver(t *testing.T) {
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "ai", Type: NodeAssistant}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "ai"}}}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, &fakeEnv{})
	if out.Run.State != RunHandedOff || out.Run.Reason != ReasonHandoff {
		t.Fatalf("%+v", out.Run)
	}
	out, _ = Advance(g, run(g), Input{Kind: InputStart}, t0, &fakeEnv{ready: true})
	if out.Run.Reason != ReasonAssistant {
		t.Fatalf("%+v", out.Run)
	}
}

func TestAdvance_AnswersInText(t *testing.T) {
	g := Graph{Nodes: []Node{{ID: "s", Type: NodeStart}, {ID: "q", Type: NodeAsk, Data: NodeData{Text: "¿Nombre?", Key: "nombre"}},
		{ID: "m", Type: NodeMessage, Data: NodeData{Text: "Gracias {{answers.nombre}}"}}, {ID: "x", Type: NodeEnd}},
		Edges: []Edge{{ID: "1", Source: "s", SourceHandle: "next", Target: "q"}, {ID: "2", Source: "q", SourceHandle: "next", Target: "m"}, {ID: "3", Source: "m", SourceHandle: "next", Target: "x"}}}
	env := &fakeEnv{}
	out, _ := Advance(g, run(g), Input{Kind: InputStart}, t0, env)
	Advance(g, out.Run, Input{Kind: InputAnswer, Text: "Ana"}, t0, env) //nolint:errcheck // checked through env
	if got := env.sends[len(env.sends)-1].Text; got != "Gracias Ana" {
		t.Fatalf("got %q", got)
	}
}

func TestCheckAnswer(t *testing.T) {
	cases := []struct {
		validate, in, out string
		ok                bool
	}{
		{ValidateEmail, "ana@example.com", "ana@example.com", true},
		{ValidateEmail, "Ana <ana@example.com>", "", false},
		{ValidateEmail, "ana", "", false},
		{ValidatePhone, "+54 (11) 5555-1234", "+541155551234", true},
		{ValidatePhone, "12345", "", false},
		{ValidatePhone, "11-x-22", "", false},
		{ValidateNumber, "3,5", "3,5", true},
		{ValidateNumber, "tres", "", false},
		{ValidateText, "  hola ", "hola", true},
		{ValidateText, "   ", "", false},
	}
	for _, c := range cases {
		got, ok := CheckAnswer(c.validate, c.in)
		if ok != c.ok || got != c.out {
			t.Errorf("%s %q: got %q %v", c.validate, c.in, got, ok)
		}
	}
}

func TestDecodeGraph_Shape(t *testing.T) {
	if _, err := DecodeGraph([]byte(`{"nodes":[{"id":"bad id","type":"start"}],"edges":[]}`)); err == nil {
		t.Fatal("want an error for an invalid id")
	}
	if _, err := DecodeGraph([]byte(`{"nodes":[{"id":"start","type":"start"}]}`)); err != nil {
		t.Fatal(err)
	}
}
