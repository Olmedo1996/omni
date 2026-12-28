package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// ChannelFields are the name, email and phone a contact gave through a channel, with where
// they came from (spec 0065): Source names the pair a skipped value leaves, and ProvedBy,
// when set, marks the email and phone as proved by that channel (the site's signed claims).
type ChannelFields struct {
	Name, Email, Phone string
	Source             domain.DuplicateSource
	ProvedBy           string
}

// SetChannelFields fills name, email and phone that a contact gave through a channel, such
// as the form of the web widget (spec 0028 §5), from the channel source.
func (s *Service) SetChannelFields(ctx context.Context, id uuid.UUID, name, email, phone string) (domain.Contact, error) {
	return s.SetChannelFieldsFrom(ctx, id, ChannelFields{Name: name, Email: email, Phone: phone, Source: domain.SourceChannel})
}

// SetChannelFieldsFrom fills the fields a contact gave through a channel. An empty value
// leaves the field as it is. An email or phone that another contact holds is skipped (a
// channel never joins two contacts by itself) and the two become a possible duplicate
// (spec 0065). A blocked, deleted or erased contact is returned untouched. It runs in the
// transaction of ctx and checks no permission: it is for other modules.
func (s *Service) SetChannelFieldsFrom(ctx context.Context, id uuid.UUID, cf ChannelFields) (domain.Contact, error) {
	name, email, phone := cf.Name, cf.Email, cf.Phone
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
			return s.afterChannelFields(ctx, c, in, cf)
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
			if err := s.noteHolder(ctx, c, domain.DuplicateByEmail, *in.Email, cf.Source, cf.ProvedBy); err != nil {
				return domain.Contact{}, err
			}
			continue
		case errors.Is(err, domain.ErrDuplicatePhone):
			f.Phone = c.Phone
			if err := s.noteHolder(ctx, c, domain.DuplicateByPhone, *in.Phone, cf.Source, cf.ProvedBy); err != nil {
				return domain.Contact{}, err
			}
			continue
		case err != nil:
			return domain.Contact{}, err
		}
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: id, Event: res.Event, Now: res.Contact.UpdatedAt,
		}); err != nil {
			return domain.Contact{}, err
		}
		return s.afterChannelFields(ctx, updated, in, cf)
	}
	return c, nil
}

// afterChannelFields marks as proved the values a trusted channel gave that the contact now
// holds, and notes the pairs a proved value forms with whoever else holds it.
func (s *Service) afterChannelFields(ctx context.Context, c domain.Contact, in domain.Fields, cf ChannelFields) (domain.Contact, error) {
	if cf.ProvedBy == "" {
		return c, nil
	}
	marked := false
	if in.Phone != nil && c.Phone != nil {
		if err := s.d.Repo.SetProvedPhone(ctx, c.ID, *in.Phone, cf.ProvedBy); err != nil {
			return domain.Contact{}, err
		}
		marked = true
	}
	if in.Email != nil && c.Email != nil && *in.Email == *c.Email {
		if err := s.d.Repo.SetProvedEmail(ctx, c.ID, *in.Email, cf.ProvedBy); err != nil {
			return domain.Contact{}, err
		}
		marked = true
	}
	if !marked {
		return c, nil
	}
	return s.d.Repo.GetContact(ctx, c.ID, LockNone)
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
