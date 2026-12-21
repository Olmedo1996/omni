package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
)

// errNoAttributes: the process was wired without the attributes module.
var errNoAttributes = errors.New("conversations: custom attributes are not wired")

// UseAttributes installs the check of custom attribute values and the rate limit of their
// changes (spec 0038). Bootstrap calls it once the attributes module exists. Without it changing
// values fails.
func (s *Service) UseAttributes(c customattrs.Checker, l customattrs.Limiter) {
	s.d.Attributes, s.limiter = c, l
}

// SetAttributes sets and removes custom attribute values of a conversation the person may see
// (conversations.write). Only the keys sent change, under the row lock, so two people changing
// different attributes keep both; the version does not move (spec 0038 §6). The values are
// checked against the definitions in the same transaction. A change that changes nothing writes
// nothing and announces nothing.
func (s *Service) SetAttributes(ctx context.Context, id uuid.UUID, r customattrs.Request) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	if s.d.Attributes == nil {
		return View{}, errNoAttributes
	}
	if s.limiter != nil {
		if ok, retry := s.limiter.Allow(ctx, customattrs.RatePolicy, a.UserID.String()); !ok {
			return View{}, &customattrs.RateLimitedError{RetryAfter: retry}
		}
	}
	var out View
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		c, err := s.d.Repo.Lock(ctx, id)
		if err != nil {
			return err
		}
		if err := s.visible(ctx, a, c); err != nil {
			return err
		}
		ch, err := s.d.Attributes.CheckTx(ctx, customattrs.ModelConversation, r.Set, r.Unset)
		if err != nil {
			return err
		}
		if keys := ch.ChangedKeys(c.CustomAttributes); len(keys) > 0 {
			if c, err = s.d.Repo.SetAttributes(ctx, id, ch.SetJSON(), ch.Unset, s.d.Clock.Now()); err != nil {
				return err
			}
			uid := a.UserID
			if err := s.d.Repo.InsertEvent(ctx, domain.Event{
				ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAttributesChanged, ActorType: domain.ActorUser,
				ActorID: &uid, CreatedAt: s.d.Clock.Now(), Fields: keys,
			}); err != nil {
				return err
			}
			if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
				return err
			}
		}
		vs, err := s.views(ctx, a, []domain.Conversation{c})
		if err != nil {
			return err
		}
		out = vs[0]
		return nil
	})
	return out, err
}

// CountAttributeTx, CountAttributeOptionsTx and PurgeAttributeTx read and clean the values of an
// attribute in every conversation of the company, in the caller's transaction (the attributes
// module calls them through bootstrap).
func (s *Service) CountAttributeTx(ctx context.Context, key string) (int64, error) {
	return s.d.Repo.CountAttribute(ctx, key)
}

// CountAttributeOptionsTx: see CountAttributeTx.
func (s *Service) CountAttributeOptionsTx(ctx context.Context, key string, options []string) (int64, error) {
	return s.d.Repo.CountAttributeOptions(ctx, key, options)
}

// PurgeAttributeTx: see CountAttributeTx.
func (s *Service) PurgeAttributeTx(ctx context.Context, key string, limit int) (int64, error) {
	return s.d.Repo.PurgeAttribute(ctx, key, limit)
}
