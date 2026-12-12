package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// UpdateInput is a change of name, email and phone. A nil field stays as it is; an empty
// string clears it.
type UpdateInput struct{ Name, Email, Phone *string }

func orCurrent(patch, current *string) string {
	if patch != nil {
		return *patch
	}
	if current != nil {
		return *current
	}
	return ""
}

// Update changes a contact if version is the one the caller read (ADR-0022). Changing
// nothing keeps the version and writes no history. An email or phone that another
// contact holds is a DuplicateError.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int, in UpdateInput) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		// The lock first: two edits of the same contact take turns, so the version check
		// below is exact.
		c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		f, err := domain.NormalizeFields(orCurrent(in.Name, c.Name), orCurrent(in.Email, c.Email), orCurrent(in.Phone, c.Phone))
		if err != nil {
			return err
		}
		res, err := c.Update(f, version, s.now())
		if err != nil {
			return err
		}
		if !res.Changed {
			out, err = s.view(ctx, c)
			return err
		}
		// A taken email or phone aborts the statement: the savepoint keeps the
		// transaction usable to read who holds it.
		var updated domain.Contact
		err = s.d.Repo.Savepoint(ctx, func(ctx context.Context) error {
			var err error
			updated, err = s.d.Repo.UpdateContact(ctx, ContactChange{
				ID: id, Version: version, Name: f.Name, Email: f.Email, Phone: f.Phone, Now: res.Contact.UpdatedAt,
			})
			return err
		})
		if errors.Is(err, domain.ErrDuplicateEmail) || errors.Is(err, domain.ErrDuplicatePhone) {
			return s.duplicateOf(ctx, f, c)
		}
		if err != nil {
			return err
		}
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: id, Event: res.Event, ActorID: &a.UserID, Now: res.Contact.UpdatedAt,
		}); err != nil {
			return err
		}
		out, err = s.view(ctx, updated)
		return err
	})
	return out, err
}
