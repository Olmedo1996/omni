package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0059: whether a contact accepts marketing messages, and who changed it.

// The consent values and where a change came from.
const (
	ConsentUnknown = "unknown"
	ConsentGranted = "granted"
	ConsentRevoked = "revoked"

	ConsentFromAgent   = "agent"
	ConsentFromKeyword = "keyword"
	ConsentFromLink    = "email_link"

	// MaxConsentNote is the length of the note of a change by a person.
	MaxConsentNote = 280
)

// ConsentEvent is one change of a contact's consent.
type ConsentEvent struct {
	ID        uuid.UUID
	Status    string
	Source    string
	ActorID   *uuid.UUID
	ActorName string
	Note      *string
	CreatedAt time.Time
}

// NewConsentEvent is a change to record.
type NewConsentEvent struct {
	ID, ContactID uuid.UUID
	Status        string
	Source        string
	ActorID       *uuid.UUID
	Note          *string
	Now           time.Time
}

// SetConsent is a person's change of a contact's consent. Setting the consent it already has
// changes nothing and records nothing.
func (s *Service) SetConsent(ctx context.Context, id uuid.UUID, status, note string) (ContactView, error) {
	if status != ConsentGranted && status != ConsentRevoked {
		return ContactView{}, httpx.NewError(422, "invalid_consent", "The consent is granted or revoked.")
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxConsentNote {
		return ContactView{}, httpx.NewError(422, "validation_failed", "The note is too long.")
	}
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return ContactView{}, err
	}
	var out ContactView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		if c.IsDeleted() {
			return domain.ErrNotFound
		}
		var n *string
		if note != "" {
			n = &note
		}
		stored, err := s.changeConsent(ctx, c, status, ConsentFromAgent, &a.UserID, n)
		if err != nil {
			return err
		}
		out, err = s.view(ctx, stored)
		return err
	})
	return out, err
}

// changeConsent writes a change and its history entry, in the transaction of ctx; a contact
// that already has status is returned as it is.
func (s *Service) changeConsent(ctx context.Context, c domain.Contact, status, source string, actor *uuid.UUID, note *string) (domain.Contact, error) {
	if c.MarketingConsent == status {
		return c, nil
	}
	now := s.now()
	stored, ok, err := s.d.Repo.SetConsent(ctx, c.ID, status, now)
	if err != nil {
		return domain.Contact{}, err
	}
	if !ok {
		return c, nil
	}
	if err := s.d.Repo.InsertConsentEvent(ctx, NewConsentEvent{
		ID: s.d.IDs.New(), ContactID: c.ID, Status: status, Source: source, ActorID: actor, Note: note, Now: now,
	}); err != nil {
		return domain.Contact{}, err
	}
	consentChanges.Add(ctx, 1)
	return stored, nil
}

// ConsentEvents lists the last changes of a contact's consent, newest first.
func (s *Service) ConsentEvents(ctx context.Context, id uuid.UUID) ([]ConsentEvent, error) {
	a, err := s.d.Auth.Authorize(ctx, PermRead)
	if err != nil {
		return nil, err
	}
	var out []ConsentEvent
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		c, err := s.d.Repo.GetContact(ctx, id, LockNone)
		if err != nil {
			return err
		}
		if err := visible(a, c); err != nil {
			return err
		}
		if out, err = s.d.Repo.ListConsentEvents(ctx, id); err != nil {
			return err
		}
		var ids []uuid.UUID
		for _, e := range out {
			if e.ActorID != nil {
				ids = append(ids, *e.ActorID)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		users, err := s.d.Users.UsersByIDsTx(ctx, ids)
		if err != nil {
			return err
		}
		for i, e := range out {
			if e.ActorID != nil {
				out[i].ActorName = users[*e.ActorID].DisplayName
			}
		}
		return nil
	})
	return out, err
}

// SystemConsent changes a contact's consent without a person, in the transaction of ctx: a
// keyword the contact wrote or the unsubscribe link of an email (spec 0059 §4). It reports
// whether something changed. A contact that is gone changes nothing.
func (s *Service) SystemConsent(ctx context.Context, id uuid.UUID, status, source string) (bool, error) {
	if _, ok := ptenancy.TenantID(ctx); !ok {
		return false, ptenancy.ErrNoTenant
	}
	c, err := s.d.Repo.GetContact(ctx, id, LockUpdate)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if c.IsDeleted() || c.MarketingConsent == status {
		return false, nil
	}
	_, err = s.changeConsent(ctx, c, status, source, nil, nil)
	return err == nil, err
}
