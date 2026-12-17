package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// SetChannelFields fills name, email and phone that a contact gave through a channel, such
// as the form of the web widget (spec 0028 §5). An empty value leaves the field as it is. An
// email or phone that another contact holds is skipped: a channel never joins two contacts
// by an unverified value. A blocked, deleted or erased contact is returned untouched. It
// runs in the transaction of ctx and checks no permission: it is for other modules.
func (s *Service) SetChannelFields(ctx context.Context, id uuid.UUID, name, email, phone string) (domain.Contact, error) {
	in, err := domain.NormalizeFields(name, email, phone)
	if err != nil {
		return domain.Contact{}, err
	}
	c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
	if err != nil {
		return domain.Contact{}, err
	}
	if c.IsBlocked() || c.IsDeleted() || c.IsErased() {
		return c, nil
	}
	f := domain.Fields{Name: pick(in.Name, c.Name), Email: pick(in.Email, c.Email), Phone: pick(in.Phone, c.Phone)}
	// Each taken value is dropped and the change tried again: at most email and phone.
	for range 3 {
		res, err := c.Update(f, c.Version, s.d.Clock.Now())
		if err != nil {
			return domain.Contact{}, err
		}
		if !res.Changed {
			return c, nil
		}
		var updated domain.Contact
		err = s.d.Repo.Savepoint(ctx, func(ctx context.Context) error {
			var err error
			updated, err = s.d.Repo.UpdateContact(ctx, ContactChange{
				ID: id, Version: c.Version, Name: f.Name, Email: f.Email, Phone: f.Phone, Now: res.Contact.UpdatedAt,
			})
			return err
		})
		switch {
		case errors.Is(err, domain.ErrDuplicateEmail):
			f.Email = c.Email
			continue
		case errors.Is(err, domain.ErrDuplicatePhone):
			f.Phone = c.Phone
			continue
		case err != nil:
			return domain.Contact{}, err
		}
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: id, Event: res.Event, Now: res.Contact.UpdatedAt,
		}); err != nil {
			return domain.Contact{}, err
		}
		return updated, nil
	}
	return c, nil
}

func pick(given, current *string) *string {
	if given != nil {
		return given
	}
	return current
}

// LinkIdentity gives a contact another identity on a connection, such as the verified user
// of the web widget (spec 0028 §6). If the identity already belongs to a contact, that
// contact is returned instead and nothing changes: the identity decides. The contact
// returned is locked. It runs in the transaction of ctx and checks no permission.
func (s *Service) LinkIdentity(ctx context.Context, contactID, connectionID uuid.UUID, externalID string) (domain.Contact, error) {
	if err := domain.ValidateExternalID(externalID); err != nil {
		return domain.Contact{}, err
	}
	owner := contactID
	ident, err := s.d.Repo.FindIdentity(ctx, connectionID, externalID)
	switch {
	case err == nil:
		owner = ident.ContactID
	case !errors.Is(err, domain.ErrNotFound):
		return domain.Contact{}, err
	default:
		if _, err := s.d.Repo.GetContact(ctx, contactID, LockUpdate); err != nil {
			return domain.Contact{}, err
		}
		_, ok, err := s.d.Repo.InsertIdentity(ctx, NewIdentity{
			ID: s.d.IDs.New(), ContactID: contactID, ConnectionID: connectionID, ExternalID: externalID, Now: s.d.Clock.Now(),
		})
		if err != nil {
			return domain.Contact{}, err
		}
		if !ok {
			ident, err := s.d.Repo.FindIdentity(ctx, connectionID, externalID)
			if err != nil {
				return domain.Contact{}, err
			}
			owner = ident.ContactID
		}
	}
	c, err := s.d.Repo.GetContact(ctx, owner, LockUpdate)
	if err != nil {
		return domain.Contact{}, err
	}
	if c.IsErased() {
		return domain.Contact{}, domain.ErrNotFound
	}
	return c, nil
}
