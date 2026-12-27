package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ContactRepository is what the web widget needs (spec 0028): the conversation a contact
// sees and its messages without notes. Every method runs in the transaction of ctx.
type ContactRepository interface {
	// LatestForPair returns the newest conversation of the pair, or domain.ErrNotFound.
	LatestForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error)
	// ListForContact returns up to limit messages (never notes) with before > seq > after
	// (before 0 = from the latest), newest first.
	ListForContact(ctx context.Context, conversation uuid.UUID, before, after int64, limit int) ([]domain.Message, error)
	// MarkOutgoingRead moves the outgoing messages up to seq to read and returns the ids and
	// positions it moved.
	MarkOutgoingRead(ctx context.Context, conversation uuid.UUID, upTo int64, now time.Time) ([]domain.Message, error)
	// Spec 0037: merging two contacts. ActiveInboxConflicts are the inboxes where both have
	// an active conversation. MoveContact gives the conversations of from (all of them when
	// ids is nil, else those of ids still on from) to to; MoveContactStartedSince those
	// started since in the inboxes.
	ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]uuid.UUID, error)
	MoveContact(ctx context.Context, from, to uuid.UUID, ids []uuid.UUID, now time.Time) ([]domain.Conversation, error)
	MoveContactStartedSince(ctx context.Context, from, to uuid.UUID, inboxes []uuid.UUID, since, now time.Time) ([]domain.Conversation, error)
}

// LatestForContact returns the newest conversation of the contact in the inbox, in the
// transaction of ctx (the widget validated the visitor; there is no agent).
func (s *Service) LatestForContact(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error) {
	return s.d.Contact.LatestForPair(ctx, inbox, contact)
}

// ContactMessages returns the messages the contact may read of their conversation, newest
// first, in the transaction of ctx. Notes are never returned.
func (s *Service) ContactMessages(ctx context.Context, inbox, contact, conversation uuid.UUID, before, after int64, limit int) (list []domain.Message, more bool, err error) {
	if _, err := s.ownConversation(ctx, inbox, contact, conversation, false); err != nil {
		return nil, false, err
	}
	if limit <= 0 || limit > domain.MaxPageSize {
		limit = 50
	}
	list, err = s.d.Contact.ListForContact(ctx, conversation, before, after, limit+1)
	if err != nil {
		return nil, false, err
	}
	if len(list) > limit {
		list, more = list[:limit], true
	}
	if tenant, ok := ptenancy.TenantID(ctx); ok {
		err = s.withFiles(ctx, tenant, list)
	}
	for i := range list {
		list[i].Reactions = ContactReactions(list[i].Reactions)
	}
	return list, more, err
}

// ContactSees says whether the contact may see the message in the inbox: a message, not a
// note, of one of their conversations there; domain.ErrNotFound otherwise. It runs in the
// transaction of ctx (spec 0029: a visitor opening a file).
func (s *Service) ContactSees(ctx context.Context, inbox, contact, message uuid.UUID) error {
	m, err := s.d.Messages.Get(ctx, message)
	if err != nil {
		return err
	}
	if m.Kind != domain.KindMessage {
		return domain.ErrNotFound
	}
	_, err = s.ownConversation(ctx, inbox, contact, m.ConversationID, false)
	return err
}

// ContactRead marks the outgoing messages up to seq as read by the contact and announces
// the change once (the last message moved). It runs in the transaction of ctx.
func (s *Service) ContactRead(ctx context.Context, inbox, contact, conversation uuid.UUID, seq int64) (int, error) {
	if seq <= 0 {
		return 0, nil
	}
	c, err := s.ownConversation(ctx, inbox, contact, conversation, false)
	if err != nil {
		return 0, err
	}
	moved, err := s.d.Contact.MarkOutgoingRead(ctx, conversation, min(seq, c.LastSeq), s.d.Clock.Now())
	if err != nil || len(moved) == 0 {
		return 0, err
	}
	last := moved[0]
	for _, m := range moved[1:] {
		if m.Seq > last.Seq {
			last = m
		}
	}
	return len(moved), s.announce(ctx, NoticeMessageUpdated, c, &last)
}

// ContactResolve resolves the conversation for its contact ("end conversation" in the
// widget), in the transaction of ctx. version 0 skips the check. Resolving one that is
// already resolved is not an error (false).
func (s *Service) ContactResolve(ctx context.Context, inbox, contact, conversation uuid.UUID, version int32) (domain.Conversation, bool, error) {
	c, err := s.ownConversation(ctx, inbox, contact, conversation, true)
	if err != nil {
		return domain.Conversation{}, false, err
	}
	if c.Status == domain.StatusResolved {
		return c, false, nil
	}
	if version != 0 && c.Version != version {
		return domain.Conversation{}, false, domain.ErrVersionConflict
	}
	if !domain.CanResolve(c.Status) {
		return domain.Conversation{}, false, domain.ErrInvalidTransition
	}
	if c.FlowRunID != nil {
		cid := contact
		stamp := func(e domain.Event) domain.Event { e.ActorType, e.ActorID = domain.ActorContact, &cid; return e }
		if c, err = s.endFlowStamped(ctx, stamp, c, domain.FlowClosed, true); err != nil {
			return domain.Conversation{}, false, err
		}
	}
	now := s.d.Clock.Now()
	owner := c.AssigneeID
	c, err = s.d.Repo.SetStatus(ctx, c.ID, domain.StatusResolved, 0, false, now)
	if err != nil {
		return domain.Conversation{}, false, err
	}
	cid := contact
	if err := s.event(ctx, c.ID, "resolved", domain.ActorContact, &cid, now); err != nil {
		return domain.Conversation{}, false, err
	}
	if owner != nil {
		if err := s.trigger(ctx, c.InboxID, owner); err != nil {
			return domain.Conversation{}, false, err
		}
	}
	return c, true, s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// ownConversation loads (lock: and locks) a conversation and checks it is of the contact
// in the inbox; anything else is domain.ErrNotFound, so a visitor learns nothing.
func (s *Service) ownConversation(ctx context.Context, inbox, contact, id uuid.UUID, lock bool) (domain.Conversation, error) {
	get := s.d.Repo.Get
	if lock {
		get = s.d.Repo.Lock
	}
	c, err := get(ctx, id)
	if err != nil {
		return domain.Conversation{}, err
	}
	if c.InboxID != inbox || c.ContactID != contact {
		return domain.Conversation{}, domain.ErrNotFound
	}
	return c, nil
}
