//go:build integration

package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

const (
	kindVerification  = "identity.send_verification_email"
	kindAccountExists = "identity.send_account_exists"
	kindFinishSignup  = "identity.send_finish_signup"
)

func signup(e *env, email, tz, locale string) error {
	return e.svc.Signup(context.Background(), app.SignupInput{
		Email: email, DisplayName: "Ana", Password: "correct horse battery", TimeZone: tz, Locale: locale,
	}, client)
}

// Spec 0003 §4 "Registro" and "Confirmación de email", end to end at the use case level:
// sign-up → job → email with link → verify → login.
func TestSignup_VerifyAndLogin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	require.NoError(t, signup(e, "Ana@Example.com", "Europe/Madrid", "en"))

	u, err := e.userByEmail("ana@example.com")
	require.NoError(t, err)
	require.False(t, u.EmailVerified)
	require.Equal(t, "Europe/Madrid", u.TimeZone)
	require.Equal(t, "en", u.Locale)
	require.Equal(t, [][2]string{{u.ID.String(), "en"}}, e.jobsOf(kindVerification))

	_, err = e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.ErrorIs(t, err, domain.ErrEmailNotVerified)

	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "en"))
	sent := e.mail.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, "ana@example.com", sent[0].To)
	require.Equal(t, "Confirm your email for omni", sent[0].Subject)
	token := tokenFrom(t, sent[0].Text, "https://app.example.com/verify-email")

	require.NoError(t, e.svc.VerifyEmail(ctx, token, client))
	require.ErrorIs(t, e.svc.VerifyEmail(ctx, token, client), domain.ErrInvalidToken, "single use")
	_, err = e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
}

func TestSignup_InvalidTimeZoneIsUTC(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, signup(e, "ana@example.com", "Mars/Olympus", "es"))
	u, err := e.userByEmail("ana@example.com")
	require.NoError(t, err)
	require.Equal(t, "UTC", u.TimeZone)
}

// An existing email gets the same answer; the owner gets a link to choose the password
// (not verified) or "you already have an account" (verified). The stored password does
// not change on sign-up.
func TestSignup_ExistingEmail(t *testing.T) {
	e := newEnv(t)
	unverified := e.user("bob@example.com", "bob original password", false)
	verified := e.user("ana@example.com", "ana original password", true)

	require.NoError(t, signup(e, "bob@example.com", "UTC", "es"))
	require.NoError(t, signup(e, "ana@example.com", "UTC", "en"))
	require.Equal(t, [][2]string{{unverified.ID.String(), "es"}}, e.jobsOf(kindFinishSignup))
	require.Empty(t, e.jobsOf(kindVerification))
	require.Equal(t, [][2]string{{verified.ID.String(), "en"}}, e.jobsOf(kindAccountExists))

	_, err := e.svc.Login(context.Background(), "ana@example.com", "ana original password", client)
	require.NoError(t, err, "the password did not change")

	require.NoError(t, e.svc.SendEmail(context.Background(), app.EmailAccountExists, verified.ID, "en"))
	sent := e.mail.Sent()
	require.Equal(t, "You already have an omni account", sent[0].Subject)
	require.Contains(t, sent[0].Text, "https://app.example.com/login")
}

func TestSignup_Rejections(t *testing.T) {
	e := newEnv(t, func(d *app.Deps) { d.SignupEnabled = false })
	require.ErrorIs(t, signup(e, "ana@example.com", "UTC", "es"), domain.ErrSignupDisabled)

	e = newEnv(t)
	err := e.svc.Signup(context.Background(), app.SignupInput{Email: "nope", DisplayName: "", Password: "1234567890"}, client)
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.ElementsMatch(t, []domain.FieldError{
		{Field: "email", Code: domain.CodeInvalidEmail}, {Field: "display_name", Code: domain.CodeRequired}, {Field: "password", Code: domain.CodePasswordTooCommon},
	}, ve.Fields)

	e.limiter.reject = map[string]time.Duration{app.PolicySignupIP: time.Minute}
	var rl *domain.RateLimitedError
	require.ErrorAs(t, signup(e, "ana@example.com", "UTC", "es"), &rl)
	require.Zero(t, e.count(`SELECT count(*) FROM users`))
}

// Spec 0003 §6/§7: one pending job per (kind, user) whatever the locale; a completed one
// does not block the next request.
func TestEmailJobs_UniquePerUserWhilePending(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("bob@example.com", "bob original password", false)
	require.NoError(t, e.svc.ResendVerification(ctx, "bob@example.com", client))
	require.NoError(t, signup(e, "bob@example.com", "UTC", "en"))
	require.NoError(t, e.svc.ResendVerification(ctx, "BOB@example.com", client))
	require.Len(t, e.jobsOf(kindVerification), 1)

	_, err := e.db.Pool.Exec(ctx, `UPDATE river_job SET state = 'completed', finalized_at = now() WHERE kind = $1`, kindVerification)
	require.NoError(t, err)
	require.NoError(t, e.svc.ResendVerification(ctx, "bob@example.com", client))
	require.Equal(t, [][2]string{{u.ID.String(), "es"}}, e.jobsOf(kindVerification))
}

// Resend answers the same for unknown and verified emails and enqueues nothing.
func TestResendVerification_NoEnumeration(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com", "ana original password", true)
	require.NoError(t, e.svc.ResendVerification(context.Background(), "ana@example.com", client))
	require.NoError(t, e.svc.ResendVerification(context.Background(), "nobody@example.com", client))
	require.Empty(t, e.jobsOf(kindVerification))
}

// Spec 0003 §4 "Correos": SMTP fails → the job retries; each attempt makes a new link
// and only the last one sent works.
func TestSendEmail_RetryInvalidatesPreviousLink(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("bob@example.com", "bob original password", false)

	e.mail.FailNext(1)
	require.Error(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"), "the job retries")
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"))
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"))
	sent := e.mail.Sent()
	require.Len(t, sent, 2)
	first := tokenFrom(t, sent[0].Text, "https://app.example.com/verify-email")
	last := tokenFrom(t, sent[1].Text, "https://app.example.com/verify-email")
	require.ErrorIs(t, e.svc.VerifyEmail(ctx, first, client), domain.ErrInvalidToken)
	require.NoError(t, e.svc.VerifyEmail(ctx, last, client))
	require.Equal(t, 3, e.count(`SELECT count(*) FROM auth_tokens WHERE user_id = $1`, u.ID), "one per attempt")

	// Already verified: nothing to send.
	require.ErrorIs(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"), app.ErrNothingToSend)
}

func TestVerifyEmail_ExpiredAndWrongPurpose(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("bob@example.com", "bob original password", false)
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"))
	token := tokenFrom(t, e.mail.Sent()[0].Text, "https://app.example.com/verify-email")
	e.clock.Add(24*time.Hour + time.Second)
	require.ErrorIs(t, e.svc.VerifyEmail(ctx, token, client), domain.ErrInvalidToken, "expired")

	require.NoError(t, e.svc.SendEmail(ctx, app.EmailPasswordReset, u.ID, "es"))
	reset := tokenFrom(t, e.mail.Sent()[1].Text, "https://app.example.com/reset-password")
	require.ErrorIs(t, e.svc.VerifyEmail(ctx, reset, client), domain.ErrInvalidToken, "other purpose")
	require.ErrorIs(t, e.svc.VerifyEmail(ctx, "", client), domain.ErrInvalidToken)
}

// Review of spec 0003 (decision of Diego, §4): someone registers the email of another
// person first with their own password. When the owner signs up, the "choose your
// password" link leaves the account with the owner's password, confirmed, and the
// attacker's password stops working.
func TestSignup_PreRegisteredEmailKeepsOwnersPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	require.NoError(t, signup(e, "victim@example.com", "UTC", "es"))
	victim, err := e.userByEmail("victim@example.com")
	require.NoError(t, err)
	// signup() registers with a fixed password: make it the attacker's.
	_, err = e.db.Pool.Exec(ctx, `UPDATE auth_identities SET password_hash = $2 WHERE user_id = $1`, victim.ID,
		crypto.HashWith("attacker password 123", crypto.DefaultParams))
	require.NoError(t, err)

	require.NoError(t, signup(e, "victim@example.com", "UTC", "es"), "the owner signs up later")
	require.Len(t, e.jobsOf(kindFinishSignup), 1)
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailFinishSignup, victim.ID, "es"))
	sent := e.mail.Sent()
	token := tokenFrom(t, sent[len(sent)-1].Text, "https://app.example.com/reset-password")
	require.NoError(t, e.svc.ResetPassword(ctx, token, "owner chosen password", client))

	_, err = e.svc.Login(ctx, "victim@example.com", "attacker password 123", client)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	_, err = e.svc.Login(ctx, "victim@example.com", "owner chosen password", client)
	require.NoError(t, err, "confirmed, with the owner's password")
}
