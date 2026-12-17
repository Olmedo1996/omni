package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Assigner is automatic assignment (spec 0027, module assignments), set late with
// UseAssigner; nil until then and in processes that never change an owner. Both methods
// run in the transaction of ctx.
type Assigner interface {
	// Trigger asks it to look at the waiting conversations of the inbox, when the inbox
	// assigns automatically. freed is a person who just lost an active conversation: their
	// other inboxes are looked at too, because they may have room now.
	Trigger(ctx context.Context, inbox uuid.UUID, freed *uuid.UUID) error
	// KeepsOwner reports whether the owner of a conversation the contact reopened keeps it:
	// always when the inbox does not assign automatically; otherwise only while the owner
	// is still a member, not offline and connected.
	KeepsOwner(ctx context.Context, inbox, owner uuid.UUID) (bool, error)
}

// Load is how many active conversations (open and pending) a person owns in the company,
// and how many of them are of one inbox.
type Load struct{ Total, InInbox int }

// AutoRepository is what automatic assignment reads and changes of conversations, in the
// transaction of the context (spec 0027).
type AutoRepository interface {
	// WaitingIDs is the queue of the inbox in the order it is handed out, without the ones
	// idle since before activeSince.
	WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error)
	// MarkTooOld gives the reason too_old to the waiting ones idle since before
	// activeSince that did not have it, and returns them.
	MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) ([]uuid.UUID, error)
	// LockWaiting locks the conversation if it still waits and nobody else holds it
	// (domain.ErrNotFound otherwise), and returns who last put it back in the queue.
	LockWaiting(ctx context.Context, id uuid.UUID) (domain.Conversation, *uuid.UUID, error)
	Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]Load, error)
	// SetWaitingReason reports whether the reason changed ("" clears it).
	SetWaitingReason(ctx context.Context, id uuid.UUID, reason string) (bool, error)
	WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error)
	// LockActiveOwned locks the active conversations the person owns in the inbox.
	LockActiveOwned(ctx context.Context, inbox, user uuid.UUID) ([]domain.Conversation, error)
	ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]domain.Conversation, error)
}

// UseAssigner connects automatic assignment. Bootstrap calls it once both modules exist.
func (s *Service) UseAssigner(a Assigner) { s.d.Assigner = a }

// trigger tells automatic assignment that the inbox may have work, if it is connected.
func (s *Service) trigger(ctx context.Context, inbox uuid.UUID, freed *uuid.UUID) error {
	if s.d.Assigner == nil {
		return nil
	}
	return s.d.Assigner.Trigger(ctx, inbox, freed)
}

// afterArrival runs after a contact's message created or reopened a conversation: a new or
// ownerless one goes to automatic assignment; a resolved one the contact reopened keeps its
// owner only while the owner can still attend it (spec 0027 §4 "Reabrir").
func (s *Service) afterArrival(ctx context.Context, o *Outcome, actorType string) error {
	c := o.Conversation
	if c.Status != domain.StatusOpen || (!o.Created && !o.Reopened) {
		return nil
	}
	if c.AssigneeID == nil {
		return s.trigger(ctx, c.InboxID, nil)
	}
	if !o.fromResolved || actorType != domain.ActorContact || s.d.Assigner == nil {
		return nil
	}
	keep, err := s.d.Assigner.KeepsOwner(ctx, c.InboxID, *c.AssigneeID)
	if err != nil || keep {
		return err
	}
	c, err = s.returnToQueue(ctx, c, domain.ReturnOwnerUnavailable)
	if err != nil {
		return err
	}
	o.Conversation = c
	return s.trigger(ctx, c.InboxID, nil)
}

// returnToQueue takes the owner away from a locked conversation on behalf of the system and
// leaves the trace in the timeline. It does not announce.
func (s *Service) returnToQueue(ctx context.Context, c domain.Conversation, reason string) (domain.Conversation, error) {
	owner := c.AssigneeID
	now := s.d.Clock.Now()
	c, err := s.d.Repo.SetAssignee(ctx, c.ID, uuid.Nil, now)
	if err != nil {
		return c, err
	}
	return c, s.d.Repo.InsertEvent(ctx, domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventReturnedToQueue, ActorType: domain.ActorSystem,
		TargetID: owner, Reason: reason, CreatedAt: now,
	})
}

// The methods below serve the assignments module (spec 0027) through the root package.
// They run in the transaction of ctx, which carries the company; none checks permissions:
// the callers are the assignment job and use cases that checked them.

// WaitingIDs is the queue of the inbox, in the order it is handed out.
func (s *Service) WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error) {
	return s.d.Auto.WaitingIDs(ctx, inbox, activeSince, limit)
}

// MarkTooOld gives the waiting reason too_old to the waiting conversations of the inbox
// idle since before activeSince, and announces them.
func (s *Service) MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) error {
	ids, err := s.d.Auto.MarkTooOld(ctx, inbox, activeSince)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.announce(ctx, NoticeConversationUpdated, domain.Conversation{ID: id, InboxID: inbox}, nil); err != nil {
			return err
		}
	}
	return nil
}

// Waiting is a conversation of the queue as the assignment job sees it.
type Waiting struct {
	ID, InboxID uuid.UUID
	TeamID      *uuid.UUID
	// ReturnedBy is who last put it back in the queue: they do not get it back.
	ReturnedBy *uuid.UUID
}

// LockWaiting locks the conversation if it still waits without an owner and nobody else
// holds it; found is false otherwise (taken by hand meanwhile, resolved, or locked).
func (s *Service) LockWaiting(ctx context.Context, id uuid.UUID) (w Waiting, found bool, err error) {
	c, by, err := s.d.Auto.LockWaiting(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return Waiting{}, false, nil
	}
	if err != nil {
		return Waiting{}, false, err
	}
	return Waiting{ID: c.ID, InboxID: c.InboxID, TeamID: c.TeamID, ReturnedBy: by}, true, nil
}

// Loads are the active conversations of each person, in the company and in the inbox.
// People without any are absent.
func (s *Service) Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]Load, error) {
	if len(users) == 0 {
		return map[uuid.UUID]Load{}, nil
	}
	return s.d.Auto.Loads(ctx, inbox, users)
}

// AutoAssign gives a conversation locked with LockWaiting to the person, with the event
// auto_assigned (active is how many active conversations they had), and announces it.
func (s *Service) AutoAssign(ctx context.Context, id, user uuid.UUID, active int) error {
	now := s.d.Clock.Now()
	c, err := s.d.Repo.SetAssignee(ctx, id, user, now)
	if err != nil {
		return err
	}
	n := active
	if err := s.d.Repo.InsertEvent(ctx, domain.Event{
		ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAutoAssigned, ActorType: domain.ActorSystem,
		TargetID: &user, ActiveCount: &n, CreatedAt: now,
	}); err != nil {
		return err
	}
	return s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// SetWaitingReason records why a waiting conversation was not handed out ("" clears it),
// and announces it when it changed.
func (s *Service) SetWaitingReason(ctx context.Context, id, inbox uuid.UUID, reason string) error {
	changed, err := s.d.Auto.SetWaitingReason(ctx, id, reason)
	if err != nil || !changed {
		return err
	}
	return s.announce(ctx, NoticeConversationUpdated, domain.Conversation{ID: id, InboxID: inbox}, nil)
}

// WaitingByInbox is how many conversations wait without an owner in each inbox.
func (s *Service) WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error) {
	return s.d.Auto.WaitingByInbox(ctx)
}

// ReturnToQueue puts back in the queue the active conversations the person owns in the
// inbox, because they lost access to it (spec 0027, A7), and asks for them to be handed out.
func (s *Service) ReturnToQueue(ctx context.Context, inbox, user uuid.UUID) error {
	cs, err := s.d.Auto.LockActiveOwned(ctx, inbox, user)
	if err != nil || len(cs) == 0 {
		return err
	}
	for _, c := range cs {
		if c, err = s.returnToQueue(ctx, c, domain.ReturnAccessLost); err != nil {
			return err
		}
		if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
			return err
		}
	}
	return s.trigger(ctx, inbox, nil)
}

// ListWaiting is what waits in the inbox, in the order it is handed out.
func (s *Service) ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]domain.Conversation, error) {
	return s.d.Auto.ListWaiting(ctx, inbox, limit)
}
