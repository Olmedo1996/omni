package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// ForgotPassword enqueues the password reset email if the user exists. It answers the
// same in every case (no enumeration).
//
// Errors: *domain.ValidationError (422), *domain.RateLimitedError (429).
func (s *Service) ForgotPassword(ctx context.Context, rawEmail string, c Client) error {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	if err := s.limit(ctx, [2]string{PolicyForgotEmail, email}, [2]string{PolicyForgotIP, ipValue(c.IP)}); err != nil {
		return err
	}
	return s.global(ctx, "forgot_password", func(ctx context.Context) error {
		u, err := s.d.Users.GetByEmail(ctx, email)
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueEmail(ctx, EmailPasswordReset, u.ID, u.Locale)
	})
}

// ResetPassword sets a new password with a password_reset token (spec 0003 §4). In one
// transaction: consume the token, set the hash, verify the email (the owner proved access
// to the inbox), revoke every session and spend the other reset links. It does not log
// in.
//
// Errors: *domain.RateLimitedError (429), domain.ErrInvalidToken (400),
// *domain.ValidationError (422), domain.ErrBusy (503).
func (s *Service) ResetPassword(ctx context.Context, token, password string, c Client) error {
	userID, err := s.resetPassword(ctx, token, password, c)
	result := "ok"
	var ve *domain.ValidationError
	switch {
	case errors.Is(err, domain.ErrInvalidToken):
		result = "invalid_token"
	case errors.As(err, &ve):
		result = "invalid"
	case errors.As(err, new(*domain.RateLimitedError)):
		result = "rate_limited"
	case err != nil:
		result = "error"
	}
	count(ctx, resetTotal, attribute.String("result", result))
	s.securityEvent(ctx, "password_reset", result, userID, uuid.Nil, IPKey(s.d.LogKey, c.IP))
	return err
}

func (s *Service) resetPassword(ctx context.Context, token, password string, c Client) (uuid.UUID, error) {
	if err := s.limit(ctx, [2]string{PolicyTokenIP, ipValue(c.IP)}); err != nil {
		return uuid.Nil, err
	}
	if token == "" {
		return uuid.Nil, domain.ErrInvalidToken
	}
	// The email is not known yet: the "equals email" rule is checked in the transaction.
	if err := domain.ValidatePassword("password", password, ""); err != nil {
		return uuid.Nil, err
	}
	hash, err := s.d.Hasher.Hash(ctx, password)
	if err != nil {
		return uuid.Nil, err
	}
	var userID uuid.UUID
	err = s.global(ctx, "reset_password", func(ctx context.Context) error {
		now := s.now()
		id, err := s.d.Tokens.Consume(ctx, s.d.Random.Hash(token), domain.PurposePasswordReset, now)
		if err != nil {
			return err
		}
		userID = id
		u, err := s.d.Users.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.ValidatePassword("password", password, u.Email); err != nil {
			return err // rollback: the token stays usable
		}
		// First: it locks the identity row, so a concurrent login waits and then fails.
		if err := s.d.Identities.SetPassword(ctx, id, hash, now); err != nil {
			return err
		}
		if err := s.d.Users.MarkEmailVerified(ctx, id, now); err != nil {
			return err
		}
		if err := s.d.Sessions.RevokeAllExcept(ctx, id, uuid.Nil, now); err != nil {
			return err
		}
		if _, err := s.d.MFA.DeleteDevices(ctx, id, uuid.Nil); err != nil {
			return err
		}
		return s.d.Tokens.InvalidateUnused(ctx, id, domain.PurposePasswordReset, now)
	})
	return userID, err
}
