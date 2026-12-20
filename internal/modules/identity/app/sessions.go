package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Authenticated is the user and session of a valid session token.
type Authenticated struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	// ActiveTenantID is the active company stored in the session (spec 0004), uuid.Nil
	// if none. The tenancy module checks the membership.
	ActiveTenantID uuid.UUID
	// AuthMethod, AuthTenantID and AuthenticatedAt say how and when the session was
	// opened: the sso module decides with them whether it may use an "SSO only" company.
	AuthMethod      string
	AuthTenantID    uuid.UUID
	AuthenticatedAt time.Time
	// MFAEnabled says whether the person has two-step sign-in on: the sso module denies a
	// company that requires it to a password session without it (spec 0036).
	MFAEnabled bool
}

// Authenticate resolves a session token (spec 0003 §4 "Petición autenticada"): one
// indexed read and, at most once a minute, a write of last_seen_at. ok=false for a
// missing, revoked or expired session; err only when the database fails.
func (s *Service) Authenticate(ctx context.Context, token string) (Authenticated, bool, error) {
	if token == "" {
		return Authenticated{}, false, nil
	}
	var a Authenticated
	err := s.global(ctx, "authenticate", func(ctx context.Context) error {
		now := s.now()
		sess, err := s.d.Sessions.GetActiveByTokenHash(ctx, s.d.Random.Hash(token), now)
		if err != nil {
			return err
		}
		a = Authenticated{
			UserID: sess.UserID, SessionID: sess.ID, ActiveTenantID: sess.ActiveTenantID,
			AuthMethod: sess.AuthMethod, AuthTenantID: sess.AuthTenantID, AuthenticatedAt: sess.CreatedAt,
			MFAEnabled: sess.MFAEnabled,
		}
		if now.Sub(sess.LastSeenAt) >= domain.SessionTouchEvery {
			return s.d.Sessions.Touch(ctx, sess.ID, now)
		}
		return nil
	})
	if errors.Is(err, domain.ErrSessionNotFound) {
		return Authenticated{}, false, nil
	}
	if err != nil {
		return Authenticated{}, false, err
	}
	return a, true, nil
}

// Logout revokes the session. Idempotent: an unknown or revoked session is fine.
func (s *Service) Logout(ctx context.Context, a Authenticated) error {
	if a.SessionID == uuid.Nil {
		return nil
	}
	err := s.global(ctx, "logout", func(ctx context.Context) error {
		_, err := s.d.Sessions.Revoke(ctx, a.SessionID, a.UserID, s.now())
		return err
	})
	if err == nil {
		s.securityEvent(ctx, "logout", "ok", a.UserID, a.SessionID, "")
	}
	return err
}

// GetMe returns the authenticated user, or domain.ErrUserNotFound.
func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	var u domain.User
	err := s.global(ctx, "get_me", func(ctx context.Context) error {
		var err error
		u, err = s.d.Users.GetByID(ctx, userID)
		return err
	})
	return u, err
}
