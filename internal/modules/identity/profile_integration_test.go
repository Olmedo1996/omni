//go:build integration

package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

func ptr[T any](v T) *T { return &v }

// login returns the authenticated session of a new login.
func (e *env) login(email, password string) app.Authenticated {
	e.t.Helper()
	res, err := e.svc.Login(context.Background(), email, password, client)
	require.NoError(e.t, err)
	return app.Authenticated{UserID: res.User.ID, SessionID: res.SessionID}
}

func TestUpdateProfile(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "ana original password", true)

	u, err := e.svc.UpdateProfile(ctx, ana.ID, app.ProfileChanges{DisplayName: ptr("  Ana María "), Locale: ptr("en"), TimeZone: ptr("America/Asuncion")})
	require.NoError(t, err)
	require.Equal(t, "Ana María", u.DisplayName)
	require.Equal(t, "en", u.Locale)
	require.Equal(t, "America/Asuncion", u.TimeZone)

	u, err = e.svc.UpdateProfile(ctx, ana.ID, app.ProfileChanges{Locale: ptr("es")})
	require.NoError(t, err)
	require.Equal(t, "Ana María", u.DisplayName, "absent fields keep their value")

	_, err = e.svc.UpdateProfile(ctx, ana.ID, app.ProfileChanges{DisplayName: ptr(" "), Locale: ptr("fr"), TimeZone: ptr("Mars/Olympus")})
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 3)
}

// Spec 0003 §4: changing the password revokes the other sessions; the current one stays.
func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "ana original password", true)
	current := e.login("ana@example.com", "ana original password")
	e.login("ana@example.com", "ana original password")
	e.login("ana@example.com", "ana original password")

	var ve *domain.ValidationError
	require.ErrorAs(t, e.svc.ChangePassword(ctx, current, "wrong password here", "brand new password"), &ve)
	require.Equal(t, domain.FieldError{Field: "current_password", Code: domain.CodeInvalidPassword}, ve.Fields[0])
	require.ErrorAs(t, e.svc.ChangePassword(ctx, current, "ana original password", "ana@example.com"), &ve)
	require.Equal(t, "new_password", ve.Fields[0].Field)
	require.Equal(t, 3, e.activeSessions(ana.ID))

	require.NoError(t, e.svc.ChangePassword(ctx, current, "ana original password", "brand new password"))
	list, err := e.svc.ListSessions(ctx, current)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, current.SessionID, list[0].ID)
	require.True(t, list[0].Current)

	_, err = e.svc.Login(ctx, "ana@example.com", "brand new password", client)
	require.NoError(t, err)

	e.limiter.reject = map[string]time.Duration{app.PolicyChangePassword: time.Minute}
	var rl *domain.RateLimitedError
	require.ErrorAs(t, e.svc.ChangePassword(ctx, current, "brand new password", "another new password"), &rl)
	for _, v := range e.limiter.seen[app.PolicyChangePassword] {
		require.Equal(t, ana.ID.String(), v, "limited per user")
	}
}

// Spec 0003 §4 and §11 "Aislamiento entre usuarios": a session of another user is a 404
// and stays active.
func TestSessions_ListAndRevoke(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "ana original password", true)
	bob := e.user("bob@example.com", "bob original password", true)
	a1 := e.login("ana@example.com", "ana original password")
	a2 := e.login("ana@example.com", "ana original password")
	b1 := e.login("bob@example.com", "bob original password")

	list, err := e.svc.ListSessions(ctx, a1)
	require.NoError(t, err)
	require.Len(t, list, 2)
	for _, s := range list {
		require.Equal(t, s.ID == a1.SessionID, s.Current)
		require.Equal(t, "Firefox", s.UserAgent)
		require.Equal(t, "203.0.113.7", s.IP.String())
	}

	require.ErrorIs(t, e.svc.RevokeSession(ctx, a1, b1.SessionID), domain.ErrSessionNotFound)
	require.ErrorIs(t, e.svc.RevokeSession(ctx, a1, uuid.New()), domain.ErrSessionNotFound)
	require.Equal(t, 1, e.activeSessions(bob.ID))

	require.NoError(t, e.svc.RevokeSession(ctx, a1, a2.SessionID))
	require.ErrorIs(t, e.svc.RevokeSession(ctx, a1, a2.SessionID), domain.ErrSessionNotFound, "already revoked")

	e.login("ana@example.com", "ana original password")
	require.NoError(t, e.svc.RevokeOtherSessions(ctx, a1, ""))
	list, err = e.svc.ListSessions(ctx, a1)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, 1, e.activeSessions(bob.ID))
}

// Spec 0003 §8: sessions revoked or expired more than 30 days ago and tokens expired or
// used more than 7 days ago are deleted.
func TestCleanup(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "ana original password", false)
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es"))
	require.NoError(t, e.svc.SendEmail(ctx, app.EmailVerification, u.ID, "es")) // spends the first

	s, tk, err := e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.Zero(t, s)
	require.Zero(t, tk)

	e.clock.Add(7*24*time.Hour + time.Minute)
	_, tk, err = e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, tk, "the spent token, used more than 7 days ago")

	e.clock.Add(24 * time.Hour)
	_, tk, err = e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, tk, "the other one expired more than 7 days ago")
}

func TestCleanup_Sessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "ana original password", true)
	a := e.login("ana@example.com", "ana original password")
	e.login("ana@example.com", "ana original password")
	require.NoError(t, e.svc.Logout(ctx, a))

	e.clock.Add(30*24*time.Hour + time.Minute)
	s, _, err := e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, s, "revoked 30 days ago; the other is only idle-expired for 23 days")

	e.clock.Add(7 * 24 * time.Hour)
	s, _, err = e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, s)
	require.Zero(t, e.count(`SELECT count(*) FROM sessions`))
}
