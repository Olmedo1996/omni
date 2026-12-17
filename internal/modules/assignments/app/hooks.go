package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// The methods below are what the other modules call (conversations, inboxes and the
// realtime gateway). They run in the transaction of ctx and check no permission.

// Trigger enqueues the job of the inbox when it assigns automatically and, when freed is
// set, the jobs of the other inboxes where that person receives: they may have room now.
func (s *Service) Trigger(ctx context.Context, inbox uuid.UUID, freed *uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	in, err := s.d.Inboxes.Get(ctx, inbox)
	switch {
	case errors.Is(err, domain.ErrNotFound):
	case err != nil:
		return err
	case in.AutoAssign && !in.Archived:
		if err := s.d.Enqueuer.AssignInbox(ctx, tenant, inbox); err != nil {
			return err
		}
	}
	if freed == nil {
		return nil
	}
	return s.enqueueInboxesOf(ctx, tenant, *freed, inbox)
}

func (s *Service) enqueueInboxesOf(ctx context.Context, tenant, user uuid.UUID, skip uuid.UUID) error {
	ids, err := s.d.Inboxes.AutoAssignInboxesOf(ctx, user)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == skip {
			continue
		}
		if err := s.d.Enqueuer.AssignInbox(ctx, tenant, id); err != nil {
			return err
		}
	}
	return nil
}

// KeepsOwner reports whether the owner of a conversation the contact reopened keeps it
// (spec 0027 §4 "Reabrir"): always when the inbox does not assign automatically; otherwise
// while they are a member, not offline and connected.
func (s *Service) KeepsOwner(ctx context.Context, inbox, owner uuid.UUID) (bool, error) {
	in, err := s.d.Inboxes.Get(ctx, inbox)
	if err != nil {
		return true, err
	}
	if !in.AutoAssign || in.Archived {
		return true, nil
	}
	member, err := s.d.Inboxes.IsMember(ctx, inbox, owner)
	if err != nil || !member {
		return false, err
	}
	a, err := s.d.Repo.Get(ctx, owner)
	if err != nil {
		return true, err
	}
	return a.KeepsReopened(s.d.Clock.Now()), nil
}

// Seen records that the people have the app open now (the realtime gateway calls it every
// HeartbeatEvery and when a socket opens) and drains the queues of the inboxes of the
// ones that just came online.
func (s *Service) Seen(ctx context.Context, users []uuid.UUID) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if len(users) == 0 {
		return nil
	}
	now := s.d.Clock.Now()
	if err := s.d.Repo.Ensure(ctx, users, now); err != nil {
		return err
	}
	came, err := s.d.Repo.Heartbeat(ctx, users, now, now.Add(-domain.PresenceWindow))
	if err != nil {
		return err
	}
	for _, u := range came {
		if err := s.enqueueInboxesOf(ctx, tenant, u, uuid.Nil); err != nil {
			return err
		}
	}
	return nil
}

// AutoAssignEnabled is called by inboxes when an inbox starts assigning automatically, or
// can hand out more (a higher limit, a member who receives again).
func (s *Service) AutoAssignEnabled(ctx context.Context, inbox uuid.UUID) error {
	return s.Trigger(ctx, inbox, nil)
}

// MemberRemoved is called by inboxes when a person leaves an inbox: their active
// conversations of it go back to the queue (spec 0027, A7).
func (s *Service) MemberRemoved(ctx context.Context, inbox, user uuid.UUID) error {
	return s.d.Conversations.ReturnToQueue(ctx, inbox, user)
}

// Receiving returns which of the people are online and connected now, in the transaction of
// ctx (spec 0028: the web widget shows "online" and a few of their names). It says nothing
// about who is busy or away.
func (s *Service) Receiving(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error) {
	if len(users) == 0 {
		return nil, nil
	}
	rows, err := s.d.Repo.List(ctx, users)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	var out []uuid.UUID
	for _, a := range rows {
		if a.Receives(now) {
			out = append(out, a.UserID)
		}
	}
	return out, nil
}
