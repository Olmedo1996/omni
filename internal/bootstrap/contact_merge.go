package bootstrap

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
)

// contactMergeConversations moves conversations when the contacts module merges two
// contacts (spec 0037). contacts does not import conversations; bootstrap joins them.
type contactMergeConversations struct {
	conversations *conversations.Module
	inboxes       *inboxes.Module
}

var _ contacts.MergeConversations = contactMergeConversations{}

func (c contactMergeConversations) ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]contacts.InboxRef, error) {
	ids, err := c.conversations.ActiveInboxConflicts(ctx, a, b)
	if err != nil {
		return nil, err
	}
	out := make([]contacts.InboxRef, 0, len(ids))
	for _, id := range ids {
		ref := contacts.InboxRef{ID: id}
		if inbox, err := c.inboxes.Get(ctx, id); err == nil {
			ref.Name = inbox.Name
		} else if !errors.Is(err, inboxes.ErrNotFound) {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, nil
}

func (c contactMergeConversations) CountForContact(ctx context.Context, id uuid.UUID) (int, error) {
	return c.conversations.CountForContact(ctx, id)
}

func (c contactMergeConversations) MoveAll(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return c.conversations.MoveContactConversations(ctx, from, to, nil)
}

func (c contactMergeConversations) MoveBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := c.conversations.MoveContactConversations(ctx, from, to, ids)
	return err
}

// MoveStartedSince turns the connections of the identities that go back into their inboxes.
func (c contactMergeConversations) MoveStartedSince(ctx context.Context, from, to uuid.UUID, connections []uuid.UUID, since time.Time) error {
	var ids []uuid.UUID
	for _, conn := range connections {
		inbox, err := c.inboxes.ByConnection(ctx, conn)
		switch {
		case err == nil:
			ids = append(ids, inbox.ID)
		case errors.Is(err, inboxes.ErrNotFound):
			// A connection without an inbox has no conversations.
		default:
			return err
		}
	}
	return c.conversations.MoveContactStartedSince(ctx, from, to, ids, since)
}

// contactMergeVisitors moves the web widget's visitor sessions in a merge (spec 0037).
type contactMergeVisitors struct{ webchat *webchat.Module }

var _ contacts.MergeVisitors = contactMergeVisitors{}

func (v contactMergeVisitors) MoveAll(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return v.webchat.MoveContactVisitors(ctx, from, to)
}

func (v contactMergeVisitors) MoveBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error {
	return v.webchat.MoveContactVisitorsBack(ctx, ids, from, to)
}
