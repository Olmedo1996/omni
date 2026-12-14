//go:build integration

package identity_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

var client = app.Client{UserAgent: "Firefox", IP: netip.MustParseAddr("203.0.113.7")}

func TestLogin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "correct horse battery", true)

	res, err := e.svc.Login(ctx, " ANA@example.com ", "correct horse battery", client)
	require.NoError(t, err)
	require.Equal(t, ana.ID, res.User.ID)
	require.NotEmpty(t, res.Token)
	require.Equal(t, 1, e.activeSessions(ana.ID))
	require.Equal(t, []string{"ana@example.com"}, e.limiter.seen[app.PolicyLoginEmail], "limited by normalized email")
	require.Equal(t, []string{"203.0.113.7"}, e.limiter.seen[app.PolicyLoginIP])

	// The session token authenticates; the stored value is only its hash.
	got, ok, err := e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, ana.ID, got.UserID)
	require.Equal(t, res.SessionID, got.SessionID)
	require.Equal(t, "local", got.AuthMethod, "a password login is a local session (spec 0022)")
	require.True(t, got.AuthTenantID == [16]byte{}, "no company signed this session in")
	require.False(t, got.AuthenticatedAt.IsZero())
	require.Zero(t, e.count(`SELECT count(*) FROM sessions WHERE token_hash = $1`, []byte(res.Token)))

	// A new login is a new session, never a reused one.
	res2, err := e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	require.NotEqual(t, res.SessionID, res2.SessionID)
	require.Equal(t, 2, e.activeSessions(ana.ID))
}

func TestLogin_Failures(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "correct horse battery", true)
	bob := e.user("bob@example.com", "correct horse battery", false)

	_, err := e.svc.Login(ctx, "ana@example.com", "wrong horse battery", client)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	_, err = e.svc.Login(ctx, "nobody@example.com", "correct horse battery", client)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials, "same error for an unknown email")
	_, err = e.svc.Login(ctx, "bob@example.com", "wrong horse battery", client)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials, "unverified + wrong password reveals nothing")
	_, err = e.svc.Login(ctx, "bob@example.com", "correct horse battery", client)
	require.ErrorIs(t, err, domain.ErrEmailNotVerified)
	require.Zero(t, e.activeSessions(bob.ID))

	var ve *domain.ValidationError
	_, err = e.svc.Login(ctx, "", "", client)
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 2)
}

func TestLogin_RateLimited(t *testing.T) {
	e := newEnv(t)
	e.limiter.reject = map[string]time.Duration{app.PolicyLoginIP: 90 * time.Second}
	e.user("ana@example.com", "correct horse battery", true)
	_, err := e.svc.Login(context.Background(), "ana@example.com", "correct horse battery", client)
	var rl *domain.RateLimitedError
	require.ErrorAs(t, err, &rl)
	require.Equal(t, 90*time.Second, rl.RetryAfter)
}

// A hash made with older (weaker) parameters is replaced on login, without changing
// password_changed_at, and the new one still verifies.
func TestLogin_RehashesOldParameters(t *testing.T) {
	e := newEnv(t)
	old := crypto.HashWith("correct horse battery", crypto.Params{Memory: 8 * 1024, Time: 1, Threads: 1})
	ana := e.userWithHash("ana@example.com", old, true)

	_, err := e.svc.Login(context.Background(), "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	var hash string
	var changed time.Time
	require.NoError(t, e.db.Pool.QueryRow(context.Background(),
		`SELECT password_hash, password_changed_at FROM auth_identities WHERE user_id = $1`, ana.ID).Scan(&hash, &changed))
	require.NotEqual(t, old, hash)
	require.Contains(t, hash, "m=19456,t=2,p=1")
	require.True(t, changed.Equal(t0))
	_, err = e.svc.Login(context.Background(), "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
}

// Spec 0003 §5: 7 days without use or 30 days after the login; last_seen_at is written
// at most once a minute.
func TestAuthenticate_ExpiryAndTouch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "correct horse battery", true)
	res, err := e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	lastSeen := func() time.Time {
		var ts time.Time
		require.NoError(t, e.db.Pool.QueryRow(ctx, `SELECT last_seen_at FROM sessions WHERE id = $1`, res.SessionID).Scan(&ts))
		return ts
	}

	e.clock.Add(30 * time.Second)
	_, ok, err := e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, lastSeen().Equal(t0), "not written within the minute")

	for range 4 { // used every 6 days: still active after 24 days
		e.clock.Add(6 * 24 * time.Hour)
		_, ok, err = e.svc.Authenticate(ctx, res.Token)
		require.NoError(t, err)
		require.True(t, ok)
	}
	require.True(t, lastSeen().Equal(e.clock.Now()))

	e.clock.Add(6*24*time.Hour + time.Minute) // 30 days and a minute since the login
	_, ok, err = e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.False(t, ok, "maximum age")

	res, err = e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	e.clock.Add(7*24*time.Hour + time.Second)
	_, ok, err = e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.False(t, ok, "idle for 7 days")

	_, ok, err = e.svc.Authenticate(ctx, "not-a-token")
	require.NoError(t, err)
	require.False(t, ok)
	_ = ana
}

func TestLogout_IsIdempotent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "correct horse battery", true)
	res, err := e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	a, _, err := e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.NoError(t, e.svc.Logout(ctx, a))
	require.NoError(t, e.svc.Logout(ctx, a))
	_, ok, err := e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestEnsureDevUser(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, err := e.svc.EnsureDevUser(ctx)
	require.NoError(t, err)
	require.True(t, u.EmailVerified)
	again, err := e.svc.EnsureDevUser(ctx)
	require.NoError(t, err)
	require.Equal(t, u.ID, again.ID)
	_, err = e.svc.Login(ctx, app.DevUserEmail, "omni-dev-password", client)
	require.NoError(t, err)
}

// Spec 0003 §10: security logs carry ids and an HMAC of the IP, never the email, the
// password, the token or the IP itself.
func TestLogin_LogsWithoutPII(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "correct horse battery", true)
	res, err := e.svc.Login(ctx, "ana@example.com", "correct horse battery", client)
	require.NoError(t, err)
	_, _ = e.svc.Login(ctx, "ana@example.com", "wrong horse battery", client)
	_, _ = e.svc.Login(ctx, "nobody@example.com", "whatever-password", client)
	logs := e.logs.String()
	require.Contains(t, logs, `"event":"login"`)
	require.Contains(t, logs, `"ip_hmac"`)
	for _, secret := range []string{"ana@example.com", "nobody@example.com", "horse", "whatever-password", res.Token, "203.0.113.7"} {
		require.NotContains(t, logs, secret)
	}
}
