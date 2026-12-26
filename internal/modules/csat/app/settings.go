package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
)

// GetSettings returns the survey of an inbox; an inbox that never saved one gets the
// defaults (off) at version 0.
func (s *Service) GetSettings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.inboxExists(ctx, inbox); err != nil {
			return err
		}
		var err error
		out, err = s.settings(ctx, inbox)
		return err
	})
	return out, err
}

// inboxExists is domain.ErrNotFound for an inbox that is not of the company.
func (s *Service) inboxExists(ctx context.Context, inbox uuid.UUID) error {
	ok, err := s.d.Repo.InboxExists(ctx, inbox)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Service) settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error) {
	st, err := s.d.Repo.Settings(ctx, inbox)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.DefaultSettings(inbox), nil
	}
	return st, err
}

// SaveSettings stores the survey of an inbox at the version the person read (0 for one that
// never saved). domain.ErrVersionConflict when somebody saved it meanwhile; domain.ErrNotFound
// when the inbox is not of the company.
func (s *Service) SaveSettings(ctx context.Context, in domain.Settings) (domain.Settings, error) {
	a, err := s.d.Auth.Manage(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	in, err = in.Normalize()
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.inboxExists(ctx, in.InboxID); err != nil {
			return err
		}
		before, err := s.settings(ctx, in.InboxID)
		if err != nil {
			return err
		}
		if out, err = s.d.Repo.SaveSettings(ctx, in, a.UserID, s.now()); err != nil {
			return err
		}
		if ch := audit.DiffValues(before, out, []string{"inbox_id", "version", "updated_by", "updated_at"}); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "csat.settings_changed", TargetType: audit.TargetInbox, TargetID: in.InboxID, Changes: ch})
		}
		return nil
	})
	if err == nil {
		s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "csat event", slog.String("event", "csat.settings_saved"),
			slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
			slog.String("inbox_id", in.InboxID.String()), slog.Int("version", int(out.Version)), slog.Bool("enabled", out.Enabled))
	}
	return out, err
}
