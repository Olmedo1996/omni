package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

// ResolveInput is a sender seen by message ingestion. The company comes from ctx, never
// from here. The adapter of the channel has already normalised ExternalID.
type ResolveInput struct {
	ConnectionID uuid.UUID
	// ExternalID is the id of the sender in the provider (a phone, a chat id), 1-255 characters.
	ExternalID string
	// MatchPhone and MatchEmail are hints to find a contact that was created by hand: a
	// WhatsApp message brings a phone, an email message an email. Invalid ones are ignored.
	MatchPhone, MatchEmail string
	// PhoneProved says the channel proves MatchPhone (WhatsApp: the number is the identity,
	// spec 0065 §4.2). Only then is it marked proved on the contact.
	PhoneProved bool
	// ProfileName is the name the provider shows; it fills the name only if there is none.
	ProfileName string
	// InboundAt is when the contact wrote, as the provider says (zero: not a message). It
	// moves the identity's last_inbound_at forward, which opens the reply window.
	InboundAt time.Time
}

// ResolveResult is the contact of a sender. Blocked means the message must be discarded:
// the contact is returned untouched (a deleted one stays deleted).
type ResolveResult struct {
	Contact  domain.Contact
	Created  bool
	Restored bool
	Blocked  bool
}

// Internal outcomes of the savepoint that creates a contact.
var (
	errNoContactRow = errors.New("contacts: contact insert lost to another transaction")
	errLostIdentity = errors.New("contacts: identity insert lost to another transaction")
)

// ResolveByIdentity returns the contact of a sender, creating it when it is new
// (spec 0007 §5.4, plan §6.1). It runs in the transaction of ctx, so ingestion decides when
// it commits; without one it fails with tx.ErrNoTx. It makes no network call. Safe to
// call concurrently for the same sender: PostgreSQL decides who creates the contact.
func (s *Service) ResolveByIdentity(ctx context.Context, in ResolveInput) (ResolveResult, error) {
	if err := domain.ValidateExternalID(in.ExternalID); err != nil {
		return ResolveResult{}, err
	}
	h := hints{name: profileName(in.ProfileName)}
	if p, err := domain.NormalizePhone(in.MatchPhone); err == nil {
		h.phone = p
		h.phoneProved = in.PhoneProved && p != ""
	}
	if e, err := domain.NormalizeEmail(in.MatchEmail); err == nil {
		h.email = e
	}
	// A second pass happens when the contact found was erased while we waited for its
	// lock (its identity is gone by then) or a concurrent insert could not be read yet.
	for range 2 {
		res, retry, err := s.resolveOnce(ctx, in, h)
		if err == nil && !retry && !in.InboundAt.IsZero() {
			err = s.d.Repo.TouchInbound(ctx, in.ConnectionID, in.ExternalID, in.InboundAt)
		}
		if err != nil || !retry {
			return res, err
		}
	}
	return ResolveResult{}, domain.ErrConflictUnresolved
}

type hints struct {
	phone, email, name string
	phoneProved        bool
}

func profileName(raw string) string {
	n, _ := domain.CleanProfileName(raw)
	return n
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *Service) resolveOnce(ctx context.Context, in ResolveInput, h hints) (res ResolveResult, retry bool, err error) {
	// 1. The identity is known: lock its contact.
	ident, err := s.d.Repo.FindIdentity(ctx, in.ConnectionID, in.ExternalID)
	switch {
	case err == nil:
		return s.useIdentity(ctx, ident, h, ResultFound)
	case !errors.Is(err, domain.ErrNotFound):
		return res, false, err
	}

	// 2. A contact created by hand with that phone or email (the phone first).
	if c, ok, err := s.findByHints(ctx, h); err != nil {
		return res, false, err
	} else if ok {
		return s.attach(ctx, in, c, h)
	}

	// 3. A new contact and its identity, undone together if either loses a race. The
	// savepoint (not a DELETE: the application role cannot delete history) is what makes
	// losing cheap and safe.
	var created domain.Contact
	err = s.d.Repo.Savepoint(ctx, func(ctx context.Context) error {
		c, ok, err := s.d.Repo.InsertContact(ctx, NewContact{
			ID: s.d.IDs.New(), Name: optional(h.name), Email: optional(h.email), Phone: optional(h.phone), Now: s.d.Clock.Now(),
		})
		if err != nil {
			return err
		}
		if !ok {
			return errNoContactRow
		}
		if _, ok, err := s.d.Repo.InsertIdentity(ctx, NewIdentity{
			ID: s.d.IDs.New(), ContactID: c.ID, ConnectionID: in.ConnectionID, ExternalID: in.ExternalID, Now: s.d.Clock.Now(),
		}); err != nil {
			return err
		} else if !ok {
			return errLostIdentity
		}
		// After the identity, so a lost race leaves no event behind.
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{
			ID: s.d.IDs.New(), ContactID: c.ID, Event: domain.Event{Kind: domain.EventCreated}, Now: s.d.Clock.Now(),
		}); err != nil {
			return err
		}
		// The phone WhatsApp wrote from is proved from the start (spec 0065).
		if h.phoneProved && c.Phone != nil {
			if err := s.d.Repo.SetProvedPhone(ctx, c.ID, *c.Phone, domain.ProvedByWhatsApp); err != nil {
				return err
			}
			c.ProvedPhone, c.ProvedBy = c.Phone, []string{domain.ProvedByWhatsApp}
		}
		created = c
		return nil
	})
	switch {
	case err == nil:
		s.countResolved(ctx, ResultCreated)
		return ResolveResult{Contact: created, Created: true}, false, nil
	case errors.Is(err, errNoContactRow):
		// Another transaction holds that phone or email: read it, or go round again.
		if c, ok, err := s.findByHints(ctx, h); err != nil {
			return res, false, err
		} else if ok {
			return s.attach(ctx, in, c, h)
		}
		return res, true, nil
	case errors.Is(err, errLostIdentity):
		ident, err := s.d.Repo.FindIdentity(ctx, in.ConnectionID, in.ExternalID)
		if err != nil {
			return res, false, err
		}
		return s.useIdentity(ctx, ident, h, ResultFound)
	}
	return res, false, err
}

// findByHints reads the contact with the phone, else the one with the email, locking it.
func (s *Service) findByHints(ctx context.Context, h hints) (domain.Contact, bool, error) {
	if h.phone != "" {
		c, err := s.d.Repo.FindByPhone(ctx, h.phone)
		if err == nil {
			return c, true, nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.Contact{}, false, err
		}
	}
	if h.email != "" {
		c, err := s.d.Repo.FindByEmail(ctx, h.email)
		if err == nil {
			return c, true, nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return domain.Contact{}, false, err
		}
	}
	return domain.Contact{}, false, nil
}

// attach links the sender to a contact found by a hint. Losing the identity to another
// transaction means that one decided: its contact wins.
func (s *Service) attach(ctx context.Context, in ResolveInput, c domain.Contact, h hints) (ResolveResult, bool, error) {
	_, ok, err := s.d.Repo.InsertIdentity(ctx, NewIdentity{
		ID: s.d.IDs.New(), ContactID: c.ID, ConnectionID: in.ConnectionID, ExternalID: in.ExternalID, Now: s.d.Clock.Now(),
	})
	if err != nil {
		return ResolveResult{}, false, err
	}
	if !ok {
		ident, err := s.d.Repo.FindIdentity(ctx, in.ConnectionID, in.ExternalID)
		if err != nil {
			return ResolveResult{}, false, err
		}
		return s.useIdentity(ctx, ident, h, ResultFound)
	}
	res, err := s.finish(ctx, c, h, ResultMatched)
	return res, false, err
}

// useIdentity locks the contact of an identity. If an erase committed while we waited,
// the contact is anonymised and its identity is gone: go round again (retry) so a new
// contact is created. An erased contact is never returned.
func (s *Service) useIdentity(ctx context.Context, ident domain.Identity, h hints, result string) (ResolveResult, bool, error) {
	c, err := s.d.Repo.GetContact(ctx, ident.ContactID, LockUpdate)
	if err != nil {
		return ResolveResult{}, false, err
	}
	// Erased, or merged into another contact while we waited (spec 0037 §6): the identity
	// is gone or now points to the kept contact, so read it again.
	if c.IsErased() || c.IsMerged() {
		return ResolveResult{}, true, nil
	}
	res, err := s.finish(ctx, c, h, result)
	return res, false, err
}

// finish applies what a message does to a contact whose row is already locked: a blocked
// one is left alone, a deleted one comes back and a missing name is filled. Everything
// happens under the lock taken by the caller, so no FOR SHARE is followed by an UPDATE.
func (s *Service) finish(ctx context.Context, c domain.Contact, h hints, result string) (ResolveResult, error) {
	if c.IsBlocked() {
		s.countResolved(ctx, ResultBlocked)
		return ResolveResult{Contact: c, Blocked: true}, nil
	}
	now := s.d.Clock.Now()
	res := ResolveResult{Contact: c}
	changed := false
	if c.IsDeleted() {
		tr, err := c.RestoreByMessage(now)
		if err != nil {
			return ResolveResult{}, err
		}
		if tr.Changed {
			if _, ok, err := s.d.Repo.RestoreByMessage(ctx, c.ID, now); err != nil {
				return ResolveResult{}, err
			} else if ok {
				if err := s.d.Repo.InsertEvent(ctx, NewEvent{ID: s.d.IDs.New(), ContactID: c.ID, Event: tr.Event, Now: now}); err != nil {
					return ResolveResult{}, err
				}
				res.Restored, changed, result = true, true, ResultRestored
			}
		}
	}
	if c.Name == nil && h.name != "" {
		if err := s.d.Repo.SetNameIfEmpty(ctx, c.ID, h.name, now); err != nil {
			return ResolveResult{}, err
		}
		changed = true
	}
	if h.phoneProved && (!c.PhoneProved() || !slices.Contains(c.ProvedBy, domain.ProvedByWhatsApp)) {
		marked, err := s.provePhone(ctx, c, h.phone)
		if err != nil {
			return ResolveResult{}, err
		}
		changed = changed || marked
	}
	if changed {
		fresh, err := s.d.Repo.GetContact(ctx, c.ID, LockNone)
		if err != nil {
			return ResolveResult{}, err
		}
		res.Contact = fresh
	}
	s.countResolved(ctx, result)
	return res, nil
}

// provePhone marks the phone WhatsApp proved on the contact it wrote to, when that contact
// holds it in any form; when another contact holds it, the two are a possible duplicate
// (spec 0065). It reports whether the contact changed.
func (s *Service) provePhone(ctx context.Context, c domain.Contact, phone string) (bool, error) {
	holder, err := s.d.Repo.LookupByPhone(ctx, phone)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	case holder.ID == c.ID:
		return true, s.d.Repo.SetProvedPhone(ctx, c.ID, phone, domain.ProvedByWhatsApp)
	}
	return false, s.noteDuplicate(ctx, c, holder, domain.DuplicateByPhone, phone, domain.SourceChannel, domain.ProvedByWhatsApp)
}

// IsBlocked reports whether the contact is blocked. It runs in the transaction of ctx and
// checks no permission: it is for other modules (spec 0007 §8.5).
func (s *Service) IsBlocked(ctx context.Context, id uuid.UUID) (bool, error) {
	c, err := s.d.Repo.GetContact(ctx, id, LockNone)
	if err != nil {
		return false, err
	}
	return c.IsBlocked(), nil
}

// GetContact returns a contact in any state (deleted and erased included). It runs in the
// transaction of ctx and checks no permission: it is for other modules.
func (s *Service) GetContact(ctx context.Context, id uuid.UUID) (domain.Contact, error) {
	return s.d.Repo.GetContact(ctx, id, LockNone)
}

// ReplyIdentity returns the identity to answer the contact on a connection: the one it
// wrote from last. It runs in the transaction of ctx; no permission check (callers are
// other modules that already checked theirs).
func (s *Service) ReplyIdentity(ctx context.Context, contactID, connectionID uuid.UUID) (domain.Identity, error) {
	return s.d.Repo.ReplyIdentity(ctx, contactID, connectionID)
}
