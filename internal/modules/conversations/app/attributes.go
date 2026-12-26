package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// errNoAttributes: the process was wired without the attributes module.
var errNoAttributes = errors.New("conversations: custom attributes are not wired")

// UseAttributes installs the check of custom attribute values and the rate limit of their
// changes (spec 0038). Bootstrap calls it once the attributes module exists. Without it changing
// values fails.
func (s *Service) UseAttributes(c customattrs.Checker, t customattrs.Types, l customattrs.Limiter) {
	s.d.Attributes, s.types, s.limiter = c, t, l
}

// advanced resolves the filter of a list (spec 0038): the types of the attributes it names and
// the conversations of the SLA states it asks for, turned into ids. It runs in the transaction
// of the list.
func (s *Service) advanced(ctx context.Context, f listfilter.Filter) (*AdvancedFilter, error) {
	if f.Empty() {
		return nil, nil
	}
	out := &AdvancedFilter{Filter: listfilter.Filter{Conditions: make([]listfilter.Condition, len(f.Conditions))}, Now: s.d.Clock.Now()}
	copy(out.Filter.Conditions, f.Conditions)
	needAttrs, needContact := false, false
	for i, c := range out.Filter.Conditions {
		switch {
		case strings.HasPrefix(c.Field, "attr."):
			needAttrs = true
		case strings.HasPrefix(c.Field, "contact.attr."):
			needContact = true
		case c.Field == "sla":
			ids, err := s.slaIDs(ctx, i, c)
			if err != nil {
				return nil, err
			}
			out.Filter.Conditions[i] = listfilter.Condition{Field: "sla", Op: listfilter.OpIs, Values: ids}
		}
	}
	var err error
	if needAttrs {
		if out.Attributes, err = s.typesOf(ctx, customattrs.ModelConversation); err != nil {
			return nil, err
		}
	}
	if needContact {
		if out.ContactAttrs, err = s.typesOf(ctx, customattrs.ModelContact); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) typesOf(ctx context.Context, model string) (map[string]customattrs.Field, error) {
	if s.types == nil {
		return map[string]customattrs.Field{}, nil
	}
	return s.types.TypesTx(ctx, model)
}

// slaIDs turns an sla condition (at_risk, breached) into the ids of those conversations.
func (s *Service) slaIDs(ctx context.Context, i int, c listfilter.Condition) ([]string, error) {
	if c.Op != listfilter.OpIs || len(c.Values) == 0 {
		return nil, &listfilter.Error{Index: i, Reason: "unknown_operator"}
	}
	seen := map[uuid.UUID]bool{}
	ids := []string{}
	for _, v := range c.Values {
		var list []uuid.UUID
		var err error
		switch {
		case s.d.SLA == nil && (v == "at_risk" || v == "breached"):
		case v == "at_risk":
			list, err = s.d.SLA.AtRisk(ctx)
		case v == "breached":
			list, err = s.d.SLA.Breached(ctx)
		default:
			return nil, &listfilter.Error{Index: i, Reason: "invalid_value"}
		}
		if err != nil {
			return nil, err
		}
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id.String())
			}
		}
	}
	return ids, nil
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
		if c, err = s.applyAttributes(ctx, a, c, r); err != nil {
			return err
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

// CountAttributeTx counts the conversations of the company with a value for the attribute, in the
// caller's transaction (the attributes module calls it through bootstrap).
func (s *Service) CountAttributeTx(ctx context.Context, key string) (int64, error) {
	return s.d.Repo.CountAttribute(ctx, key)
}

// CountAttributeOptionsTx counts the conversations whose value is one of the options, in the caller's
// transaction.
func (s *Service) CountAttributeOptionsTx(ctx context.Context, key string, options []string) (int64, error) {
	return s.d.Repo.CountAttributeOptions(ctx, key, options)
}

// PurgeAttributeTx removes the attribute from up to limit conversations, in the caller's transaction.
func (s *Service) PurgeAttributeTx(ctx context.Context, key string, limit int) (int64, error) {
	return s.d.Repo.PurgeAttribute(ctx, key, limit)
}

// applyAttributes checks and stores a change of the conversation's values under its row lock,
// with its timeline line and notice when something changed (spec 0038; also spec 0053, where
// resolve carries the missing values).
func (s *Service) applyAttributes(ctx context.Context, a Actor, c domain.Conversation, r customattrs.Request) (domain.Conversation, error) {
	id := c.ID
	ch, err := s.d.Attributes.CheckTx(ctx, customattrs.ModelConversation, r.Set, r.Unset)
	if err != nil {
		return c, err
	}
	keys := ch.ChangedKeys(c.CustomAttributes)
	if len(keys) == 0 {
		return c, nil
	}
	if c, err = s.d.Repo.SetAttributes(ctx, id, ch.SetJSON(), ch.Unset, s.d.Clock.Now()); err != nil {
		return c, err
	}
	ev := a.stamp(domain.Event{ID: s.d.IDs.New(), ConversationID: id, Kind: domain.EventAttributesChanged, CreatedAt: s.d.Clock.Now(), Fields: keys})
	if err := s.d.Repo.InsertEvent(ctx, ev); err != nil {
		return c, err
	}
	return c, s.announce(ctx, NoticeConversationUpdated, c, nil)
}

// requireToResolve refuses to resolve c while an attribute required in its inbox is empty
// (spec 0053), in the transaction of ctx. Without the attributes module nothing is required.
func (s *Service) requireToResolve(ctx context.Context, a Actor, c domain.Conversation) error {
	if s.types == nil {
		return nil
	}
	fields, err := s.types.TypesTx(ctx, customattrs.ModelConversation)
	if err != nil {
		return err
	}
	missing := customattrs.MissingToResolve(fields, c.CustomAttributes, c.InboxID)
	if len(missing) == 0 {
		return nil
	}
	resolveBlocked(ctx, a)
	return &customattrs.MissingError{Missing: missing}
}
