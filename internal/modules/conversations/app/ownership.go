package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Claim makes the person the owner of an active conversation nobody owns ("Tomar",
// ADR-0030). It is atomic: the conversation row is locked, so of two people who press at the
// same time one wins and the other gets domain.ErrAlreadyClaimed. Only members of the inbox
// can own its conversations.
func (s *Service) Claim(ctx context.Context, id uuid.UUID) (View, error) {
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
		switch {
		case !c.Status.Active():
			return domain.ErrInvalidTransition
		case c.AssigneeID != nil:
			return domain.ErrAlreadyClaimed
		}
		if err := s.requireMember(ctx, c, a.UserID); err != nil {
			return err
		}
		uid := a.UserID
		out, err = s.setOwner(ctx, a, c, uid, domain.EventClaimed, &uid)
		return err
	})
	return out, err
}

// Assign gives an active conversation to another member of its inbox (a transfer when it
// had an owner), or, with assignee uuid.Nil, puts it back in the queue. The owner may hand
// over their own conversation; a supervisor or administrator may always reassign. version
// is the one the caller read (If-Match).
func (s *Service) Assign(ctx context.Context, id, assignee uuid.UUID, version int32) (View, error) {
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
		if version != 0 && c.Version != version {
			return domain.ErrVersionConflict
		}
		if !c.Status.Active() {
			return domain.ErrInvalidTransition
		}
		owner := c.AssigneeID != nil && *c.AssigneeID == a.UserID
		if !a.Manager && !owner {
			return domain.ErrForbidden
		}
		if (c.AssigneeID == nil && assignee == uuid.Nil) || (c.AssigneeID != nil && *c.AssigneeID == assignee) {
			vs, err := s.views(ctx, a, []domain.Conversation{c})
			if err != nil {
				return err
			}
			out = vs[0] // nothing to change
			return nil
		}
		kind := domain.EventUnassigned
		var target *uuid.UUID
		if assignee != uuid.Nil {
			if err := s.requireMember(ctx, c, assignee); err != nil {
				return err
			}
			target = &assignee
			kind = domain.EventAssigned
			if c.AssigneeID != nil {
				kind = domain.EventTransferred
			}
		}
		out, err = s.setOwner(ctx, a, c, assignee, kind, target)
		return err
	})
	return out, err
}

func (s *Service) requireMember(ctx context.Context, c domain.Conversation, user uuid.UUID) error {
	ok, err := s.d.Inboxes.IsMember(ctx, c.InboxID, user)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotAssignable
	}
	return nil
}

// setOwner changes the owner, leaves its trace in the timeline and announces it.
func (s *Service) setOwner(ctx context.Context, a Actor, c domain.Conversation, assignee uuid.UUID, kind string, target *uuid.UUID) (View, error) {
	if assignee != uuid.Nil {
		var err error
		if c, err = s.leaveFlow(ctx, a, c, domain.FlowAssigned); err != nil {
			return View{}, err
		}
	}
	now := s.d.Clock.Now()
	prev := c.AssigneeID
	c, err := s.d.Repo.SetAssignee(ctx, c.ID, assignee, now)
	if err != nil {
		return View{}, err
	}
	// Spec 0027: the previous owner has room now, and an ownerless one waits in the queue.
	if prev != nil || assignee == uuid.Nil {
		if err := s.trigger(ctx, c.InboxID, prev); err != nil {
			return View{}, err
		}
	}
	if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
		ID: s.d.IDs.New(), ConversationID: c.ID, Kind: kind, TargetID: target, CreatedAt: now,
	})); err != nil {
		return View{}, err
	}
	if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
		return View{}, err
	}
	vs, err := s.views(ctx, a, []domain.Conversation{c})
	if err != nil {
		return View{}, err
	}
	return vs[0], nil
}
