package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// Service holds the use cases.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now() }

func (s *Service) check() domain.ConditionCheck {
	if s.d.Conditions == nil {
		return nil
	}
	return s.d.Conditions.Valid
}

// checkRefs refuses a graph that names a team or a person the company does not have.
func (s *Service) checkRefs(ctx context.Context, g domain.Graph) error {
	teams, users := g.Refs()
	if len(teams)+len(users) == 0 || s.d.References == nil {
		return nil
	}
	missing, err := s.d.References.Missing(ctx, teams, users)
	if err != nil {
		return err
	}
	if missing {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "graph", Code: "unknown_reference"}}}
	}
	return nil
}

// PublishedFlow says whether the flow exists in the company of ctx, is published and not
// archived, in the transaction of ctx (the start_flow action of rules).
func (s *Service) PublishedFlow(ctx context.Context, id uuid.UUID) (bool, error) {
	f, err := s.d.Repo.GetFlow(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return f.Published() && !f.Archived(), nil
}

// FlowView is a flow with what keeps its draft from being published.
type FlowView struct {
	domain.Flow
	Problems, Warnings []domain.Problem
}

func (s *Service) view(f domain.Flow) FlowView {
	p, w := f.Draft.Problems(s.check())
	return FlowView{Flow: f, Problems: p, Warnings: w}
}

// List returns the flows of the company; archived ones too when asked.
func (s *Service) List(ctx context.Context, archived bool) ([]domain.Flow, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return nil, err
	}
	var out []domain.Flow
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.d.Repo.ListFlows(ctx, archived)
		return err
	})
	return out, err
}

// Get returns a flow with the problems of its draft.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (FlowView, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return FlowView{}, err
	}
	var out FlowView
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err := s.d.Repo.GetFlow(ctx, id)
		if err != nil {
			return err
		}
		out = s.view(f)
		return nil
	})
	return out, err
}

// Published lists the published, not archived flows, for the action «Iniciar flujo».
func (s *Service) Published(ctx context.Context) ([]domain.Flow, error) {
	all, err := s.List(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Flow, 0, len(all))
	for _, f := range all {
		if f.Published() {
			out = append(out, f)
		}
	}
	return out, nil
}

// CreateInput is a new flow; a nil Graph starts with the Start block alone.
type CreateInput struct {
	Name, Description string
	Graph             *domain.Graph
}

// Create adds a flow as a draft.
func (s *Service) Create(ctx context.Context, in CreateInput) (FlowView, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return FlowView{}, err
	}
	name, desc, err := domain.ValidName(in.Name, in.Description)
	if err != nil {
		return FlowView{}, err
	}
	g := domain.NewGraph()
	if in.Graph != nil {
		if err := in.Graph.CheckShape(); err != nil {
			return FlowView{}, err
		}
		g = *in.Graph
	}
	var out FlowView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.checkRefs(ctx, g); err != nil {
			return err
		}
		uid := a.UserID
		f, err := s.d.Repo.CreateFlow(ctx, domain.Flow{
			ID: s.d.IDs.New(), TenantID: a.TenantID, Name: name, Description: desc, Draft: g, CreatedBy: &uid, CreatedAt: s.now(),
		})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "flow.created", TargetType: audit.TargetFlow, TargetID: f.ID, TargetLabel: f.Name}); err != nil {
			return err
		}
		out = s.view(f)
		return nil
	})
	return out, err
}

// UpdateInput is a change of the draft; nil fields stay as they are.
type UpdateInput struct {
	Name, Description *string
	Graph             *domain.Graph
}

// Update saves the draft while version is the flow's (ErrVersionConflict otherwise). The
// builder calls it as the person works, so it writes no audit entry.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int, in UpdateInput) (FlowView, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return FlowView{}, err
	}
	if in.Graph != nil {
		if err := in.Graph.CheckShape(); err != nil {
			return FlowView{}, err
		}
	}
	var out FlowView
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err := s.d.Repo.LockFlow(ctx, id)
		if err != nil {
			return err
		}
		if version != 0 && f.Version != version {
			return domain.ErrVersionConflict
		}
		if f.Archived() {
			return domain.ErrArchived
		}
		name, desc, g := f.Name, f.Description, f.Draft
		if in.Name != nil {
			name = *in.Name
		}
		if in.Description != nil {
			desc = *in.Description
		}
		if name, desc, err = domain.ValidName(name, desc); err != nil {
			return err
		}
		if in.Graph != nil {
			g = *in.Graph
			if err := s.checkRefs(ctx, g); err != nil {
				return err
			}
		}
		if f, err = s.d.Repo.UpdateFlow(ctx, id, name, desc, g, s.now()); err != nil {
			return err
		}
		out = s.view(f)
		return nil
	})
	return out, err
}

// Publish makes the draft the next version, which new runs follow; runs under way keep
// theirs. A *domain.PublishError lists what keeps it from being published.
func (s *Service) Publish(ctx context.Context, id uuid.UUID, version int) (FlowView, domain.Version, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return FlowView{}, domain.Version{}, err
	}
	var out FlowView
	var v domain.Version
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err := s.d.Repo.LockFlow(ctx, id)
		if err != nil {
			return err
		}
		if version != 0 && f.Version != version {
			return domain.ErrVersionConflict
		}
		if f.Archived() {
			return domain.ErrArchived
		}
		if problems, _ := f.Draft.Problems(s.check()); len(problems) > 0 {
			return &domain.PublishError{Problems: problems}
		}
		if err := s.checkRefs(ctx, f.Draft); err != nil {
			return err
		}
		uid := a.UserID
		if v, err = s.d.Repo.Publish(ctx, domain.Version{
			ID: s.d.IDs.New(), TenantID: a.TenantID, FlowID: id, Name: f.Name, Graph: f.Draft, PublishedBy: &uid,
		}, s.now()); err != nil {
			return err
		}
		if f, err = s.d.Repo.GetFlow(ctx, id); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "flow.published", TargetType: audit.TargetFlow, TargetID: id, TargetLabel: f.Name,
			Changes: []audit.Change{{Field: "version", New: v.Number}}}); err != nil {
			return err
		}
		out = s.view(f)
		return nil
	})
	return out, v, err
}

// Archive takes the flow out of the lists and the rules' choices; runs under way finish.
func (s *Service) Archive(ctx context.Context, id uuid.UUID) (FlowView, error) {
	return s.setArchived(ctx, id, true)
}

// Restore brings an archived flow back.
func (s *Service) Restore(ctx context.Context, id uuid.UUID) (FlowView, error) {
	return s.setArchived(ctx, id, false)
}

func (s *Service) setArchived(ctx context.Context, id uuid.UUID, archive bool) (FlowView, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return FlowView{}, err
	}
	var out FlowView
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err := s.d.Repo.LockFlow(ctx, id)
		if err != nil {
			return err
		}
		if f.Archived() == archive {
			out = s.view(f)
			return nil
		}
		var at *time.Time
		action := "flow.restored"
		if archive {
			now := s.now()
			at, action = &now, "flow.archived"
		}
		if f, err = s.d.Repo.SetArchived(ctx, id, at, s.now()); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetFlow, TargetID: id, TargetLabel: f.Name}); err != nil {
			return err
		}
		out = s.view(f)
		return nil
	})
	return out, err
}

// Delete removes a flow that never ran in a conversation (ErrHasRuns otherwise: archive it).
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		f, err := s.d.Repo.LockFlow(ctx, id)
		if err != nil {
			return err
		}
		n, err := s.d.Repo.CountRuns(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrHasRuns
		}
		if err := s.d.Repo.DeleteFlow(ctx, id); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "flow.deleted", TargetType: audit.TargetFlow, TargetID: id, TargetLabel: f.Name})
	})
}

// TestInput is one step of Probar: the draft, where the test run stands and what the person
// did as the contact (spec 0063 §9). Condition answers the Condition block it paused at.
type TestInput struct {
	Graph     domain.Graph
	Run       domain.Run
	Input     domain.Input
	Condition *bool
	Now       time.Time
}

// TestOutput is what the test step did: the messages that would go out, what else the
// blocks would do, and the run as it stands now.
type TestOutput struct {
	Run     domain.Run
	Visited []string
	// Messages are the sends, in order.
	Messages []domain.Send
	// Effects name what the other blocks did (kind and, for a handoff, its team).
	Effects []TestEffect
	// AskCondition: the run paused at a Condition block; the person says whether it holds.
	AskCondition bool
}

// TestEffect is something a block would do to the conversation.
type TestEffect struct {
	Kind    string // actions, saved, handoff, assistant, end
	NodeID  string
	Detail  string
	Actions []domain.Action
	TeamID  *uuid.UUID
}

// Test runs one step of the draft without a conversation or a channel: nothing is sent
// or stored.
func (s *Service) Test(ctx context.Context, in TestInput) (TestOutput, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return TestOutput{}, err
	}
	if err := in.Graph.CheckShape(); err != nil {
		return TestOutput{}, err
	}
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error { return s.checkRefs(ctx, in.Graph) }); err != nil {
		return TestOutput{}, err
	}
	r := in.Run
	r.State = domain.RunActive
	if r.NodeID == "" {
		start, ok := in.Graph.Start()
		if !ok {
			return TestOutput{}, &domain.PublishError{Problems: []domain.Problem{{Code: "no_start"}}}
		}
		r.NodeID, r.Steps, r.Waiting = start.ID, 0, false
	}
	now := in.Now
	if now.IsZero() {
		now = s.now()
	}
	env := &testEnv{condition: in.Condition}
	out, err := domain.Advance(in.Graph, r, in.Input, now, env)
	if err != nil {
		return TestOutput{}, err
	}
	return TestOutput{Run: out.Run, Visited: out.Visited, Messages: env.sends, Effects: env.effects, AskCondition: out.Paused}, nil
}

// testEnv records what the blocks would do.
type testEnv struct {
	condition *bool
	sends     []domain.Send
	effects   []TestEffect
}

func (e *testEnv) Render(text string) string { return text }

func (e *testEnv) Send(s domain.Send) (string, error) {
	e.sends = append(e.sends, s)
	return "", nil
}

func (e *testEnv) Matches(json.RawMessage) (bool, error) {
	if e.condition == nil {
		return false, domain.ErrPause
	}
	v := *e.condition
	e.condition = nil // one answer for one block
	return v, nil
}

func (e *testEnv) Apply(_ string, actions []domain.Action) (bool, error) {
	e.effects = append(e.effects, TestEffect{Kind: "actions", Actions: actions})
	for _, a := range actions {
		if a.Type == domain.ActionAssign {
			return false, nil
		}
	}
	return true, nil
}

func (e *testEnv) Save(d domain.NodeData, _ string) error {
	if d.SaveTo != domain.SaveNone {
		where := d.SaveTo
		if d.SaveTo == domain.SaveAttribute {
			where = "attribute." + d.Attribute
		}
		e.effects = append(e.effects, TestEffect{Kind: "saved", Detail: where})
	}
	return nil
}

func (e *testEnv) Handoff(h domain.Handoff) error {
	if h.Text != "" {
		e.sends = append(e.sends, domain.Send{Key: h.Key, Text: h.Text})
	}
	e.effects = append(e.effects, TestEffect{Kind: "handoff", TeamID: h.TeamID})
	return nil
}

func (e *testEnv) Assistant() (bool, error) {
	e.effects = append(e.effects, TestEffect{Kind: "assistant"})
	return true, nil
}

func (e *testEnv) End(reason string, resolve bool) error {
	d := reason
	if resolve {
		d += ":resolve"
	}
	e.effects = append(e.effects, TestEffect{Kind: "end", Detail: d})
	return nil
}
