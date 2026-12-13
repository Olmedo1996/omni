package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// SetPriority changes the priority of a conversation (spec 0018). version is the one the
// caller read (If-Match); a different one is domain.ErrVersionConflict. Setting the same
// priority again changes nothing and does not bump the version.
func (s *Service) SetPriority(ctx context.Context, id uuid.UUID, p domain.Priority, version int32) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	if !p.Valid() {
		return View{}, domain.ErrInvalidPriority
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
		if version != 0 && c.Version != version {
			return domain.ErrVersionConflict
		}
		if c.Priority != p {
			if c, err = s.d.Repo.SetPriority(ctx, id, p, 0, s.d.Clock.Now()); err != nil {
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

// SetTags makes the tags of a conversation exactly the given set (normalised: lowercase,
// trimmed, no repeats, at most domain.MaxTags). It is idempotent and does not touch the
// version: tags never conflict with a state change.
func (s *Service) SetTags(ctx context.Context, id uuid.UUID, tags []string) (View, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return View{}, err
	}
	clean, err := domain.NormalizeTags(tags)
	if err != nil {
		return View{}, err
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
		if err := s.d.Repo.ReplaceTags(ctx, id, clean); err != nil {
			return err
		}
		if err := s.announce(ctx, NoticeConversationUpdated, c, nil); err != nil {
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

// TagSuggestions returns the most used tags over the inboxes the person can see.
func (s *Service) TagSuggestions(ctx context.Context) ([]TagUse, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, err
	}
	var out []TagUse
	err = s.d.Tx.WithTenant(ctxTenant(ctx, a), func(ctx context.Context) error {
		inboxes, err := s.d.Inboxes.VisibleIDs(ctx, a.UserID, a.Admin)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.TagSuggestions(ctx, inboxes)
		return err
	})
	return out, err
}
