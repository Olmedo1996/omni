package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Limits of the periodic jobs.
const (
	SweepLimit = 500
	PurgeLimit = 5000
)

// AlreadyAttended is the reason a start finds another run in the conversation.
const AlreadyAttended = "automation_active"

// Start opens a run of the flow's published version in the conversation and queues its
// first step, in the transaction of ctx (the conversations module calls it under the
// conversation's lock). reason says why it cannot.
func (s *Service) Start(ctx context.Context, flow, conversation uuid.UUID) (uuid.UUID, string, string, error) {
	f, err := s.d.Repo.GetFlow(ctx, flow)
	if errors.Is(err, domain.ErrNotFound) {
		return uuid.Nil, "", domain.StartFlowNotFound, nil
	}
	if err != nil {
		return uuid.Nil, "", "", err
	}
	if f.Archived() || !f.Published() {
		return uuid.Nil, "", domain.StartFlowNotPublished, nil
	}
	v, err := s.d.Repo.GetVersion(ctx, *f.PublishedVersionID)
	if err != nil {
		return uuid.Nil, "", "", err
	}
	start, ok := v.Graph.Start()
	if !ok {
		return uuid.Nil, "", domain.StartFlowNotPublished, nil
	}
	r, ok, err := s.d.Repo.InsertRun(ctx, domain.Run{
		ID: s.d.IDs.New(), TenantID: f.TenantID, FlowID: f.ID, VersionID: v.ID, ConversationID: conversation,
		State: domain.RunActive, NodeID: start.ID, Answers: map[string]string{}, StartedAt: s.now(),
	})
	if err != nil {
		return uuid.Nil, "", "", err
	}
	if !ok {
		return uuid.Nil, "", AlreadyAttended, nil
	}
	if err := s.d.Enqueuer.EnqueueAdvance(ctx, f.TenantID, r.ID, 0); err != nil {
		return uuid.Nil, "", "", err
	}
	runsStarted(ctx)
	return r.ID, f.Name, "", nil
}

// Heard queues the run to read the contact's message, in the transaction of ctx.
func (s *Service) Heard(ctx context.Context, run uuid.UUID, seq int64) error {
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return s.d.Enqueuer.EnqueueAdvance(ctx, t, run, seq)
}

// Ended closes a run the conversation stopped (a person answered, assigned, resolved,
// snoozed or pressed Detener), in the transaction of ctx.
func (s *Service) Ended(ctx context.Context, run uuid.UUID, reason string) error {
	ok, err := s.d.Repo.EndRun(ctx, run, domain.RunStopped, reason, s.now())
	if ok {
		runsEnded(ctx, domain.RunStopped, reason)
	}
	return err
}

// Advance is the job of a run: under its row lock it reads the conversation and moves the
// run with what happened (its start, an answer of the contact, or its time coming), until
// it waits or ends. A run that ended or has nothing new is left as it is.
func (s *Service) Advance(ctx context.Context, tenant, id uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return domain.ErrJobTenant
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		r, err := s.d.Repo.LockRun(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if r.State != domain.RunActive {
			return nil
		}
		now := s.now()
		st, err := s.d.Conversations.State(ctx, r.ConversationID, r.ID, r.ReadSeq)
		if err != nil {
			return err
		}
		if !st.Attended {
			// The conversation no longer has this run (it ended without telling): close it.
			_, err := s.d.Repo.EndRun(ctx, r.ID, domain.RunStopped, "closed", now)
			return err
		}
		var in domain.Input
		switch {
		case !r.Started():
			in = domain.Input{Kind: domain.InputStart}
		case r.Waiting && len(st.Incoming) > 0:
			in = answer(st.Incoming)
		case r.Waiting && r.WaitUntil != nil && !now.Before(*r.WaitUntil):
			in = domain.Input{Kind: domain.InputTimeout}
		default:
			return nil
		}
		v, err := s.d.Repo.GetVersion(ctx, r.VersionID)
		if err != nil {
			return err
		}
		f, err := s.d.Repo.GetFlow(ctx, r.FlowID)
		if err != nil {
			return err
		}
		env := &jobEnv{s: s, ctx: ctx, run: r, name: f.Name, state: st}
		out, err := domain.Advance(v.Graph, r, in, now, env)
		if s.d.Conversations.Lost(err) {
			_, err := s.d.Repo.EndRun(ctx, r.ID, domain.RunStopped, "closed", now)
			return err
		}
		if err != nil {
			return err
		}
		next := out.Run
		if st.LastIncomingSeq > next.ReadSeq {
			next.ReadSeq = st.LastIncomingSeq
		}
		for _, n := range out.Visited {
			if node, ok := v.Graph.Node(n); ok {
				stepsWalked(ctx, node.Type)
			}
		}
		if !out.Moved && next.ReadSeq == r.ReadSeq {
			return nil
		}
		saved, err := s.d.Repo.SaveRun(ctx, next)
		if err != nil {
			return err
		}
		if saved && next.State != domain.RunActive {
			runsEnded(ctx, next.State, next.Reason)
		}
		return nil
	})
}

// answer is the contact's message a waiting run reads: the newest that chose an option, or
// else the newest.
func answer(ms []Incoming) domain.Input {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].ChosenKey != "" {
			return domain.Input{Kind: domain.InputAnswer, Text: ms[i].Body, ChosenKey: ms[i].ChosenKey}
		}
	}
	last := ms[len(ms)-1]
	return domain.Input{Kind: domain.InputAnswer, Text: last.Body}
}

// Sweep queues, company by company, the runs whose time came. It is a periodic job.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "flows: list companies to sweep due runs", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.Tenants(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	total := 0
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			now := s.now()
			ids, err := s.d.Repo.DueRuns(ctx, now, SweepLimit)
			if err != nil {
				return err
			}
			for _, id := range ids {
				// One advance per minute of the sweep at most; the run itself decides.
				if err := s.d.Enqueuer.EnqueueAdvance(ctx, t, id, -now.Truncate(time.Minute).Unix()); err != nil {
					return err
				}
			}
			total += len(ids)
			return nil
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// Purge deletes, company by company, the ended runs older than the retention. It is a
// daily job.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	if err := s.d.Tx.WithoutTenant(ctx, "flows: list companies to purge runs", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.Tenants(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	var total int64
	before := s.now().Add(-domain.RunRetention)
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.PurgeRuns(ctx, before, PurgeLimit)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// jobEnv acts on the conversation of a run for the blocks.
type jobEnv struct {
	s       *Service
	ctx     context.Context
	run     domain.Run
	name    string
	state   State
	contact *Contact
}

func clientID(run uuid.UUID, key string) string {
	h := sha256.Sum256([]byte(run.String() + "/" + key))
	return "flow-" + hex.EncodeToString(h[:16])
}

func (e *jobEnv) Render(text string) string {
	if e.s.d.Texts == nil || !strings.Contains(text, "{{") {
		return text
	}
	if e.contact == nil {
		c := Contact{}
		if e.s.d.Contacts != nil {
			got, err := e.s.d.Contacts.Get(e.ctx, e.state.ContactID)
			if err == nil {
				c = got
			} else {
				e.s.d.Logger.WarnContext(e.ctx, "flows: contact for variables not read", slog.Any("error", err))
			}
		}
		e.contact = &c
	}
	return e.s.d.Texts.Render(text, *e.contact, e.state.Number)
}

func (e *jobEnv) Send(m domain.Send) (string, error) {
	st := Step{Kind: StepSendMessage, Body: m.Text, ClientMessageID: clientID(e.run.ID, m.Key)}
	if len(m.Options) > 0 {
		st.Options, st.ListButton = m.Options, m.ListButton
	}
	problems, err := e.s.d.Conversations.Steps(e.ctx, e.name, e.run.ConversationID, e.run.ID, []Step{st})
	if err != nil {
		return "", err
	}
	if len(problems) > 0 && problems[0] != "" {
		e.s.d.Logger.InfoContext(e.ctx, "flows: a message did not go out", slog.String("problem", problems[0]))
		return problems[0], nil
	}
	return "", nil
}

func (e *jobEnv) Matches(raw json.RawMessage) (bool, error) {
	if e.s.d.Conditions == nil {
		return false, nil
	}
	return e.s.d.Conditions.Matches(e.ctx, e.run.ConversationID, raw)
}

func (e *jobEnv) Apply(_ string, actions []domain.Action) (bool, error) {
	steps := make([]Step, 0, len(actions))
	for _, a := range actions {
		st := Step{Kind: a.Type, Tags: a.Tags, Priority: a.Priority}
		switch a.Type {
		case domain.ActionSetTeam:
			if a.TeamID != nil {
				st.Team = *a.TeamID
			}
		case domain.ActionAssign:
			st.Kind, st.User = StepAssignUser, *a.UserID
		}
		steps = append(steps, st)
	}
	if _, err := e.s.d.Conversations.Steps(e.ctx, e.name, e.run.ConversationID, e.run.ID, steps); err != nil {
		return false, err
	}
	st, err := e.s.d.Conversations.State(e.ctx, e.run.ConversationID, e.run.ID, e.run.ReadSeq)
	if err != nil {
		return false, err
	}
	return st.Attended, nil
}

func (e *jobEnv) Save(d domain.NodeData, value string) error {
	switch d.SaveTo {
	case domain.SaveContactName, domain.SaveContactEmail, domain.SaveContactPhone:
		if e.s.d.Contacts == nil {
			return nil
		}
		if err := e.s.d.Contacts.SaveField(e.ctx, e.state.ContactID, d.SaveTo, value); err != nil {
			// A value the contact cannot keep never stops the flow: the answer stays in the run.
			e.s.d.Logger.InfoContext(e.ctx, "flows: an answer was not kept on the contact", slog.Any("error", err))
		}
		e.contact = nil
	case domain.SaveAttribute:
		raw, _ := json.Marshal(value)
		if d.Validate == domain.ValidateNumber {
			if f, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64); err == nil {
				raw, _ = json.Marshal(f)
			}
		}
		err := e.s.d.Conversations.SaveAttribute(e.ctx, e.name, e.run.ConversationID, e.run.ID, d.Attribute, raw)
		if e.s.d.Conversations.Lost(err) {
			return err
		}
		if err != nil {
			e.s.d.Logger.InfoContext(e.ctx, "flows: an answer was not kept in the attribute", slog.Any("error", err))
		}
	}
	return nil
}

// note is what the people read when the flow hands over: the flow's name and the answers.
func note(name string, answers map[string]string) string {
	if len(answers) == 0 {
		return ""
	}
	keys := make([]string, 0, len(answers))
	for k := range answers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("«" + name + "»")
	for _, k := range keys {
		b.WriteString("\n" + k + ": " + answers[k])
	}
	return b.String()
}

func (e *jobEnv) Handoff(h domain.Handoff) error {
	in := Handoff{Note: note(e.name, h.Answers), NoteID: clientID(e.run.ID, h.Key+"/note"), Team: h.TeamID}
	if strings.TrimSpace(h.Text) != "" {
		in.Message, in.MessageID = h.Text, clientID(e.run.ID, h.Key)
	}
	return e.s.d.Conversations.Handoff(e.ctx, e.name, e.run.ConversationID, e.run.ID, in)
}

func (e *jobEnv) Assistant() (bool, error) {
	return e.s.d.Conversations.ToAssistant(e.ctx, e.name, e.run.ConversationID, e.run.ID)
}

func (e *jobEnv) End(reason string, resolve bool) error {
	return e.s.d.Conversations.End(e.ctx, e.name, e.run.ConversationID, e.run.ID, reason, resolve)
}
