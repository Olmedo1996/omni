package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Spec 0037: the contacts module merges two contacts and asks this module to move their
// conversations. Every method runs in the transaction of ctx (the contacts module opened it
// and holds the lock of both contacts) and checks no permission.

// ActiveInboxConflicts are the inboxes where both contacts have an active conversation.
func (s *Service) ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]uuid.UUID, error) {
	return s.d.Contact.ActiveInboxConflicts(ctx, a, b)
}

// CountForContact is how many conversations the contact has.
func (s *Service) CountForContact(ctx context.Context, contact uuid.UUID) (int, error) {
	n, err := s.d.Repo.CountForContact(ctx, contact)
	return int(n), err
}

// MoveContactConversations gives the conversations of from to to (all of them when ids is
// nil) and announces each one, so open screens show the new contact.
func (s *Service) MoveContactConversations(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if ids != nil && len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	moved, err := s.d.Contact.MoveContact(ctx, from, to, ids, s.d.Clock.Now())
	if err != nil {
		return nil, err
	}
	return s.announceMoved(ctx, moved)
}

// MoveContactStartedSince gives to to the conversations of from started at or after since
// in the inboxes.
func (s *Service) MoveContactStartedSince(ctx context.Context, from, to uuid.UUID, inboxes []uuid.UUID, since time.Time) error {
	if len(inboxes) == 0 {
		return nil
	}
	moved, err := s.d.Contact.MoveContactStartedSince(ctx, from, to, inboxes, since, s.d.Clock.Now())
	if err != nil {
		return err
	}
	_, err = s.announceMoved(ctx, moved)
	return err
}

func (s *Service) announceMoved(ctx context.Context, moved []domain.Conversation) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(moved))
	for i, c := range moved {
		ids[i] = c.ID
		if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
			return nil, err
		}
	}
	return ids, nil
}
