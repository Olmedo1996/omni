//go:build integration

package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

const kindPasswordReset = "identity.send_password_reset"

// resetLink asks for a reset and runs the email job; it returns the token of the link.
func (e *env) resetLink(email string) string {
	e.t.Helper()
	ctx := context.Background()
	require.NoError(e.t, e.svc.ForgotPassword(ctx, email, client))
	u, err := e.userByEmail(email)
	require.NoError(e.t, err)
	require.NoError(e.t, e.svc.SendEmail(ctx, app.EmailPasswordReset, u.ID, u.Locale))
	sent := e.mail.Sent()
	return tokenFrom(e.t, sent[len(sent)-1].Text, "https://app.example.com/reset-password")
}

// Spec 0003 §4 "Olvidé mi contraseña".
func TestResetPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "old password here", false)
	for range 2 { // two sessions... of a user who could not log in yet: insert by hand
		_, err := e.db.Pool.Exec(ctx, `INSERT INTO sessions (id, token_hash, user_id, auth_method, created_at, last_seen_at) VALUES (gen_random_uuid(), sha256(gen_random_uuid()::text::bytea), $1, 'local', $2, $2)`, ana.ID, t0)
		require.NoError(t, err)
	}
	other := e.resetLink("ana@example.com")
	token := e.resetLink("ana@example.com")
	require.ErrorIs(t, e.svc.ResetPassword(ctx, other, "brand new password", client), domain.ErrInvalidToken, "a newer link spends the old one")

	var ve *domain.ValidationError
	require.ErrorAs(t, e.svc.ResetPassword(ctx, token, "ana@example.com", client), &ve, "equals the email")
	require.Equal(t, domain.CodePasswordEqualsEmail, ve.Fields[0].Code)
	require.ErrorAs(t, e.svc.ResetPassword(ctx, token, "short", client), &ve)

	require.NoError(t, e.svc.ResetPassword(ctx, token, "brand new password", client), "the token survived the invalid attempts")
	require.ErrorIs(t, e.svc.ResetPassword(ctx, token, "another new password", client), domain.ErrInvalidToken, "single use")
	require.Zero(t, e.activeSessions(ana.ID), "every session is revoked")

	_, err := e.svc.Login(ctx, "ana@example.com", "old password here", client)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	_, err = e.svc.Login(ctx, "ana@example.com", "brand new password", client)
	require.NoError(t, err, "the email is now verified: the owner proved access to the inbox")
}

func TestResetPassword_Expired(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com", "old password here", true)
	token := e.resetLink("ana@example.com")
	e.clock.Add(time.Hour + time.Second)
	require.ErrorIs(t, e.svc.ResetPassword(context.Background(), token, "brand new password", client), domain.ErrInvalidToken)
}

func TestForgotPassword_NoEnumerationAndLimits(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "old password here", true)
	require.NoError(t, e.svc.ForgotPassword(ctx, "nobody@example.com", client))
	require.NoError(t, e.svc.ForgotPassword(ctx, "ANA@example.com", client))
	require.NoError(t, e.svc.ForgotPassword(ctx, "ana@example.com", client))
	require.Equal(t, [][2]string{{u.ID.String(), "es"}}, e.jobsOf(kindPasswordReset), "one pending job")
	require.Equal(t, []string{"nobody@example.com", "ana@example.com", "ana@example.com"}, e.limiter.seen[app.PolicyForgotEmail])

	e.limiter.reject = map[string]time.Duration{app.PolicyForgotEmail: time.Minute}
	var rl *domain.RateLimitedError
	require.ErrorAs(t, e.svc.ForgotPassword(ctx, "ana@example.com", client), &rl)
}
