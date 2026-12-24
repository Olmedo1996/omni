package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// ProfileChanges are the profile fields to change; nil leaves a field as it is.
type ProfileChanges struct {
	DisplayName *string
	Locale      *string
	TimeZone    *string
}

// UpdateProfile changes name, locale and time zone of the user.
//
// Errors: *domain.ValidationError (422), domain.ErrUserNotFound (401).
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, ch ProfileChanges) (domain.User, error) {
	var errs []error
	var name string
	if ch.DisplayName != nil {
		n, err := domain.NormalizeDisplayName(*ch.DisplayName)
		name, errs = n, append(errs, err)
	}
	if ch.Locale != nil {
		errs = append(errs, domain.ValidateLocale(*ch.Locale))
	}
	if ch.TimeZone != nil {
		errs = append(errs, domain.ValidateTimeZone(*ch.TimeZone))
	}
	if err := domain.Collect(errs...); err != nil {
		return domain.User{}, err
	}
	var out domain.User
	err := s.global(ctx, "update_profile", func(ctx context.Context) error {
		u, err := s.d.Users.GetByID(ctx, userID)
		if err != nil {
			return err
		}
		if ch.DisplayName != nil {
			u.DisplayName = name
		}
		if ch.Locale != nil {
			u.Locale = *ch.Locale
		}
		if ch.TimeZone != nil {
			u.TimeZone = *ch.TimeZone
		}
		out, err = s.d.Users.UpdateProfile(ctx, u, s.now())
		return err
	})
	return out, err
}

// ChangePassword checks the current password, sets the new one and revokes every other
// session of the user (the current one stays).
//
// Errors: *domain.RateLimitedError (429), *domain.ValidationError (422: also a wrong
// current_password), domain.ErrBusy (503).
func (s *Service) ChangePassword(ctx context.Context, a Authenticated, current, next string) error {
	if err := s.limit(ctx, [2]string{PolicyChangePassword, a.UserID.String()}); err != nil {
		return err
	}
	if err := required("current_password", current); err != nil {
		return err
	}
	var user domain.User
	var ident LocalIdentity
	err := s.global(ctx, "change_password.read", func(ctx context.Context) error {
		var err error
		if user, err = s.d.Users.GetByID(ctx, a.UserID); err != nil {
			return err
		}
		ident, err = s.d.Identities.GetLocal(ctx, a.UserID)
		return err
	})
	if err != nil {
		return err
	}
	if err := domain.ValidatePassword("new_password", next, user.Email); err != nil {
		return err
	}
	wrongCurrent := domain.FieldErr("current_password", domain.CodeInvalidPassword)
	ok, _, err := s.d.Hasher.Verify(ctx, current, ident.PasswordHash)
	if err != nil {
		return err
	}
	if !ok {
		s.securityEvent(ctx, "change_password", "invalid_password", a.UserID, a.SessionID, "")
		return wrongCurrent
	}
	hash, err := s.d.Hasher.Hash(ctx, next)
	if err != nil {
		return err
	}
	err = s.global(ctx, "change_password", func(ctx context.Context) error {
		now := s.now()
		changed, err := s.d.Identities.ChangePassword(ctx, a.UserID, ident.PasswordHash, hash, now)
		if err != nil {
			return err
		}
		if !changed {
			return wrongCurrent // a reset or another change won in between
		}
		if _, err := s.d.MFA.DeleteDevices(ctx, a.UserID, uuid.Nil); err != nil {
			return err
		}
		return s.d.Sessions.RevokeAllExcept(ctx, a.UserID, a.SessionID, now)
	})
	if err == nil {
		s.securityEvent(ctx, "change_password", "ok", a.UserID, a.SessionID, "")
	}
	return err
}

// ListSessions returns the active sessions of the user, marking the current one.
func (s *Service) ListSessions(ctx context.Context, a Authenticated) ([]domain.Session, error) {
	var out []domain.Session
	err := s.global(ctx, "list_sessions", func(ctx context.Context) error {
		var err error
		out, err = s.d.Sessions.ListActive(ctx, a.UserID, s.now())
		return err
	})
	for i := range out {
		out[i].Current = out[i].ID == a.SessionID
	}
	return out, err
}

// RevokeSession revokes one session of the user. domain.ErrSessionNotFound (404) if it is
// not an active session of this user: another user's session is never revealed.
func (s *Service) RevokeSession(ctx context.Context, a Authenticated, sessionID uuid.UUID) error {
	err := s.global(ctx, "revoke_session", func(ctx context.Context) error {
		ok, err := s.d.Sessions.Revoke(ctx, sessionID, a.UserID, s.now())
		if err == nil && !ok {
			return domain.ErrSessionNotFound
		}
		return err
	})
	if err == nil {
		s.securityEvent(ctx, "revoke_session", "ok", a.UserID, sessionID, "")
	}
	return err
}

// RevokeOtherSessions revokes every session of the user except the current one, and
// forgets every remembered device but the one of device, the cookie of this browser
// (spec 0046).
func (s *Service) RevokeOtherSessions(ctx context.Context, a Authenticated, device string) error {
	return s.global(ctx, "revoke_other_sessions", func(ctx context.Context) error {
		keep, err := s.currentDeviceTx(ctx, a.UserID, device)
		if err != nil {
			return err
		}
		if _, err := s.d.MFA.DeleteDevices(ctx, a.UserID, keep); err != nil {
			return err
		}
		return s.d.Sessions.RevokeAllExcept(ctx, a.UserID, a.SessionID, s.now())
	})
}

// Cleanup deletes old sessions and tokens (spec 0003 §8 retention). Daily job.
func (s *Service) Cleanup(ctx context.Context) (sessions, tokens int64, err error) {
	err = s.global(ctx, "cleanup", func(ctx context.Context) error {
		now := s.now()
		if sessions, err = s.d.Sessions.DeleteExpired(ctx, now); err != nil {
			return err
		}
		if tokens, err = s.d.Tokens.DeleteOld(ctx, now); err != nil {
			return err
		}
		challenges, err := s.d.MFA.DeleteExpiredChallenges(ctx, now)
		if err != nil {
			return err
		}
		devices, err := s.d.MFA.DeleteExpiredDevices(ctx, now)
		if err != nil {
			return err
		}
		tokens += challenges + devices
		if s.d.Passkeys != nil {
			ceremonies, err := s.d.Passkeys.DeleteExpiredChallenges(ctx, now)
			tokens += ceremonies
			return err
		}
		return nil
	})
	return sessions, tokens, err
}
