package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// NotifyEvent is a change that may notify people (spec 0030): an event of the timeline or a
// stored message. It carries ids, never text.
type NotifyEvent struct {
	// Kind is the timeline kind (created, assigned, transferred, auto_assigned) or "message".
	Kind           string
	ConversationID uuid.UUID
	// EventID is the timeline event or the message.
	EventID   uuid.UUID
	ActorType string
	ActorID   *uuid.UUID
	TargetID  *uuid.UUID
	// A message: its position, whether it is a note and the people it mentions.
	Seq      int64
	Note     bool
	Mentions []uuid.UUID
	At       time.Time
}

// NotifyMessage is the Kind of a NotifyEvent about a message.
const NotifyMessage = "message"

// Notifier is the notifications module (spec 0030), set late with UseNotifier. Its methods
// run in the transaction of ctx.
type Notifier interface {
	// Notify queues the notices of e; they exist only if the transaction commits.
	Notify(ctx context.Context, e NotifyEvent) error
	// Mentionable reports whether the person may be mentioned in a conversation of the inbox
	// (an administrator or a member of it).
	Mentionable(ctx context.Context, inbox, user uuid.UUID) (bool, error)
	// ConversationRead marks the person's notice of the conversation read up to seq.
	ConversationRead(ctx context.Context, conversation, user uuid.UUID, seq int64) error
}

// UseNotifier connects the notifications module.
func (s *Service) UseNotifier(n Notifier) { s.d.Notifier = n }

// notified are the timeline kinds a notifier hears about.
var notified = map[string]bool{
	domain.EventCreated: true, domain.EventAssigned: true, domain.EventTransferred: true, domain.EventAutoAssigned: true,
	// Spec 0078: the assignee hears that an order was paid.
	EventOrderPaid: true,
}

// notifyingRepo tells the notifier about the timeline events worth a notice, in the same
// transaction as the event: every event goes through InsertEvent.
type notifyingRepo struct {
	Repository
	s *Service
}

func (r notifyingRepo) InsertEvent(ctx context.Context, e domain.Event) error {
	if err := r.Repository.InsertEvent(ctx, e); err != nil {
		return err
	}
	if err := r.s.publishEvent(ctx, r.Repository, e); err != nil {
		return err
	}
	if t := triggerOf(e.Kind); t != "" {
		if err := r.s.automate(ctx, AutomationEvent{Kind: t, ConversationID: e.ConversationID, EventID: e.ID, At: e.CreatedAt}); err != nil {
			return err
		}
	}
	// Spec 0064: the AI learns about the contact from a resolved conversation.
	if m := r.s.d.Memories; m != nil && e.Kind == domain.EventResolved {
		if err := m.Resolved(ctx, e.ConversationID, e.ID); err != nil {
			return err
		}
	}
	n := r.s.d.Notifier
	if n == nil || !notified[e.Kind] {
		return nil
	}
	return n.Notify(ctx, NotifyEvent{
		Kind: e.Kind, ConversationID: e.ConversationID, EventID: e.ID, ActorType: e.ActorType, ActorID: e.ActorID,
		TargetID: e.TargetID, At: e.CreatedAt,
	})
}

// notifyingMessages tells the notifier about every stored message, in its transaction.
type notifyingMessages struct {
	MessageRepository
	s *Service
}

func (r notifyingMessages) Insert(ctx context.Context, m domain.Message) (domain.Message, error) {
	out, err := r.MessageRepository.Insert(ctx, m)
	if err != nil {
		return out, err
	}
	if err := r.s.publishMessage(ctx, out); err != nil {
		return out, err
	}
	if out.Kind == domain.KindMessage && (out.SenderType == domain.ActorContact || out.SenderType == domain.ActorUser) {
		if err := r.s.automate(ctx, AutomationEvent{
			Kind: TriggerMessageStored, ConversationID: out.ConversationID, EventID: out.ID, SenderType: out.SenderType, At: out.CreatedAt,
		}); err != nil {
			return out, err
		}
	}
	if out.SenderType == domain.ActorContact && out.Kind == domain.KindMessage && out.ContentType != domain.ContentComment {
		// A public comment is answered by people alone (spec 0061 §5): no rule, tone,
		// consent word or assistant acts on it.
		mid := out.ID
		if err := r.s.automate(ctx, AutomationEvent{
			Kind: TriggerMessageReceived, ConversationID: out.ConversationID, EventID: out.ID, MessageID: &mid, At: out.CreatedAt,
		}); err != nil {
			return out, err
		}
		// Spec 0058: the AI reads the tone of what the contact writes.
		if t := r.s.d.Tone; t != nil {
			if err := t.QueueTone(ctx, out.ConversationID, out.Seq); err != nil {
				return out, err
			}
		}
		// Spec 0059: an opt-out or opt-in word changes the contact's marketing consent.
		if l := r.s.d.Consent; l != nil && out.SenderID != nil {
			if err := l.Heard(ctx, out.ConversationID, *out.SenderID, out.ID, out.Body); err != nil {
				return out, err
			}
		}
		// Spec 0048: the assistant answers what the contact writes while it attends.
		if a := r.s.d.Assistant; a != nil {
			c, err := r.s.d.Repo.Get(ctx, out.ConversationID)
			if err != nil {
				return out, err
			}
			if c.AssistantSince != nil {
				if err := a.Queue(ctx, c.ID, out.Seq); err != nil {
					return out, err
				}
			}
		}
		// Spec 0063: the flow reads what the contact writes while it attends.
		if f := r.s.d.Flows; f != nil {
			c, err := r.s.d.Repo.Get(ctx, out.ConversationID)
			if err != nil {
				return out, err
			}
			if c.FlowRunID != nil {
				if err := f.Heard(ctx, *c.FlowRunID, out.Seq); err != nil {
					return out, err
				}
			}
		}
	}
	n := r.s.d.Notifier
	if n == nil || out.SenderType == domain.ActorSystem || out.SenderType == domain.ActorAutomation || out.SenderType == domain.ActorAssistant {
		return out, nil
	}
	return out, n.Notify(ctx, NotifyEvent{
		Kind: NotifyMessage, ConversationID: out.ConversationID, EventID: out.ID, ActorType: out.SenderType,
		ActorID: out.SenderID, Seq: out.Seq, Note: out.Kind == domain.KindNote, Mentions: out.MentionIDs, At: out.CreatedAt,
	})
}

// checkMentions verifies, in the transaction of ctx, that every person a note mentions may
// see the conversation (spec 0030 §5.12).
func (s *Service) checkMentions(ctx context.Context, c domain.Conversation, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	if s.d.Notifier == nil {
		return domain.ErrInvalidMention
	}
	for _, u := range ids {
		ok, err := s.d.Notifier.Mentionable(ctx, c.InboxID, u)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrInvalidMention
		}
	}
	return nil
}

// ByIDs returns the conversations of ids that exist, in the transaction of ctx, without
// checking any permission: the notifications module filters by what the person sees.
func (s *Service) ByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Conversation, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return s.d.Repo.ByIDs(ctx, ids)
}
