//go:build integration

package identity_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

const chromeMac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

// remember signs u in with the code and asks to remember the browser; it returns the
// cookie's secret and the session.
func (e *env) remember(u domain.User, password string, secret []byte) (string, app.Authenticated) {
	e.t.Helper()
	ctx := context.Background()
	res, err := e.svc.Login(ctx, u.Email, password, client)
	require.NoError(e.t, err)
	require.NotEmpty(e.t, res.Challenge)
	c := client
	c.UserAgent, c.Remember = chromeMac, true
	done, err := e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", c)
	require.NoError(e.t, err)
	require.NotEmpty(e.t, done.DeviceToken)
	e.clock.Add(domain.TOTPStep)
	return done.DeviceToken, app.Authenticated{UserID: u.ID, SessionID: done.SessionID}
}

func withDevice(token string) app.Client {
	c := client
	c.Device = token
	return c
}

func TestDevices_RememberedBrowserSkipsTheCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	// Without the box ticked nothing is remembered.
	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	done, err := e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", client)
	require.NoError(t, err)
	require.Empty(t, done.DeviceToken)
	e.clock.Add(domain.TOTPStep)

	token, a := e.remember(u, "correct horse battery", secret)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, u.ID))

	// The same browser: the password alone opens a session.
	in, err := e.svc.Login(ctx, u.Email, "correct horse battery", withDevice(token))
	require.NoError(t, err)
	require.Empty(t, in.Challenge)
	require.NotEmpty(t, in.Token)
	require.True(t, in.TrustedDevice)

	// Another browser, a wrong password or an unknown cookie still ask for the code.
	other, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.NotEmpty(t, other.Challenge)
	_, err = e.svc.Login(ctx, u.Email, "wrong password!!", withDevice(token))
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	bad, err := e.svc.Login(ctx, u.Email, "correct horse battery", withDevice("not-a-device"))
	require.NoError(t, err)
	require.NotEmpty(t, bad.Challenge)
	require.True(t, bad.ForgetDevice, "the browser loses a cookie that does not count")

	list, err := e.svc.ListDevices(ctx, a, token)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "Chrome · macOS", list[0].Label)
	require.True(t, list[0].Current)
	require.NotNil(t, list[0].LastUsedAt)
	require.WithinDuration(t, e.clock.Now().Add(domain.TrustedDeviceTTL), list[0].ExpiresAt, domain.TrustedDeviceTTL/30)

	// 30 days later the code comes back, and the cleanup removes the row.
	e.clock.Add(domain.TrustedDeviceTTL)
	late, err := e.svc.Login(ctx, u.Email, "correct horse battery", withDevice(token))
	require.NoError(t, err)
	require.NotEmpty(t, late.Challenge)
	_, _, err = e.svc.Cleanup(ctx)
	require.NoError(t, err)
	require.Equal(t, 0, e.count(`SELECT count(*) FROM trusted_devices`))
}

func TestDevices_AnotherPersonsCookieDoesNothing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "correct horse battery", true)
	beto := e.user("beto@example.com", "staple battery horse", true)
	anaSecret, _ := e.enable(ana, "correct horse battery")
	e.enable(beto, "staple battery horse")
	token, _ := e.remember(ana, "correct horse battery", anaSecret)

	res, err := e.svc.Login(ctx, beto.Email, "staple battery horse", withDevice(token))
	require.NoError(t, err)
	require.NotEmpty(t, res.Challenge, "Ana's device never skips Beto's code")
}

func TestDevices_ForgottenOnSecurityChanges(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	stillTrusted := func(token string) bool {
		res, err := e.svc.Login(ctx, u.Email, "correct horse battery", withDevice(token))
		require.NoError(t, err)
		return res.Challenge == ""
	}

	// Closing the other sessions keeps this browser and forgets the others.
	here, a := e.remember(u, "correct horse battery", secret)
	there, _ := e.remember(u, "correct horse battery", secret)
	require.NoError(t, e.svc.RevokeOtherSessions(ctx, a, here))
	require.True(t, stillTrusted(here))
	require.False(t, stillTrusted(there))

	// Forgetting one, this browser's: the cookie goes too.
	list, err := e.svc.ListDevices(ctx, a, here)
	require.NoError(t, err)
	require.Len(t, list, 1)
	current, err := e.svc.ForgetDevice(ctx, a, list[0].ID, here)
	require.NoError(t, err)
	require.True(t, current)
	require.False(t, stillTrusted(here))
	_, err = e.svc.ForgetDevice(ctx, a, list[0].ID, here)
	require.ErrorIs(t, err, domain.ErrDeviceNotFound)

	// Forgetting all.
	one, a := e.remember(u, "correct horse battery", secret)
	require.NoError(t, e.svc.ForgetDevices(ctx, a))
	require.False(t, stillTrusted(one))

	// A new password.
	two, a := e.remember(u, "correct horse battery", secret)
	require.NoError(t, e.svc.ChangePassword(ctx, a, "correct horse battery", "brand new password here"))
	require.NoError(t, e.svc.ChangePassword(ctx, a, "brand new password here", "correct horse battery"))
	require.False(t, stillTrusted(two))

	// Two-step sign-in reset by an admin.
	three, _ := e.remember(u, "correct horse battery", secret)
	had, err := e.svc.ResetMFA(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, had)
	require.Equal(t, 0, e.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, u.ID))
	_ = three
}

func TestDevices_KeepsTheNewestTen(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	first, _ := e.remember(u, "correct horse battery", secret)
	for range domain.MaxTrustedDevices {
		e.remember(u, "correct horse battery", secret)
	}
	require.Equal(t, domain.MaxTrustedDevices, e.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, u.ID))
	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", withDevice(first))
	require.NoError(t, err)
	require.NotEmpty(t, res.Challenge, "the oldest went to make room")
}

func TestDevices_OnePersonsListNeverShowsAnother(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", "correct horse battery", true)
	beto := e.user("beto@example.com", "staple battery horse", true)
	anaSecret, _ := e.enable(ana, "correct horse battery")
	betoSecret, _ := e.enable(beto, "staple battery horse")
	anaToken, _ := e.remember(ana, "correct horse battery", anaSecret)
	_, b := e.remember(beto, "staple battery horse", betoSecret)

	list, err := e.svc.ListDevices(ctx, b, anaToken)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.False(t, list[0].Current, "Ana's cookie is not Beto's device")

	var anaDevice uuid.UUID
	require.NoError(t, e.db.Pool.QueryRow(ctx, `SELECT id FROM trusted_devices WHERE user_id = $1`, ana.ID).Scan(&anaDevice))
	_, err = e.svc.ForgetDevice(ctx, b, anaDevice, "")
	require.ErrorIs(t, err, domain.ErrDeviceNotFound)
	require.NoError(t, e.svc.ForgetDevices(ctx, b))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, ana.ID))
}

func TestDevices_SimultaneousRemembersKeepTheLimit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")
	for range domain.MaxTrustedDevices - 1 {
		e.remember(u, "correct horse battery", secret)
	}
	// Five second steps at once, each with its own challenge and the same code.
	challenges := make([]string, 5)
	for i := range challenges {
		res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
		require.NoError(t, err)
		challenges[i] = res.Challenge
	}
	code := e.code(secret)
	var wg sync.WaitGroup
	for _, ch := range challenges {
		wg.Go(func() {
			c := client
			c.Remember = true
			_, _ = e.svc.LoginMFA(ctx, ch, code, "", c)
		})
	}
	wg.Wait()
	require.LessOrEqual(t, e.count(`SELECT count(*) FROM trusted_devices WHERE user_id = $1`, u.ID), domain.MaxTrustedDevices)
}
