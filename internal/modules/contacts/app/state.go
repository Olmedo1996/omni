package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// transition is what block, unblock, delete and restore share: lock the contact, apply the
// pure transition of the domain, and write the change and its history entry only if
// something changed (every one of them is idempotent: the second call writes nothing).
func (s *Service) transition(ctx context.Context, perm Perm, id uuid.UUID, action string,
	apply func(c domain.Contact, a Actor, now time.Time) (domain.Result, error)) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, perm)
	if err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The lock first: two requests for the same contact take turns, so exactly one of
		// them sees "not yet done" and writes the single history entry.
		c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		now := s.now()
		res, err := apply(c, a, now)
		if err != nil {
			return err
		}
		if !res.Changed {
			out, err = s.view(ctx, c)
			return err
		}
		stored, err := s.persist(ctx, a, res, now)
		if err != nil {
			return err
		}
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: id, Event: res.Event, ActorID: &a.UserID, Now: now,
		}); err != nil {
			return err
		}
		out, err = s.view(ctx, stored)
		return err
	})
	if err == nil {
		s.securityEvent(ctx, SecurityEvent{Action: action, Result: "ok", TenantID: a.TenantID, Actor: a.UserID, Contact: id})
		s.countAction(ctx, action)
	}
	return out, err
}

// persist writes the state the transition decided. The conditional updates cannot miss
// the row: it is locked and the domain looked at the same state.
func (s *Service) persist(ctx context.Context, a Actor, res domain.Result, now time.Time) (domain.Contact, error) {
	c := res.Contact
	var (
		stored domain.Contact
		ok     bool
		err    error
	)
	switch res.Event.Kind {
	case domain.EventBlocked:
		stored, ok, err = s.d.Repo.Block(ctx, c.ID, a.UserID, c.BlockReason, now)
	case domain.EventUnblocked:
		stored, ok, err = s.d.Repo.Unblock(ctx, c.ID, now)
	case domain.EventDeleted:
		stored, ok, err = s.d.Repo.SoftDelete(ctx, c.ID, a.UserID, now)
	case domain.EventRestored:
		stored, ok, err = s.d.Repo.Restore(ctx, c.ID, now)
	default:
		return domain.Contact{}, errors.New("contacts: unexpected transition " + string(res.Event.Kind))
	}
	if err != nil {
		return domain.Contact{}, err
	}
	if !ok {
		return domain.Contact{}, domain.ErrConflictUnresolved
	}
	return stored, nil
}

// Block stops a contact's messages from being processed (spec 0007 §5.8).
func (s *Service) Block(ctx context.Context, id uuid.UUID, reason string) (ContactView, error) {
	v, err := s.transition(ctx, PermBlock, id, ActionBlock, func(c domain.Contact, a Actor, now time.Time) (domain.Result, error) {
		return c.Block(reason, a.UserID, now)
	})
	if errors.Is(err, domain.ErrContactErased) {
		// An erased contact has nobody to block: a request error, not a state conflict.
		return v, httpx.NewError(422, "contact_erased", "The personal data of this contact was removed; there is nobody to block.")
	}
	return v, err
}

// Unblock lets a contact's messages in again.
func (s *Service) Unblock(ctx context.Context, id uuid.UUID) (ContactView, error) {
	return s.transition(ctx, PermBlock, id, ActionUnblock, func(c domain.Contact, _ Actor, now time.Time) (domain.Result, error) {
		return c.Unblock(now)
	})
}

// Delete soft deletes a contact: the data stays and so does its hold on the email and phone.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := s.transition(ctx, PermDelete, id, ActionDelete, func(c domain.Contact, a Actor, now time.Time) (domain.Result, error) {
		return c.Delete(a.UserID, now)
	})
	return err
}

// Restore undoes a delete. An erased contact cannot come back.
func (s *Service) Restore(ctx context.Context, id uuid.UUID) (ContactView, error) {
	return s.transition(ctx, PermDelete, id, ActionRestore, func(c domain.Contact, _ Actor, now time.Time) (domain.Result, error) {
		return c.Restore(now)
	})
}
