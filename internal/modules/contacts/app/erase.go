package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// Erase removes the personal data of a contact for good (spec 0007 §5.9): name, email,
// phone, block, notes and identities go; the id and the history stay. All in one
// transaction, so nothing half-erased can be seen. Erasing an erased contact does nothing.
//
// What this does not cover is the content of messages and attachments (spec 0012) nor
// backups (specs 0034 and 0035): they are obligations of those specs.
func (s *Service) Erase(ctx context.Context, id uuid.UUID, confirm bool) error {
	a, err := s.d.Auth.Authorize(ctx, PermErase)
	if err != nil {
		return err
	}
	if !confirm {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "confirm", Code: domain.CodeRequired}}}
	}
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The lock first: a message being resolved for this contact waits for it and finds
		// the identity gone afterwards (ResolveByIdentity goes round again).
		c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
		if err != nil {
			return err
		}
		now := s.now()
		res, err := c.Erase(a.UserID, now)
		if err != nil {
			return err
		}
		if !res.Changed {
			return nil
		}
		if _, ok, err := s.d.Repo.Erase(ctx, id, a.UserID, now); err != nil {
			return err
		} else if !ok {
			return domain.ErrConflictUnresolved
		}
		if err := s.d.Repo.DeleteNotes(ctx, id); err != nil {
			return err
		}
		if err := s.d.Repo.DeleteMemories(ctx, id); err != nil {
			return err
		}
		if err := s.d.Repo.DeleteIdentities(ctx, id); err != nil {
			return err
		}
		// The undo data of its merges holds its personal data (spec 0037 §5.8).
		// Its pairs hold its phone or email (spec 0065).
		if err := s.d.Repo.DeleteDuplicatesOfContact(ctx, id); err != nil {
			return err
		}
		if err := s.d.Repo.ForgetMergeUndo(ctx, id); err != nil {
			return err
		}
		return s.d.Repo.InsertEvent(ctx, NewEvent{ID: s.d.IDs.New(), ContactID: id, Event: res.Event, ActorID: &a.UserID, Now: now})
	})
	if err == nil {
		s.securityEvent(ctx, SecurityEvent{Action: ActionErase, Result: "ok", TenantID: a.TenantID, Actor: a.UserID, Contact: id})
		s.countAction(ctx, ActionErase)
	}
	return err
}
