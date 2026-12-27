package app

import (
	"context"
	"log/slog"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
)

// Update changes the settings of an inbox if its version is still version (permission
// inboxes.manage). Errors: domain.ErrNotFound, domain.ErrArchived,
// domain.ErrVersionConflict, domain.ErrNameTaken and *domain.ValidationError.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version int32, p domain.Patch) (InboxView, error) {
	a, err := s.d.Auth.Authorize(ctx, PermManage)
	if err != nil {
		return InboxView{}, err
	}
	var out InboxView
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Get(ctx, a.TenantID, id)
		if err != nil {
			return err
		}
		if cur.Archived() {
			return domain.ErrArchived
		}
		next, changed, err := cur.Apply(p)
		if err != nil {
			return err
		}
		if next.HumanAgentTag && !cur.HumanAgentTag {
			// Only a channel with a human agent window takes the tag (spec 0051 §7).
			c, err := s.d.Connections.Get(ctx, cur.ConnectionID)
			if err != nil {
				return translate(err)
			}
			if s.d.Connections.Capabilities(c.Provider).HumanAgentWindow <= 0 {
				return domain.ErrCapabilityUnsupported
			}
		}
		if next.CommentsEnabled && !cur.CommentsEnabled {
			// Only Messenger and Instagram bring comments (spec 0061 §7).
			c, err := s.d.Connections.Get(ctx, cur.ConnectionID)
			if err != nil {
				return translate(err)
			}
			if !s.d.Connections.Capabilities(c.Provider).Comments {
				return domain.ErrCapabilityUnsupported
			}
		}
		if len(changed) > 0 {
			_, ok, err := s.d.Repo.Update(ctx, a.TenantID, id, version, next, s.now())
			if err != nil {
				return err
			}
			if ok {
				if err := audit.Record(ctx, audit.Event{Action: "inbox.updated", TargetType: audit.TargetInbox, TargetID: id,
					TargetLabel: next.Name, Changes: audit.DiffValues(cur.Settings, next, nil)}); err != nil {
					return err
				}
			}
			if !ok {
				// Nothing matched: it was changed or archived since it was read.
				again, err := s.d.Repo.Get(ctx, a.TenantID, id)
				switch {
				case err != nil:
					return err
				case again.Archived():
					return domain.ErrArchived
				}
				return domain.ErrVersionConflict
			}
			s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "inboxes event",
				slog.String("event", "inbox.settings_changed"), slog.String("result", "ok"),
				slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
				slog.String("inbox_id", id.String()), slog.Any("fields", changed))
			if next.AutoAssign && s.d.Assignment != nil && widensAutoAssign(cur.Settings, next) {
				if err := s.d.Assignment.AutoAssignEnabled(ctx, id); err != nil {
					return err
				}
			}
		} else if cur.Version != version {
			return domain.ErrVersionConflict
		}
		out, err = s.view(ctx, a, id)
		return err
	})
	return out, err
}

// widensAutoAssign reports whether the change may let waiting conversations be assigned:
// automatic assignment switched on, or a higher limit (or none).
func widensAutoAssign(before, after domain.Settings) bool {
	switch {
	case !before.AutoAssign:
		return true
	case after.AutoAssignMax == nil:
		return before.AutoAssignMax != nil
	case before.AutoAssignMax == nil:
		return false
	}
	return *after.AutoAssignMax > *before.AutoAssignMax
}
