package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// Step kinds of a macro (spec 0024 §5.4), already resolved by the replies module.
const (
	StepSendMessage  = "send_message"
	StepAddNote      = "add_note"
	StepAddTags      = "add_tags"
	StepRemoveTags   = "remove_tags"
	StepSetPriority  = "set_priority"
	StepSetTeam      = "set_team"
	StepAssignMe     = "assign_me"
	StepAssignUser   = "assign_user"
	StepAssignNobody = "assign_nobody"
	StepResolve      = "resolve"
	// Spec 0031, rules only: snooze until a time, and hand to automatic assignment.
	StepSnooze     = "snooze"
	StepAutoAssign = "auto_assign"
	// Spec 0048, rules only: the AI assistant attends the conversation.
	StepAIAssist = "ai_assist"
	// Spec 0063, rules only: a flow attends the conversation.
	StepStartFlow = "start_flow"
	// StepSetAttributes fills custom attributes of the conversation (spec 0064, the assistant).
	StepSetAttributes = "set_attributes"
)

// Step is one action of a macro with its text already rendered.
type Step struct {
	Kind            string
	Body            string    // send_message, add_note
	ClientMessageID string    // send_message, add_note: derived from the idempotency key
	Tags            []string  // add_tags, remove_tags
	Priority        string    // set_priority
	Team            uuid.UUID // set_team; uuid.Nil = out of its team
	User            uuid.UUID // assign_user
	Until           time.Time // snooze
	Flow            uuid.UUID // start_flow
	// Attributes are the values of set_attributes (spec 0064: the AI assistant).
	Attributes customattrs.Request
	// Options make the message of send_message a message with options (spec 0062).
	Options *domain.OptionsInput
}

// StepResult is what one step did. Problem is set when it cannot be applied, with a reason
// of spec 0024 §4; then Applied means nothing.
type StepResult struct {
	Applied bool
	Problem string
}

// MacroTarget is what the variables of a macro need from the conversation.
type MacroTarget struct {
	ID, InboxID, ContactID uuid.UUID
	Number                 int64
}

// LockForMacro takes the row lock of a conversation the person may see and write, in the
// transaction of ctx, so that the steps that follow see no change by anybody else.
func (s *Service) LockForMacro(ctx context.Context, id uuid.UUID) (MacroTarget, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return MacroTarget{}, err
	}
	var out MacroTarget
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		out = MacroTarget{ID: c.ID, InboxID: c.InboxID, ContactID: c.ContactID, Number: c.Number}
		return nil
	})
	return out, err
}

// ApplySteps runs the steps of a macro, in order, in the transaction of ctx, through the
// same use cases an agent uses one by one (so their rules and invariants hold). A step
// that cannot be applied gets its Problem and the next ones still run, so that every
// problem is reported at once; the caller then rolls the transaction back, and nothing is
// applied. With no problem the macro_applied event is added to the timeline. Any other
// error is returned as is.
func (s *Service) ApplySteps(ctx context.Context, id, macro uuid.UUID, steps []Step) ([]StepResult, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StepResult, len(steps))
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		failed := false
		for i, st := range steps {
			applied, err := s.step(ctx, a, id, st)
			if reason := stepProblem(err); reason != "" {
				out[i], failed = StepResult{Problem: reason}, true
				continue
			}
			if err != nil {
				return err
			}
			out[i] = StepResult{Applied: applied}
		}
		if failed {
			return nil
		}
		uid := a.UserID
		return s.d.Repo.InsertEvent(ctx, domain.Event{
			ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventMacroApplied, ActorType: domain.ActorUser,
			ActorID: &uid, TargetID: &macro, CreatedAt: s.d.Clock.Now(),
		})
	})
	return out, err
}

// step runs one step; applied is false when it was already so.
func (s *Service) step(ctx context.Context, a Actor, id uuid.UUID, st Step) (bool, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return false, err
	}
	switch st.Kind {
	case StepSendMessage, StepAddNote:
		kind := domain.KindMessage
		if st.Kind == StepAddNote {
			kind = domain.KindNote
		}
		in := SendInput{Kind: kind, Body: st.Body, ClientMessageID: st.ClientMessageID}
		if kind == domain.KindMessage {
			in.Options = st.Options
		}
		_, created, err := s.Send(ctx, id, in)
		return created, err
	case StepAddTags, StepRemoveTags:
		tags, err := s.d.Repo.TagsFor(ctx, []uuid.UUID{id})
		if err != nil {
			return false, err
		}
		current := tags[id]
		next := slices.Clone(current)
		for _, t := range st.Tags {
			has := slices.Contains(next, t)
			switch {
			case st.Kind == StepAddTags && !has:
				next = append(next, t)
			case st.Kind == StepRemoveTags && has:
				next = slices.DeleteFunc(next, func(x string) bool { return x == t })
			}
		}
		if len(next) == len(current) {
			return false, nil // adding only adds and removing only removes
		}
		_, err = s.SetTags(ctx, id, next)
		return err == nil, err
	case StepSetPriority:
		if string(c.Priority) == st.Priority {
			return false, nil
		}
		_, err := s.SetPriority(ctx, id, domain.Priority(st.Priority), 0)
		return err == nil, err
	case StepSetTeam:
		if (c.TeamID == nil && st.Team == uuid.Nil) || (c.TeamID != nil && *c.TeamID == st.Team) {
			return false, nil
		}
		_, err := s.SetTeam(ctx, id, st.Team, 0)
		return err == nil, err
	case StepAssignMe:
		switch {
		case c.AssigneeID != nil && *c.AssigneeID == a.UserID:
			return false, nil
		case c.AssigneeID == nil:
			_, err := s.Claim(ctx, id)
			return err == nil, err
		}
		_, err := s.Assign(ctx, id, a.UserID, 0)
		return err == nil, err
	case StepAssignUser, StepAssignNobody:
		target := st.User
		if st.Kind == StepAssignNobody {
			target = uuid.Nil
		}
		if (c.AssigneeID == nil && target == uuid.Nil) || (c.AssigneeID != nil && *c.AssigneeID == target) {
			return false, nil
		}
		_, err := s.Assign(ctx, id, target, 0)
		return err == nil, err
	case StepResolve:
		if c.Status == domain.StatusResolved {
			return false, nil
		}
		_, err := s.Resolve(ctx, id, 0)
		return err == nil, err
	case StepSnooze:
		return s.snooze(ctx, a, id, st.Until)
	case StepAIAssist:
		if a.Rule == nil {
			return false, domain.ErrForbidden
		}
		return s.startAssistant(ctx, a, c)
	case StepSetAttributes:
		if a.Assistant == nil || s.d.Attributes == nil {
			return false, domain.ErrForbidden
		}
		next, err := s.applyAttributes(ctx, a, c, st.Attributes)
		if err != nil {
			return false, err
		}
		return next.Version != c.Version, nil
	case StepStartFlow:
		if a.Rule == nil {
			return false, domain.ErrForbidden
		}
		return s.startFlow(ctx, a, id, st.Flow)
	case StepAutoAssign:
		// Back to the queue, where automatic assignment hands it out (spec 0027); one that
		// already waits is asked about again.
		if !c.Status.Active() {
			return false, domain.ErrConversationResolved
		}
		if c.AssigneeID == nil {
			return false, s.trigger(ctx, c.InboxID, nil)
		}
		_, err := s.Assign(ctx, id, uuid.Nil, 0)
		return err == nil, err
	}
	return false, domain.ErrInvalidMessage
}

// stepProblem translates the errors a person can fix into the reasons of spec 0024 §4; any
// other error is "" and stops the macro.
func stepProblem(err error) string {
	for _, m := range []struct {
		err    error
		reason string
	}{
		{domain.ErrForbidden, "forbidden"},
		{domain.ErrNotAssignable, "not_assignable"},
		{domain.ErrUnknownTeam, "unknown_team"},
		{domain.ErrConversationResolved, "conversation_resolved"},
		{domain.ErrInvalidTransition, "conversation_resolved"},
		{domain.ErrReplyWindowClosed, "reply_window_closed"},
		{domain.ErrContactBlocked, "contact_blocked"},
		{domain.ErrNotAssignee, "not_assignee"},
		{domain.ErrInvalidTags, "too_many_tags"},
		{domain.ErrInvalidMessage, "invalid"},
		{domain.ErrInvalidPriority, "invalid"},
		{domain.ErrInvalidSnooze, "invalid"},
		{domain.ErrOwned, "conversation_owned"},
	} {
		if errors.Is(err, m.err) {
			return m.reason
		}
	}
	var ue *AssistantUnavailableError
	if errors.As(err, &ue) {
		return ue.Reason
	}
	var fe *FlowUnavailableError
	if errors.As(err, &fe) {
		return fe.Reason
	}
	var me *customattrs.MissingError
	if errors.As(err, &me) {
		return domain.ReasonRequiredAttributes
	}
	return ""
}
