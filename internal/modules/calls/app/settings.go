package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
)

// inboxForCalls reads a WhatsApp inbox, in the transaction of ctx.
func (s *Service) inboxForCalls(ctx context.Context, id uuid.UUID) (Inbox, error) {
	in, err := s.d.Inboxes.Inbox(ctx, id)
	if err != nil {
		return Inbox{}, err
	}
	if in.Provider != domain.ProviderWhatsApp {
		return Inbox{}, domain.ErrNotWhatsApp
	}
	return in, nil
}

// Settings returns the call settings of a WhatsApp inbox (the defaults when never saved).
func (s *Service) Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error) {
	a, err := s.d.Auth.ManageInbox(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		if _, err := s.inboxForCalls(ctx, inbox); err != nil {
			return err
		}
		set, _, err := s.d.Repo.Settings(ctx, inbox)
		set.InboxID = inbox
		out = set
		return err
	})
	return out, err
}

// SaveSettings changes the call settings of a WhatsApp inbox. When what WhatsApp must know
// changes (calls on or off, the hours, the callback permission), WhatsApp is told first: if
// it refuses, nothing is saved (spec 0069 §4).
func (s *Service) SaveSettings(ctx context.Context, inbox uuid.UUID, next domain.Settings, version int) (domain.Settings, error) {
	a, err := s.d.Auth.ManageInbox(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	next, err = next.Normalize()
	if err != nil {
		return domain.Settings{}, err
	}
	var cur domain.Settings
	var in Inbox
	var ps ProviderSettings
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		if in, err = s.inboxForCalls(ctx, inbox); err != nil {
			return err
		}
		if cur, _, err = s.d.Repo.Settings(ctx, inbox); err != nil {
			return err
		}
		if cur.Version != version {
			return domain.ErrVersionConflict
		}
		ps = ProviderSettings{Enabled: next.Enabled, CallbackPermission: next.CallbackPermission}
		if next.Enabled && next.UseInboxHours && s.d.Hours != nil {
			h, err := s.d.Hours.InboxHours(ctx, inbox)
			if err != nil {
				return err
			}
			ps.Weekly = h.Weekly()
			if h.Zone != nil {
				ps.TimeZone = h.Zone.String()
			}
		}
		return nil
	})
	if err != nil {
		return domain.Settings{}, err
	}
	// Turning calls on, or changing them while on, goes to WhatsApp; calls that were off and
	// stay off need nothing there.
	if cur.ProviderChanged(next) && (next.Enabled || cur.Enabled) {
		if err := s.d.Provider.ApplySettings(ctx, a.TenantID, in.ConnectionID, ps); err != nil {
			s.d.Logger.LogAttrs(ctx, slog.LevelWarn, "calls: WhatsApp refused the call settings",
				slog.String("inbox_id", inbox.String()), slog.String("error", err.Error()))
			return domain.Settings{}, domain.ErrProviderRejected
		}
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		next.InboxID = inbox
		saved, ok, err := s.d.Repo.SaveSettings(ctx, next, version, a.UserID, s.d.Clock.Now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		out = saved
		if s.d.Audit == nil {
			return nil
		}
		changes := map[string][2]any{}
		for k, v := range map[string][2]any{
			"enabled": {cur.Enabled, saved.Enabled}, "missed_message": {cur.MissedMessage != "", saved.MissedMessage != ""},
			"use_inbox_hours": {cur.UseInboxHours, saved.UseInboxHours}, "callback_permission": {cur.CallbackPermission, saved.CallbackPermission},
			"record": {cur.Record, saved.Record}, "transcribe": {cur.Transcribe, saved.Transcribe},
		} {
			if v[0] != v[1] {
				changes[k] = v
			}
		}
		if len(changes) == 0 {
			return nil
		}
		return s.d.Audit.CallSettingsChanged(ctx, inbox, changes)
	})
	return out, err
}

// Availability says whether the person takes calls.
func (s *Service) Availability(ctx context.Context) (bool, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return false, err
	}
	var out bool
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		v, err := s.d.Repo.AcceptsCalls(ctx, a.UserID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		out = v
		return err
	})
	return out, err
}

// SetAvailability marks whether the person takes calls.
func (s *Service) SetAvailability(ctx context.Context, accepts bool) (bool, error) {
	a, err := s.d.Auth.Agent(ctx)
	if err != nil {
		return false, err
	}
	err = s.d.Tx.WithTenant(tenantCtx(ctx, a.TenantID), func(ctx context.Context) error {
		return s.d.Repo.SetAcceptsCalls(ctx, a.UserID, accepts, s.d.Clock.Now())
	})
	return accepts, err
}
