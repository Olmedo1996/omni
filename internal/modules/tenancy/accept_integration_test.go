//go:build integration

package tenancy_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type previewBody struct {
	TenantName   string `json:"tenant_name"`
	InviterName  string `json:"inviter_name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	AccountState string `json:"account_state"`
}

// linkToken gives an invitation a link token as the worker does (without email) and
// returns it.
func (tm team) linkToken(invitationID uuid.UUID) string {
	tm.e.T.Helper()
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	tok := base64.RawURLEncoding.EncodeToString(append(tm.id[:], secret...))
	h := sha256.Sum256([]byte(tok))
	tm.e.Exec(`UPDATE invitations SET token_hash = $1, last_sent_at = now() WHERE id = $2`, h[:], invitationID)
	return tok
}

func tokenBody(tok string) string { return `{"token":"` + tok + `"}` }

func (tm team) preview(tok string) previewBody {
	tm.e.T.Helper()
	return testkit.Decode[previewBody](tm.e.T, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/preview", tokenBody(tok)), http.StatusOK)
}

func acceptNewBody(tok, name string) string {
	return `{"token":"` + tok + `","display_name":"` + name + `","password":"` + password + `"}`
}

// Acceptance criterion: a person without an account accepts with the link of the email,
// with sign-up disabled, and then logs in to the company.
func TestAcceptNew_NewAccountFromTheEmailLink(t *testing.T) {
	tm := newTeam(t)
	tm.e.Cfg.Auth.SignupEnabled = false
	tm.e.Build()
	mp := tm.e.WithMailpit()
	tm.invite("zoe@example.com", "supervisor")
	tok := tokenOf(t, mp.WaitFor(t, 1)[0].Text)

	require.Equal(t, previewBody{TenantName: "Acme", InviterName: "ana", Email: "zoe@example.com", Role: "supervisor", AccountState: "none"}, tm.preview(tok))

	anon := tm.e.Anon()
	rec := anon.Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "Zoe"))
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Empty(t, rec.Header().Values("Set-Cookie"), "no session: the page leads to the login")

	// One use only.
	require.Equal(t, "invalid_token", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/preview", tokenBody(tok)), http.StatusBadRequest))
	require.Equal(t, "invalid_token", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "Zoe")), http.StatusBadRequest))

	zoe := tm.e.Login("zoe@example.com")
	mine := testkit.Decode[myTenants](t, zoe.Do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Len(t, mine.Items, 1)
	require.Equal(t, tm.id, mine.Items[0].ID)
	require.Equal(t, "supervisor", mine.Items[0].Role)
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE email = 'zoe@example.com' AND email_verified_at IS NOT NULL AND display_name = 'Zoe'`))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM invitations WHERE accepted_by = $1`, zoe.UserID))

	logs := tm.e.Logs.String()
	require.Contains(t, logs, "tenant.invitation_accepted")
	require.NotContains(t, logs, tok)
	require.NotContains(t, logs, "zoe@example.com")
}

// An unconfirmed account (someone signed up with that email) is claimed: the link proved
// the inbox. The new password replaces the old one and the account is confirmed.
func TestAcceptNew_ClaimsUnconfirmedAccount(t *testing.T) {
	tm := newTeam(t)
	rec := tm.e.Anon().Do(http.MethodPost, "/api/v1/auth/signup", `{"email":"zoe@example.com","display_name":"Squatter","password":"another long password"}`)
	require.Equal(t, http.StatusAccepted, rec.Code, rec.Body.String())
	inv := tm.invite("zoe@example.com", "agent")
	tok := tm.linkToken(inv.ID)
	require.Equal(t, "unverified", tm.preview(tok).AccountState)

	// Claiming keeps the language of the account (spec 0006 §4).
	browser := tm.e.Anon()
	browser.Language = "en"
	require.Equal(t, http.StatusNoContent, browser.Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "Zoe")).Code)
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE email = 'zoe@example.com' AND locale = 'es'`))
	zoe := tm.e.Login("zoe@example.com") // with the new password
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM memberships WHERE user_id = $1 AND tenant_id = $2 AND role = 'agent'`, zoe.UserID, tm.id))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE id = $1 AND email_verified_at IS NOT NULL`, zoe.UserID))
}

// Spec 0006 §4: the new account speaks the language the person was seeing; the company's
// when the browser asks for neither es nor en.
func TestAcceptNew_LocaleOfTheNewAccount(t *testing.T) {
	for _, c := range []struct{ name, company, header, want string }{
		{"english browser", "es", "en-US,en;q=0.9", "en"},
		{"spanish browser", "en", "es-AR", "es"},
		{"no header", "en", "", "en"},
		{"unsupported language", "en", "fr-FR", "en"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm := newTeam(t)
			tm.e.Exec(`UPDATE tenants SET default_locale = $1 WHERE id = $2`, c.company, tm.id)
			tok := tm.linkToken(tm.invite("zoe@example.com", "agent").ID)

			zoe := tm.e.Anon()
			zoe.Language = c.header
			rec := zoe.Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "Zoe"))
			require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
			require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE email = 'zoe@example.com' AND locale = $1`, c.want))
		})
	}
}

// A confirmed account must log in and accept: 409 and the invitation stays open.
func TestAcceptNew_ConfirmedAccountKeepsInvitationOpen(t *testing.T) {
	tm := newTeam(t)
	tm.e.User("zoe@example.com")
	inv := tm.invite("zoe@example.com", "agent")
	tok := tm.linkToken(inv.ID)
	require.Equal(t, "verified", tm.preview(tok).AccountState)

	require.Equal(t, "account_exists", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "Zoe")), http.StatusConflict))
	require.Equal(t, "pending", tm.invitations()[0].Status)

	// Weak password: 422 and still open.
	rec := tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/accept-new", `{"token":"`+tok+`","display_name":"Zoe","password":"short"}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Len(t, tm.invitations(), 1)
}

func TestAccept_WithSessionJoinsAndActivates(t *testing.T) {
	tm := newTeam(t)
	tm.e.User("zoe@example.com")
	zoe := tm.e.Login("zoe@example.com")
	inv := tm.invite("ZOE@example.com", "supervisor")
	tok := tm.linkToken(inv.ID)

	got := testkit.Decode[activeTenant](t, zoe.Do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)), http.StatusOK)
	require.Equal(t, activeTenant{ID: tm.id, Name: "Acme", Role: "supervisor"}, got)
	require.Equal(t, http.StatusOK, zoe.Do(http.MethodGet, "/api/v1/tenant", "").Code, "the company is now active")
	require.Equal(t, "invalid_token", testkit.Code(t, zoe.Do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)), http.StatusBadRequest))

	// CSRF: accepting with a session needs the token, not only the origin.
	zoe.CSRF = ""
	require.Equal(t, http.StatusForbidden, zoe.Do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)).Code)
}

func TestAccept_ExistingMemberKeepsRole(t *testing.T) {
	tm := newTeam(t)
	zid := tm.e.User("zoe@example.com")
	inv := tm.invite("zoe@example.com", "agent")
	tok := tm.linkToken(inv.ID)
	tm.e.Exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'admin')`, tm.id, zid)

	got := testkit.Decode[activeTenant](t, tm.e.Login("zoe@example.com").Do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)), http.StatusOK)
	require.Equal(t, "admin", got.Role)
}

func TestAccept_OtherEmailIsRejectedAndInvitationStaysOpen(t *testing.T) {
	tm := newTeam(t)
	tm.e.User("max@example.com")
	inv := tm.invite("zoe@example.com", "agent")
	tok := tm.linkToken(inv.ID)

	mx := tm.e.Login("max@example.com")
	require.Equal(t, "invitation_email_mismatch", testkit.Code(t, mx.Do(http.MethodPost, "/api/v1/invitations/accept", tokenBody(tok)), http.StatusForbidden))
	require.Equal(t, 0, tm.e.Count(`SELECT count(*) FROM memberships WHERE user_id = $1`, mx.UserID))
	require.Equal(t, "pending", tm.invitations()[0].Status)
	require.Equal(t, "zoe@example.com", tm.preview(tok).Email)
}

// Every unusable token gets the same 400 invalid_token.
func TestInvitationToken_InvalidIsUniform(t *testing.T) {
	tm := newTeam(t)
	revoked := tm.invite("rev@example.com", "agent")
	revokedTok := tm.linkToken(revoked.ID)
	require.Equal(t, http.StatusNoContent, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/invitations/"+revoked.ID.String(), "").Code)
	expired := tm.invite("exp@example.com", "agent")
	expiredTok := tm.linkToken(expired.ID)
	tm.e.Exec(`UPDATE invitations SET expires_at = now() - interval '1 second' WHERE id = $1`, expired.ID)
	open := tm.invite("open@example.com", "agent")
	openTok := tm.linkToken(open.ID)
	otherCompany := tm.e.Company("Other", nil)
	moved := base64.RawURLEncoding.EncodeToString(append(otherCompany[:], mustDecode(t, openTok)[16:]...))

	for name, tok := range map[string]string{
		"garbage": "nope", "empty": "", "padded": openTok + "=", "other company": moved,
		"revoked": revokedTok, "expired": expiredTok, "nil company": base64.RawURLEncoding.EncodeToString(make([]byte, 48)),
		"unknown": strings.Repeat("A", 64),
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, "invalid_token", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/preview", tokenBody(tok)), http.StatusBadRequest))
			require.Equal(t, "invalid_token", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody(tok, "X")), http.StatusBadRequest))
		})
	}
}

func mustDecode(t *testing.T, tok string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(tok)
	require.NoError(t, err)
	return b
}

// Spec 0004 §7: 20 requests to /invitations/* every 15 minutes per IP.
func TestInvitationToken_RateLimitPerIP(t *testing.T) {
	tm := newTeam(t)
	tm.e.WithValkey()
	for range 20 {
		require.Equal(t, http.StatusBadRequest, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/preview", tokenBody("nope")).Code)
	}
	require.Equal(t, "rate_limited", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/accept-new", acceptNewBody("nope", "X")), http.StatusTooManyRequests))
}
