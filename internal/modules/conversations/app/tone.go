package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Spec 0058: the customer's tone, read by the AI, and the priority it may raise.

// ToneReader reads the customer's tone (module ai), set late with UseTone.
type ToneReader interface {
	// QueueTone enqueues the reading after the contact's message seq, which exists only if
	// ctx commits; it does nothing when the company does not read tones.
	QueueTone(ctx context.Context, conversation uuid.UUID, seq int64) error
}

// UseTone connects the tone reader.
func (s *Service) UseTone(t ToneReader) { s.d.Tone = t }

// ToneState is what a reading needs: the contact's newest message and the last one read.
type ToneState struct {
	LastIncomingSeq, ToneSeq int64
}

// ToneState reads a conversation for the tone job, in the transaction of ctx; a conversation
// that is gone reads as nothing to read.
func (s *Service) ToneState(ctx context.Context, id uuid.UUID) (ToneState, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return ToneState{}, nil
	}
	if err != nil {
		return ToneState{}, err
	}
	return ToneState{LastIncomingSeq: c.LastIncomingSeq, ToneSeq: c.ToneSeq}, nil
}

// TriggerToneChanged is the event rules hear when a reading changes the customer's tone or
// its urgency (spec 0075).
const TriggerToneChanged = "tone_changed"

// ToneInput is one reading of the tone.
type ToneInput struct {
	Tone   string // positive, neutral or negative
	Urgent bool
	Reason string
}

// SetTone keeps a reading of the contact's messages up to seq, in the transaction of ctx, and
// with raise lifts the priority the tone asks for (spec 0058 §5.6). An older reading changes
// nothing; a person who changed the priority meanwhile keeps theirs.
func (s *Service) SetTone(ctx context.Context, id uuid.UUID, in ToneInput, seq int64, raise bool) error {
	now := s.d.Clock.Now()
	c, err := s.d.Repo.Lock(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	before := c
	c, ok, err := s.d.Repo.SetTone(ctx, id, in.Tone, in.Urgent, in.Reason, seq, now)
	if err != nil || !ok {
		return err
	}
	if raise && c.Status != domain.StatusResolved {
		if to := domain.ToneRaise(c, in.Tone, in.Urgent); to != "" {
			raised, ok, err := s.d.Repo.RaiseTonePriority(ctx, id, c.Priority, to, c.Version, now)
			if err != nil {
				return err
			}
			if ok {
				if err := s.d.Repo.InsertEvent(ctx, domain.Event{
					ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventTonePriorityRaised, ActorType: domain.ActorSystem,
					Fields: []string{string(c.Priority), string(to)}, CreatedAt: now,
				}); err != nil {
					return err
				}
				c = raised
			}
		}
	}
	// Rules hear a reading that changed the tone or its urgency (spec 0075), in an open
	// conversation; a new reason alone changes nothing they test.
	if (before.Tone != c.Tone || before.ToneUrgent != c.ToneUrgent) && c.Status != domain.StatusResolved {
		if err := s.automate(ctx, AutomationEvent{Kind: TriggerToneChanged, ConversationID: id, EventID: s.d.IDs.New(), At: now}); err != nil {
			return err
		}
	}
	if before.Tone == c.Tone && before.ToneUrgent == c.ToneUrgent && before.ToneReason == c.ToneReason && before.Priority == c.Priority {
		return nil
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// MemoryListener is the AI's memory of contacts (spec 0064, module ai), set late with
// UseMemories. Resolved runs in the transaction of ctx and queues what it does, which exists
// only if it commits.
type MemoryListener interface {
	Resolved(ctx context.Context, conversation, event uuid.UUID) error
}

// UseMemories connects the AI's memory of contacts.
func (s *Service) UseMemories(m MemoryListener) { s.d.Memories = m }

// AssistantAttended reports whether the AI assistant attended the conversation since it was
// last created or reopened, in the transaction of ctx (spec 0064).
func (s *Service) AssistantAttended(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.d.Repo.AssistantAttended(ctx, id)
}

// InboxAndContact are the inbox and the contact of a conversation, in the transaction of ctx
// (spec 0064: the identity of the channel for the AI's external actions).
func (s *Service) InboxAndContact(ctx context.Context, id uuid.UUID) (inbox, contact uuid.UUID, err error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return c.InboxID, c.ContactID, nil
}

// ContactOf is the contact of a conversation, in the transaction of ctx (spec 0064).
func (s *Service) ContactOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	return c.ContactID, nil
}
