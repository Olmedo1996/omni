package app

import (
	"context"
	"errors"
	"net/url"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// ErrNothingToSend means the email no longer applies (user deleted, or already
// verified): the job ends without retrying.
var ErrNothingToSend = errors.New("identity: nothing to send")

// SendEmail is the work of the email jobs (spec 0003 §4 "Correos"): in a transaction it
// spends the previous unused links of the purpose and stores a new one, commits, and
// only then sends the email, outside the transaction. A retry after an SMTP failure
// makes another link, so only the last one sent works.
func (s *Service) SendEmail(ctx context.Context, kind EmailKind, userID uuid.UUID, locale string) error {
	err := s.sendEmail(ctx, kind, userID, locale)
	result := "ok"
	switch {
	case errors.Is(err, ErrNothingToSend):
		result = "skipped"
	case err != nil:
		result = "error"
	}
	count(ctx, emailSentTotal, attribute.String("kind", string(kind)), attribute.String("result", result))
	return err
}

func (s *Service) sendEmail(ctx context.Context, kind EmailKind, userID uuid.UUID, locale string) error {
	var user domain.User
	var token string
	err := s.global(ctx, "send_email", func(ctx context.Context) error {
		var err error
		user, err = s.d.Users.GetByID(ctx, userID)
		if errors.Is(err, domain.ErrUserNotFound) {
			return ErrNothingToSend
		}
		if err != nil {
			return err
		}
		purpose, ok := linkPurpose(kind)
		if !ok {
			return nil
		}
		if (kind == EmailVerification || kind == EmailFinishSignup) && user.EmailVerified {
			return ErrNothingToSend
		}
		var hash []byte
		if token, hash, err = s.d.Random.New(); err != nil {
			return err
		}
		return s.d.Tokens.Replace(ctx, s.d.IDs.New(), user.ID, purpose, hash, s.now())
	})
	if err != nil {
		return err
	}
	return s.d.Mailer.Send(ctx, kind, locale, user, s.link(kind, token))
}

func linkPurpose(kind EmailKind) (domain.TokenPurpose, bool) {
	switch kind {
	case EmailVerification:
		return domain.PurposeEmailVerification, true
	case EmailPasswordReset, EmailFinishSignup:
		return domain.PurposePasswordReset, true
	default:
		return "", false
	}
}

// link is the dashboard page of the email: APP_PUBLIC_URL + path (+ ?token=).
func (s *Service) link(kind EmailKind, token string) string {
	path := map[EmailKind]string{
		EmailVerification: "/verify-email", EmailPasswordReset: "/reset-password", EmailFinishSignup: "/reset-password",
		EmailAccountExists: "/login", EmailMFAEnabled: "/settings/profile", EmailMFADisabled: "/settings/profile",
		EmailMFAReset: "/settings/profile", EmailMFABackupCodeUsed: "/settings/profile",
		EmailPasskeyAdded: "/settings/profile", EmailPasskeyRejected: "/settings/profile",
	}[kind]
	if token == "" {
		return s.d.PublicURL + path
	}
	return s.d.PublicURL + path + "?" + url.Values{"token": {token}}.Encode()
}
