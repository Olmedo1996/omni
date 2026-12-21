package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// errNoAttributes: the process was wired without the attributes module.
var errNoAttributes = errors.New("contacts: custom attributes are not wired")

// UseAttributes installs the check of custom attribute values and the list of the defined ones
// (spec 0038). Bootstrap calls it once the attributes module exists.
func (s *Service) UseAttributes(c customattrs.Checker, t customattrs.Types) {
	s.d.Attributes, s.d.Types = c, t
}

// SetAttributes sets and removes custom attribute values of an active contact (contacts.write).
// Only the keys sent change, under the row lock, and the version does not move, so a change of
// the name with If-Match never conflicts with it (spec 0038 §6). The values are checked against
// the definitions in the same transaction; the history names the keys that changed, never the
// values. A change that changes nothing writes nothing.
func (s *Service) SetAttributes(ctx context.Context, id uuid.UUID, r customattrs.Request) (ContactView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermWrite)
	if err != nil {
		return ContactView{}, err
	}
	if s.d.Attributes == nil {
		return ContactView{}, errNoAttributes
	}
	if s.d.Limiter != nil {
		if ok, retry := s.d.Limiter.Allow(ctx, customattrs.RatePolicy, a.UserID.String()); !ok {
			return ContactView{}, &customattrs.RateLimitedError{RetryAfter: retry}
		}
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
		switch {
		case c.IsErased():
			return domain.ErrContactErased
		case c.IsDeleted():
			return domain.ErrContactDeleted
		}
		ch, err := s.d.Attributes.CheckTx(ctx, customattrs.ModelContact, r.Set, r.Unset)
		if err != nil {
			return err
		}
		if keys := ch.ChangedKeys(c.CustomAttributes); len(keys) > 0 {
			now := s.now()
			if c, err = s.d.Repo.SetAttributes(ctx, id, ch.SetJSON(), ch.Unset, now); err != nil {
				return err
			}
			if err := s.d.Repo.InsertEvent(ctx, NewEvent{
				ID: s.d.IDs.New(), ContactID: id, Event: domain.Event{Kind: domain.EventAttributesChanged, Fields: keys},
				ActorID: &a.UserID, Now: now,
			}); err != nil {
				return err
			}
		}
		out, err = s.view(ctx, c)
		return err
	})
	return out, err
}

// definedOnly drops the keys that have no definition any more (a merge undone after an
// attribute was deleted must not bring its value back).
func (s *Service) definedOnly(ctx context.Context, values map[string]any) (map[string]any, error) {
	if len(values) == 0 || s.d.Types == nil {
		return values, nil
	}
	types, err := s.d.Types.TypesTx(ctx, customattrs.ModelContact)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		if _, ok := types[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

// CountAttributeTx counts the contacts of the company with a value for the attribute, in the
// caller's transaction (the attributes module calls it through bootstrap).
func (s *Service) CountAttributeTx(ctx context.Context, key string) (int64, error) {
	return s.d.Repo.CountAttribute(ctx, key)
}

// CountAttributeOptionsTx counts the contacts whose value is one of the options, in the caller's
// transaction.
func (s *Service) CountAttributeOptionsTx(ctx context.Context, key string, options []string) (int64, error) {
	return s.d.Repo.CountAttributeOptions(ctx, key, options)
}

// PurgeAttributeTx removes the attribute from up to limit contacts, in the caller's transaction.
func (s *Service) PurgeAttributeTx(ctx context.Context, key string, limit int) (int64, error) {
	return s.d.Repo.PurgeAttribute(ctx, key, limit)
}
