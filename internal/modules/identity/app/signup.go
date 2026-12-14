package app

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// SignupInput is a sign-up request. Locale comes from Accept-Language.
type SignupInput struct {
	Email       string
	DisplayName string
	Password    string
	TimeZone    string
	Locale      string
}

// Signup creates a user without company (spec 0003 §4 "Registro"). The answer is the
// same whether the email is new or not: a new user gets the confirmation email, an
// unverified one gets it again, a verified one gets "you already have an account".
//
// Errors: domain.ErrSignupDisabled (403), domain.ErrSSORequired (409), *domain.RateLimitedError (429),
// *domain.ValidationError (422), domain.ErrBusy (503).
func (s *Service) Signup(ctx context.Context, in SignupInput, c Client) error {
	result, err := s.signup(ctx, in, c)
	if err != nil {
		result = "error"
		var ve *domain.ValidationError
		var rl *domain.RateLimitedError
		switch {
		case errors.Is(err, domain.ErrSignupDisabled):
			result = "disabled"
		case errors.Is(err, domain.ErrSSORequired):
			result = "sso_required"
		case errors.As(err, &ve):
			result = "invalid"
		case errors.As(err, &rl):
			result = "rate_limited"
		}
	}
	count(ctx, signupTotal, attribute.String("result", result))
	s.securityEvent(ctx, "signup", result, [16]byte{}, [16]byte{}, IPKey(s.d.LogKey, c.IP))
	return err
}

func (s *Service) signup(ctx context.Context, in SignupInput, c Client) (string, error) {
	if !s.d.SignupEnabled {
		return "", domain.ErrSignupDisabled
	}
	if err := s.limit(ctx, [2]string{PolicySignupIP, ipValue(c.IP)}); err != nil {
		return "", err
	}
	email, emailErr := domain.NormalizeEmail(in.Email)
	name, nameErr := domain.NormalizeDisplayName(in.DisplayName)
	if err := domain.Collect(emailErr, nameErr, domain.ValidatePassword("password", in.Password, email)); err != nil {
		return "", err
	}
	if s.d.SignupGuard != nil {
		sso, err := s.d.SignupGuard(ctx, email)
		if err != nil {
			return "", err
		}
		if sso {
			return "", domain.ErrSSORequired
		}
	}
	locale := in.Locale
	if domain.ValidateLocale(locale) != nil {
		locale = domain.LocaleES
	}
	// Hashed before the transaction: 19 MiB and ~50 ms must not hold a connection.
	hash, err := s.d.Hasher.Hash(ctx, in.Password)
	if err != nil {
		return "", err
	}

	result := ""
	err = s.global(ctx, "signup", func(ctx context.Context) error {
		now := s.now()
		u, created, err := s.d.Users.InsertIfAbsent(ctx, domain.User{
			ID: s.d.IDs.New(), Email: email, DisplayName: name, Locale: locale, TimeZone: domain.TimeZoneOrDefault(in.TimeZone),
		}, now)
		switch {
		case err != nil:
			return err
		case created:
			result = "created"
			if err := s.d.Identities.InsertLocal(ctx, s.d.IDs.New(), u.ID, hash, now); err != nil {
				return err
			}
			return s.d.Enqueuer.EnqueueEmail(ctx, EmailVerification, u.ID, locale)
		case !u.EmailVerified:
			// Someone else may have registered this email first with their password. The
			// inbox owner gets a link to choose the password (spec 0003 §4); the stored
			// one does not change until then.
			result = "existing_unverified"
			return s.d.Enqueuer.EnqueueEmail(ctx, EmailFinishSignup, u.ID, locale)
		default:
			result = "existing_verified"
			return s.d.Enqueuer.EnqueueEmail(ctx, EmailAccountExists, u.ID, locale)
		}
	})
	return result, err
}
