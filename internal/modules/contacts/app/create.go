package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// CreateInput is a contact typed by an agent. Empty strings mean none.
type CreateInput struct{ Name, Email, Phone string }

// Create adds a contact by hand (spec 0007 §4). An email or phone that another contact
// has, deleted or not, is a DuplicateError.
func (s *Service) Create(ctx context.Context, in CreateInput) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return ContactView{}, err
	}
	if ok, retry := s.d.Limiter.Allow(ctx, PolicyCreate, a.UserID.String()); !ok {
		return ContactView{}, &domain.RateLimitedError{RetryAfter: retry}
	}
	f, err := domain.NormalizeFields(in.Name, in.Email, in.Phone)
	if err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		now := s.now()
		c, inserted, err := s.d.Repo.InsertContact(ctx, NewContact{
			ID: s.d.IDs.New(), Name: f.Name, Email: f.Email, Phone: f.Phone, CreatedBy: &a.UserID, Now: now,
		})
		if err != nil {
			return err
		}
		if !inserted {
			return s.duplicateOf(ctx, f, domain.Contact{})
		}
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: c.ID, Event: domain.Event{Kind: domain.EventCreated}, ActorID: &a.UserID, Now: now,
		}); err != nil {
			return err
		}
		out, err = s.view(ctx, c)
		return err
	})
	return out, err
}

// duplicateOf finds who holds the email or phone of f (other than self, which may be the
// zero contact) and returns the DuplicateError. It reads without locks: locking the other
// contact while holding our own could deadlock two edits that swap emails.
func (s *Service) duplicateOf(ctx context.Context, f domain.Fields, self domain.Contact) error {
	var found *domain.Contact
	if f.Email != nil {
		if c, err := s.d.Repo.LookupByEmail(ctx, *f.Email); err == nil && c.ID != self.ID {
			found = &c
		} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	if found == nil && f.Phone != nil {
		if c, err := s.d.Repo.LookupByPhone(ctx, *f.Phone); err == nil && c.ID != self.ID {
			found = &c
		} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	if found == nil {
		// The holder vanished between the conflict and the read (it was erased): the
		// caller can simply try again.
		return domain.ErrConflictUnresolved
	}
	if found.IsDeleted() {
		return &domain.DuplicateError{Deleted: true}
	}
	return &domain.DuplicateError{ExistingID: found.ID}
}
