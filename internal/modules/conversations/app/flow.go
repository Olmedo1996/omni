package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// Flows is the flows module (spec 0063), set late with UseFlows. Every method runs in the
// transaction of ctx, and what it queues exists only if ctx commits.
type Flows interface {
	// Start opens a run of the flow's published version in the conversation and queues its
	// first step. reason is why it cannot (flow_not_found, flow_not_published).
	Start(ctx context.Context, flow, conversation uuid.UUID) (run uuid.UUID, name, reason string, err error)
	// Heard queues the run to read the contact's message seq.
	Heard(ctx context.Context, run uuid.UUID, seq int64) error
	// Ended closes a run that the conversation stopped, with the reason.
	Ended(ctx context.Context, run uuid.UUID, reason string) error
}

// UseFlows connects the flows module.
func (s *Service) UseFlows(f Flows) { s.d.Flows = f }

// FlowUnavailableError is why a flow cannot start in a conversation now.
type FlowUnavailableError struct{ Reason string }

func (e *FlowUnavailableError) Error() string {
	return "conversations: the flow cannot start: " + e.Reason
}

// Reasons a start_flow step is not applied, for the history of the rule.
const (
	FlowNotConfigured = "flows_not_configured"
	FlowAlreadyActive = "automation_active"
)

// startFlow is the start_flow step of a rule: the flow attends an active conversation
// without an owner, which waits as pending (spec 0063 §4). Like the assistant, one that
// automatic assignment handed out and no person answered is taken back. applied is false
// when that flow already attends it.
func (s *Service) startFlow(ctx context.Context, a Actor, id, flow uuid.UUID) (bool, error) {
	if s.d.Flows == nil {
		return false, &FlowUnavailableError{Reason: FlowNotConfigured}
	}
	c, err := s.d.Repo.Lock(ctx, id)
	if err != nil {
		return false, err
	}
	if c.Status != domain.StatusOpen && c.Status != domain.StatusPending {
		return false, domain.ErrConversationResolved
	}
	if c.FlowRunID != nil || c.AssistantSince != nil {
		return false, &FlowUnavailableError{Reason: FlowAlreadyActive}
	}
	if c.AssigneeID != nil {
		kind, err := s.d.Repo.LastOwnershipKind(ctx, c.ID)
		if err != nil {
			return false, err
		}
		if kind != domain.EventAutoAssigned || c.FirstReplyAt != nil {
			return false, domain.ErrOwned
		}
		if _, err := s.setOwner(ctx, a, c, uuid.Nil, domain.EventUnassigned, nil); err != nil {
			return false, err
		}
	}
	run, name, reason, err := s.d.Flows.Start(ctx, flow, c.ID)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return false, &FlowUnavailableError{Reason: reason}
	}
	now := s.d.Clock.Now()
	c, err = s.d.Repo.StartFlow(ctx, c.ID, run, name, now)
	if errors.Is(err, domain.ErrNotFound) {
		// Under the lock this does not happen; the run must not stay open for nobody.
		if err := s.d.Flows.Ended(ctx, run, domain.FlowFailed); err != nil {
			return false, err
		}
		return false, domain.ErrOwned
	}
	if err != nil {
		return false, err
	}
	f := flow
	if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventFlowStarted, TargetID: &f, Fields: []string{name}, CreatedAt: now,
	})); err != nil {
		return false, err
	}
	return true, s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// endFlow opens a conversation a flow attends in the queue, with the event that says why, in
// the transaction of ctx. tell closes the run in the flows module too (false when the flows
// module is the one ending it).
func (s *Service) endFlow(ctx context.Context, a Actor, c domain.Conversation, reason string, tell bool) (domain.Conversation, error) {
	return s.endFlowStamped(ctx, a.stamp, c, reason, tell)
}

// endFlowStamped is endFlow with the actor of the event set by stamp.
func (s *Service) endFlowStamped(ctx context.Context, stamp func(domain.Event) domain.Event, c domain.Conversation, reason string, tell bool) (domain.Conversation, error) {
	if c.FlowRunID == nil {
		return c, nil
	}
	run := *c.FlowRunID
	now := s.d.Clock.Now()
	c, err := s.d.Repo.EndFlow(ctx, c.ID, run, now)
	if err != nil {
		return c, err
	}
	if err := s.d.Repo.InsertEvent(ctx, stamp(domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventFlowEnded, Reason: reason, CreatedAt: now,
	})); err != nil {
		return c, err
	}
	if tell && s.d.Flows != nil {
		if err := s.d.Flows.Ended(ctx, run, reason); err != nil {
			return c, err
		}
	}
	return c, s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// leaveFlow ends the flow that attends the locked conversation before a change it cannot
// live with: an owner, a resolve or a snooze. Nothing happens without a flow.
func (s *Service) leaveFlow(ctx context.Context, a Actor, c domain.Conversation, reason string) (domain.Conversation, error) {
	if c.FlowRunID == nil {
		return c, nil
	}
	return s.endFlow(ctx, a, c, reason, true)
}

// FlowMessage is a message of the contact a flow reads: its text and the option it chose.
type FlowMessage struct {
	Seq       int64
	Body      string
	ChosenKey string // "" when it chose none
}

// FlowState is what a run of a flow reads of its conversation.
type FlowState struct {
	// Attended: the run still attends the conversation.
	Attended        bool
	ContactID       uuid.UUID
	Number          int64
	LastIncomingSeq int64
	// Incoming are the contact's messages after the seq asked for, oldest first.
	Incoming []FlowMessage
}

// FlowState reads the conversation for a run, in the transaction of ctx (a job of its
// company). A conversation that does not exist reads as not attended.
func (s *Service) FlowState(ctx context.Context, id, run uuid.UUID, afterSeq int64) (FlowState, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return FlowState{}, nil
	}
	if err != nil {
		return FlowState{}, err
	}
	st := FlowState{
		Attended: c.FlowRunID != nil && *c.FlowRunID == run, ContactID: c.ContactID, Number: c.Number, LastIncomingSeq: c.LastIncomingSeq,
	}
	if !st.Attended || c.LastIncomingSeq <= afterSeq {
		return st, nil
	}
	ms, err := s.d.Messages.List(ctx, id, 0, 50) // newest first
	if err != nil {
		return st, err
	}
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		if m.Seq <= afterSeq || m.Direction != domain.DirectionIncoming || m.Kind != domain.KindMessage {
			continue
		}
		fm := FlowMessage{Seq: m.Seq, Body: strings.TrimSpace(m.Body)}
		if m.ChosenOption != nil {
			fm.ChosenKey = m.ChosenOption.Key
		}
		st.Incoming = append(st.Incoming, fm)
	}
	return st, nil
}

// flowActing checks that a run of a flow acts in ctx (the automation actor the flows module
// sets) and returns the actor.
func (s *Service) flowActing(ctx context.Context) (Actor, error) {
	if _, ok := AutomationOf(ctx); !ok {
		return Actor{}, domain.ErrForbidden
	}
	return s.d.Auth.Write(ctx)
}

// lockFlow locks the conversation and checks the run attends it.
func (s *Service) lockFlow(ctx context.Context, id, run uuid.UUID) (domain.Conversation, error) {
	c, err := s.d.Repo.Lock(ctx, id)
	if err != nil {
		return c, err
	}
	if c.FlowRunID == nil || *c.FlowRunID != run {
		return c, domain.ErrFlowNotAttended
	}
	return c, nil
}

// FlowSteps applies the steps of a block of a run while the run attends the conversation:
// its messages, and the actions of an Action block. A step that cannot be applied is
// reported, as for a rule; the others go on. ErrFlowNotAttended when the run lost it.
func (s *Service) FlowSteps(ctx context.Context, id, run uuid.UUID, steps []Step) ([]StepResult, error) {
	a, err := s.flowActing(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StepResult, len(steps))
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		if _, err := s.lockFlow(ctx, id, run); err != nil {
			return err
		}
		for i, st := range steps {
			if st.Kind == StepAIAssist || st.Kind == StepStartFlow || st.Kind == StepResolve || st.Kind == StepSnooze {
				out[i] = StepResult{Problem: "invalid"} // a block ends the run through FlowEnd instead
				continue
			}
			applied, err := s.step(ctx, a, id, st)
			if reason := stepProblem(err); reason != "" {
				out[i] = StepResult{Problem: reason}
				continue
			}
			if err != nil {
				return err
			}
			out[i] = StepResult{Applied: applied}
			// An assignment ends the run (the conversation has a person now).
			if c, err := s.d.Repo.Get(ctx, id); err != nil {
				return err
			} else if c.FlowRunID == nil {
				return nil
			}
		}
		return nil
	})
	return out, err
}

// FlowSave stores an answer of the contact in a custom attribute of the conversation (spec
// 0063 §5), checked against its definition. ErrFlowNotAttended when the run lost it.
func (s *Service) FlowSave(ctx context.Context, id, run uuid.UUID, key string, value []byte) error {
	a, err := s.flowActing(ctx)
	if err != nil {
		return err
	}
	if s.d.Attributes == nil {
		return errNoAttributes
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.lockFlow(ctx, id, run)
		if err != nil {
			return err
		}
		_, err = s.applyAttributes(ctx, a, c, customattrs.Request{Set: map[string]json.RawMessage{key: value}})
		return err
	})
}

// FlowEnd ends the run in its conversation: completed (resolve resolves it), no_answer,
// failed or loop. The conversation waits in the queue, unless resolved. A conversation the
// run no longer attends is left as it is.
func (s *Service) FlowEnd(ctx context.Context, id, run uuid.UUID, reason string, resolve bool) error {
	if !domain.ValidFlowEnd(reason) {
		return domain.ErrInvalidMessage
	}
	a, err := s.flowActing(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.lockFlow(ctx, id, run)
		if errors.Is(err, domain.ErrFlowNotAttended) {
			return nil
		}
		if err != nil {
			return err
		}
		if c, err = s.endFlow(ctx, a, c, reason, false); err != nil {
			return err
		}
		if resolve && reason == domain.FlowCompleted {
			_, err := s.Resolve(ctx, id, 0)
			if stepProblem(err) == "" && err != nil {
				return err // a resolve the conversation does not allow leaves it open
			}
			return nil
		}
		return s.trigger(ctx, c.InboxID, nil)
	})
}

// FlowHandoff hands the conversation of a run to the people of the company: message, when
// set, goes to the contact first (one that cannot go out does not keep it from them), team
// moves it, and a note tells the people what the contact answered. The conversation opens
// in the queue. A conversation the run no longer attends is left as it is.
func (s *Service) FlowHandoff(ctx context.Context, id, run uuid.UUID, h FlowHandoffInput) error {
	a, err := s.flowActing(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		_, err := s.lockFlow(ctx, id, run)
		if errors.Is(err, domain.ErrFlowNotAttended) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(h.Message) != "" {
			_, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindMessage, Body: h.Message, ClientMessageID: h.MessageID})
			if err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if strings.TrimSpace(h.Note) != "" {
			_, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindNote, Body: h.Note, ClientMessageID: h.NoteID})
			if err != nil && stepProblem(err) == "" {
				return err
			}
		}
		if h.Team != nil {
			if _, err := s.SetTeam(ctx, id, *h.Team, 0); err != nil && stepProblem(err) == "" {
				return err
			}
		}
		c, err := s.d.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if c, err = s.endFlow(ctx, a, c, domain.FlowHandoff, false); err != nil {
			return err
		}
		return s.trigger(ctx, c.InboxID, nil)
	})
}

// FlowHandoffInput is what a Pass to a person block does.
type FlowHandoffInput struct {
	Message, MessageID string
	Note, NoteID       string
	Team               *uuid.UUID
}

// FlowToAssistant hands the conversation of a run to the AI assistant (spec 0048). Without
// an assistant ready, it goes to the people instead and ok is false. A conversation the run
// no longer attends is left as it is.
func (s *Service) FlowToAssistant(ctx context.Context, id, run uuid.UUID) (ok bool, err error) {
	a, err := s.flowActing(ctx)
	if err != nil {
		return false, err
	}
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.lockFlow(ctx, id, run)
		if errors.Is(err, domain.ErrFlowNotAttended) {
			return nil
		}
		if err != nil {
			return err
		}
		ready := s.d.Assistant != nil
		if ready {
			_, reason, err := s.d.Assistant.Ready(ctx)
			if err != nil {
				return err
			}
			ready = reason == ""
		}
		reason := domain.FlowAssistant
		if !ready {
			reason = domain.FlowHandoff
		}
		if c, err = s.endFlow(ctx, a, c, reason, false); err != nil {
			return err
		}
		if !ready {
			return s.trigger(ctx, c.InboxID, nil)
		}
		started, err := s.startAssistant(ctx, a, c)
		if err != nil {
			return err
		}
		ok = started
		return nil
	})
	return ok, err
}

// StopFlow is a person ending the flow's attention without answering: the conversation
// waits in the queue. ErrFlowNotAttended when no flow attends it.
func (s *Service) StopFlow(ctx context.Context, id uuid.UUID) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	var out View
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		if c.FlowRunID == nil {
			return domain.ErrFlowNotAttended
		}
		if c, err = s.endFlow(ctx, a, c, domain.FlowStopped, true); err != nil {
			return err
		}
		if err := s.trigger(ctx, c.InboxID, nil); err != nil {
			return err
		}
		vs, err := s.views(ctx, a, []domain.Conversation{c})
		if err != nil {
			return err
		}
		out = vs[0]
		return nil
	})
	return out, err
}

// takeFromFlow is a person answering a conversation a flow attends: the flow stops and the
// person takes it, as with the assistant.
func (s *Service) takeFromFlow(ctx context.Context, a Actor, c domain.Conversation) error {
	c, err := s.endFlow(ctx, a, c, domain.FlowAgentReplied, true)
	if err != nil {
		return err
	}
	ok, err := s.d.Inboxes.IsMember(ctx, c.InboxID, a.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return s.trigger(ctx, c.InboxID, nil)
	}
	uid := a.UserID
	_, err = s.setOwner(ctx, a, c, uid, domain.EventClaimed, &uid)
	return err
}
