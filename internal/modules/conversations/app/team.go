package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// SetTeam hands an active conversation to a team, or with team uuid.Nil takes it out of its
// team (spec 0019). version is the one the caller read (If-Match).
//
// Who: the owner, any member of the inbox while nobody owns it (sorting the queue), and a
// supervisor or administrator always. When the owner is not a member of the new team the
// conversation goes back to that team's queue in the same transaction, so nobody keeps work
// that is no longer theirs. Taking the team away keeps the owner.
func (s *Service) SetTeam(ctx context.Context, id, team uuid.UUID, version int32) (View, error) {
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
		if err := s.mayHandOver(ctx, a, c); err != nil {
			return err
		}
		if team != uuid.Nil && s.d.Teams == nil {
			return domain.ErrUnknownTeam
		}
		if team != uuid.Nil {
			ok, err := s.d.Teams.Exists(ctx, team)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrUnknownTeam
			}
		}
		if (c.TeamID == nil && team == uuid.Nil) || (c.TeamID != nil && *c.TeamID == team) {
			vs, err := s.views(ctx, a, []domain.Conversation{c})
			if err != nil {
				return err
			}
			out = vs[0] // nothing to change
			return nil
		}
		now := s.d.Clock.Now()
		if c, err = s.d.Repo.SetTeam(ctx, c.ID, team, now); err != nil {
			return err
		}
		var target *uuid.UUID
		if team != uuid.Nil {
			target = &team
		}
		if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
			ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventTeamChanged, TargetID: target, CreatedAt: now,
		})); err != nil {
			return err
		}
		prev := c.AssigneeID
		if team != uuid.Nil && c.AssigneeID != nil {
			member, err := s.d.Teams.IsMember(ctx, team, *c.AssigneeID)
			if err != nil {
				return err
			}
			if !member {
				if c, err = s.d.Repo.SetAssignee(ctx, c.ID, uuid.Nil, now); err != nil {
					return err
				}
				if err := s.d.Repo.InsertEvent(ctx, a.stamp(domain.Event{
					ID: s.d.IDs.New(), ConversationID: c.ID, Kind: domain.EventUnassigned, CreatedAt: now,
				})); err != nil {
					return err
				}
			}
		}
		// Spec 0027: an ownerless one may now go to other people; one that lost its owner
		// frees room for them.
		if c.AssigneeID == nil && c.Status == domain.StatusOpen {
			if err := s.trigger(ctx, c.InboxID, prev); err != nil {
				return err
			}
		}
		if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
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

// mayHandOver applies the rule of spec 0019 §3: the owner, a member of the inbox while the
// conversation has no owner, or a supervisor or administrator.
func (s *Service) mayHandOver(ctx context.Context, a Actor, c domain.Conversation) error {
	switch {
	case a.Manager:
		return nil
	case a.Assistant != nil && c.AssigneeID == nil:
		return nil // the AI assistant hands the conversation it attends to a team (spec 0064)
	case c.AssigneeID != nil && *c.AssigneeID == a.UserID:
		return nil
	case c.AssigneeID == nil:
		ok, err := s.d.Inboxes.IsMember(ctx, c.InboxID, a.UserID)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	return domain.ErrForbidden
}

// myTeams returns the teams of the person, never nil (an empty list matches nothing).
func (s *Service) myTeams(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	if s.d.Teams == nil {
		return []uuid.UUID{}, nil
	}
	ids, err := s.d.Teams.IDsOf(ctx, user)
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}
