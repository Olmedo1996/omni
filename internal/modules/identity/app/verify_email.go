package app

import (
	"context"
	"errors"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// VerifyEmail consumes an email_verification token and marks the email verified.
//
// Errors: *domain.RateLimitedError (429), domain.ErrInvalidToken (400).
func (s *Service) VerifyEmail(ctx context.Context, token string, c Client) error {
	if err := s.limit(ctx, [2]string{PolicyTokenIP, ipValue(c.IP)}); err != nil {
		return err
	}
	if token == "" {
		return domain.ErrInvalidToken
	}
	var userID [16]byte
	err := s.global(ctx, "verify_email", func(ctx context.Context) error {
		now := s.now()
		id, err := s.d.Tokens.Consume(ctx, s.d.Random.Hash(token), domain.PurposeEmailVerification, now)
		if err != nil {
			return err
		}
		userID = id
		return s.d.Users.MarkEmailVerified(ctx, id, now)
	})
	result := "ok"
	if errors.Is(err, domain.ErrInvalidToken) {
		result = "invalid_token"
	} else if err != nil {
		result = "error"
	}
	s.securityEvent(ctx, "verify_email", result, userID, [16]byte{}, IPKey(s.d.LogKey, c.IP))
	return err
}

// ResendVerification enqueues the confirmation email again if the user exists and is not
// verified. It answers the same in every case (no enumeration).
//
// Errors: *domain.ValidationError (422), *domain.RateLimitedError (429).
func (s *Service) ResendVerification(ctx context.Context, rawEmail string, c Client) error {
	email, err := domain.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	if err := s.limit(ctx, [2]string{PolicyResendEmail, email}, [2]string{PolicyResendIP, ipValue(c.IP)}); err != nil {
		return err
	}
	return s.global(ctx, "resend_verification", func(ctx context.Context) error {
		u, err := s.d.Users.GetByEmail(ctx, email)
		if errors.Is(err, domain.ErrUserNotFound) || (err == nil && u.EmailVerified) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.d.Enqueuer.EnqueueEmail(ctx, EmailVerification, u.ID, u.Locale)
	})
}
