package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Outcome says what FindOrCreate did.
type Outcome struct {
	Conversation domain.Conversation
	Created      bool // a new conversation (also a new number)
	Reopened     bool // a resolved one came back, or a pending/snoozed one went back to open
	fromResolved bool // Reopened from resolved, not from pending or snoozed
}

// FindOrCreate returns the conversation a contact's message of an inbox belongs to
// (ADR-0029): the active one, else the last resolved one if it was resolved within the
// inbox's reopen window (it is reopened), else a new one. It runs in the transaction of
// ctx and is safe to call concurrently for the same pair: PostgreSQL decides (a lock per
// pair, and the unique index of active conversations as the safety net). The actor is who
// caused it (the contact for an incoming message, a person for an outgoing one).
func (s *Service) FindOrCreate(ctx context.Context, inbox, contact uuid.UUID, actorType string, actorID *uuid.UUID) (Outcome, error) {
	o, err := s.findOrCreate(ctx, inbox, contact, actorType, actorID)
	if err != nil {
		return o, err
	}
	if err := s.afterArrival(ctx, &o, actorType); err != nil {
		return o, err
	}
	switch {
	case o.Created:
		err = s.announce(ctx, NoticeConversationCreated, o.Conversation, nil)
	case o.Reopened:
		err = s.announce(ctx, NoticeConversationUpdated, o.Conversation, nil)
	}
	return o, err
}

func (s *Service) findOrCreate(ctx context.Context, inbox, contact uuid.UUID, actorType string, actorID *uuid.UUID) (Outcome, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return Outcome{}, ptenancy.ErrNoTenant
	}
	now := s.d.Clock.Now()
	if err := s.d.Repo.LockPair(ctx, inbox, contact); err != nil {
		return Outcome{}, err
	}
	// 1. The active one gets the message.
	c, err := s.d.Repo.ActiveForPair(ctx, inbox, contact)
	switch {
	case err == nil:
		// The assistant (spec 0048) or a flow (spec 0063) attends it: it stays pending, and
		// they answer.
		if c.Status == domain.StatusOpen || c.AssistantSince != nil || c.FlowRunID != nil {
			if err := s.d.Repo.Touch(ctx, c.ID, now); err != nil {
				return Outcome{}, err
			}
			c.LastActivityAt = now
			return Outcome{Conversation: c}, nil
		}
		// Pending or snoozed: an answer puts it back in front of the agents.
		c, err = s.d.Repo.SetStatus(ctx, c.ID, domain.StatusOpen, 0, true, now)
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Conversation: c, Reopened: true}, s.event(ctx, c.ID, domain.EventReopened, actorType, actorID, now)
	case !errors.Is(err, domain.ErrNotFound):
		return Outcome{}, err
	}
	// 2. A recently resolved one comes back.
	days, err := s.d.Inboxes.ReopenWindowDays(ctx, inbox)
	if err != nil {
		return Outcome{}, err
	}
	if days > 0 {
		last, err := s.d.Repo.LastResolvedForPair(ctx, inbox, contact)
		switch {
		case err == nil && last.ResolvedAt != nil && now.Sub(*last.ResolvedAt) < time.Duration(days)*24*time.Hour:
			c, err = s.d.Repo.SetStatus(ctx, last.ID, domain.StatusOpen, 0, true, now)
			if err != nil {
				return Outcome{}, err
			}
			return Outcome{Conversation: c, Reopened: true, fromResolved: true}, s.event(ctx, c.ID, domain.EventReopened, actorType, actorID, now)
		case err != nil && !errors.Is(err, domain.ErrNotFound):
			return Outcome{}, err
		}
	}
	// 3. A new one.
	number, err := s.d.Repo.NextNumber(ctx)
	if err != nil {
		return Outcome{}, err
	}
	c, err = s.d.Repo.Insert(ctx, domain.Conversation{
		ID: s.d.IDs.New(), TenantID: tenant, Number: number, InboxID: inbox, ContactID: contact,
		Status: domain.StatusOpen, LastActivityAt: now, CreatedAt: now, UpdatedAt: now, Version: 1,
	})
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Conversation: c, Created: true}, s.event(ctx, c.ID, domain.EventCreated, actorType, actorID, now)
}

func (s *Service) event(ctx context.Context, conversation uuid.UUID, kind, actorType string, actorID *uuid.UUID, now time.Time) error {
	return s.d.Repo.InsertEvent(ctx, domain.Event{
		ID: s.d.IDs.New(), ConversationID: conversation, Kind: kind, ActorType: actorType, ActorID: actorID, CreatedAt: now,
	})
}
