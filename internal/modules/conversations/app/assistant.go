package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Assistant is the AI assistant of the company (spec 0048, module ai), set late with
// UseAssistant. Both methods run in the transaction of ctx.
type Assistant interface {
	// Ready is the name the assistant signs with, or why it cannot attend now (a reason of
	// the rule's history, such as ai_not_configured).
	Ready(ctx context.Context) (name, reason string, err error)
	// Queue enqueues its reply to the contact's messages up to seq, which exists only if ctx
	// commits.
	Queue(ctx context.Context, conversation uuid.UUID, seq int64) error
}

// UseAssistant connects the AI assistant.
func (s *Service) UseAssistant(a Assistant) { s.d.Assistant = a }

// AssistantUnavailableError is why the assistant cannot take a conversation now.
type AssistantUnavailableError struct{ Reason string }

func (e *AssistantUnavailableError) Error() string {
	return "conversations: the assistant is not available: " + e.Reason
}

type assistantKey struct{}

// AssistantActor is the assistant writing in a conversation of its company.
type AssistantActor struct {
	TenantID uuid.UUID
	Name     string
}

// WithAssistant returns a context in which the use cases act as the AI assistant of the
// company. Only the AI module creates it, from a job of that company.
func WithAssistant(ctx context.Context, a AssistantActor) context.Context {
	return context.WithValue(ctx, assistantKey{}, a)
}

// AssistantOf returns the assistant acting in ctx, if any.
func AssistantOf(ctx context.Context) (AssistantActor, bool) {
	a, ok := ctx.Value(assistantKey{}).(AssistantActor)
	return a, ok
}

// startAssistant is the ai_assist step of a rule: the assistant attends an active
// conversation without an owner, which waits as pending, and answers what is there. One
// that automatic assignment handed out before the rule ran, and no person answered, is taken
// back from its owner. applied is false when the assistant already attends it.
func (s *Service) startAssistant(ctx context.Context, a Actor, c domain.Conversation) (bool, error) {
	if c.AssistantSince != nil {
		return false, nil
	}
	if c.FlowRunID != nil {
		return false, &FlowUnavailableError{Reason: FlowAlreadyActive}
	}
	if s.d.Assistant == nil {
		return false, &AssistantUnavailableError{Reason: "ai_not_configured"}
	}
	if c.Status != domain.StatusOpen && c.Status != domain.StatusPending {
		return false, domain.ErrConversationResolved
	}
	_, reason, err := s.d.Assistant.Ready(ctx)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return false, &AssistantUnavailableError{Reason: reason}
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
	now := s.d.Clock.Now()
	c, err = s.d.Repo.StartAssistant(ctx, c.ID, now)
	if errors.Is(err, domain.ErrNotFound) {
		return false, domain.ErrOwned // someone took it meanwhile
	}
	if err != nil {
		return false, err
	}
	if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventAssistantStarted, CreatedAt: now,
	})); err != nil {
		return false, err
	}
	if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
		return false, err
	}
	return true, s.d.Assistant.Queue(ctx, c.ID, c.LastIncomingSeq)
}

// endAssistant opens a conversation the assistant attends in the queue, with the event that
// says why, in the transaction of ctx. assign gives it to the person who answered.
func (s *Service) endAssistant(ctx context.Context, a Actor, c domain.Conversation, kind, reason string) (domain.Conversation, error) {
	now := s.d.Clock.Now()
	c, err := s.d.Repo.EndAssistant(ctx, c.ID, now)
	if err != nil {
		return c, err
	}
	if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: kind, Reason: reason, CreatedAt: now,
	})); err != nil {
		return c, err
	}
	if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
		return c, err
	}
	return c, nil
}

// AssistantState is what the assistant's reply job reads of a conversation.
type AssistantState struct {
	Active bool
	// Replies it sent and the last message of the contact it answered.
	Replies     int
	AnsweredSeq int64
	// LastIncomingSeq is the contact's newest message; LastIncomingText says whether the
	// messages after AnsweredSeq carry any text.
	LastIncomingSeq  int64
	LastIncomingText bool
}

// AssistantState reads the conversation for the assistant, in the transaction of ctx (a job
// of its company). A conversation that does not exist reads as not attended.
func (s *Service) AssistantState(ctx context.Context, id uuid.UUID) (AssistantState, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return AssistantState{}, nil
	}
	if err != nil {
		return AssistantState{}, err
	}
	st := AssistantState{
		Active: c.AssistantSince != nil, Replies: c.AssistantReplies, AnsweredSeq: c.AssistantSeq,
		LastIncomingSeq: c.LastIncomingSeq,
	}
	if !st.Active || c.LastIncomingSeq <= c.AssistantSeq {
		return st, nil
	}
	ms, err := s.d.Messages.List(ctx, id, 0, 50)
	if err != nil {
		return st, err
	}
	for _, m := range ms {
		if m.Seq > c.AssistantSeq && m.Direction == domain.DirectionIncoming && m.Kind == domain.KindMessage && strings.TrimSpace(m.Body) != "" {
			st.LastIncomingText = true
		}
	}
	return st, nil
}

// AssistantReply sends the assistant's reply to the contact's messages after fromSeq and
// up to seq, through the use case a person uses, while the assistant still attends the
// conversation and nothing answered them meanwhile. ErrNotAttended: a person took it, it was
// resolved, or another reply of the assistant came first; the reply is not sent.
func (s *Service) AssistantReply(ctx context.Context, id uuid.UUID, fromSeq, seq int64, body, clientID string) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil || c.AssistantSeq != fromSeq {
			return domain.ErrNotAttended
		}
		if _, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindMessage, Body: body, ClientMessageID: clientID}); err != nil {
			return err
		}
		_, err = s.d.Repo.AssistantReplied(ctx, id, seq, s.d.Clock.Now())
		return err
	})
}

// AssistantHandoff hands a conversation the assistant attends to the people of the company:
// message, when set, goes to the contact first (a closed reply window skips it), and the
// conversation opens in the queue with the reason. A conversation it no longer attends is
// left as it is.
func (s *Service) AssistantHandoff(ctx context.Context, id uuid.UUID, reason, message, clientID string) error {
	if _, ok := AssistantOf(ctx); !ok {
		return domain.ErrForbidden
	}
	if !domain.ValidAssistantReason(reason) {
		return domain.ErrInvalidMessage
	}
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if c.AssistantSince == nil {
			return nil
		}
		if strings.TrimSpace(message) != "" && reason != domain.AssistantWindowClosed {
			_, _, err := s.Send(ctx, id, SendInput{Kind: domain.KindMessage, Body: message, ClientMessageID: clientID})
			if err != nil && stepProblem(err) == "" {
				return err // a message that cannot go out does not keep the conversation from the people
			}
		}
		c, err = s.endAssistant(ctx, a, c, domain.EventAssistantHandoff, reason)
		if err != nil {
			return err
		}
		return s.trigger(ctx, c.InboxID, nil)
	})
}

// StopAssistant is a person ending the assistant's attention without answering: the
// conversation waits in the queue. ErrNotAttended when the assistant does not attend it.
func (s *Service) StopAssistant(ctx context.Context, id uuid.UUID) (View, error) {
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
		if c.AssistantSince == nil {
			return domain.ErrNotAttended
		}
		if c, err = s.endAssistant(ctx, a, c, domain.EventAssistantStopped, domain.AssistantStoppedByUser); err != nil {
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

// takeFromAssistant gives a conversation the assistant attends to the person who answered,
// when they may own it; otherwise it waits in the queue. In the transaction of ctx.
func (s *Service) takeFromAssistant(ctx context.Context, a Actor, c domain.Conversation) error {
	c, err := s.endAssistant(ctx, a, c, domain.EventAssistantStopped, domain.AssistantAgentReplied)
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
