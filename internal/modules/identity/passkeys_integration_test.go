//go:build integration

package identity_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/webauthn/webauthntest"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

const anaPassword = "correct horse battery"

// addPasskey gives u a new passkey made by key and returns it.
func (e *env) addPasskey(u domain.User, key *webauthntest.Authenticator) domain.Passkey {
	e.t.Helper()
	ctx := context.Background()
	a := app.Authenticated{UserID: u.ID}
	o, err := e.svc.StartPasskeyRegistration(ctx, a, anaPassword)
	require.NoError(e.t, err)
	answer, err := key.Create(o.Options)
	require.NoError(e.t, err)
	p, err := e.svc.AddPasskey(ctx, a, o.Token, answer, "")
	require.NoError(e.t, err)
	return p
}

// passkeyLogin signs in with key, without email nor password.
func (e *env) passkeyLogin(key *webauthntest.Authenticator) (app.LoginResult, error) {
	e.t.Helper()
	ctx := context.Background()
	o, err := e.svc.StartPasskeyLogin(ctx, "", client)
	require.NoError(e.t, err)
	answer, err := key.Get(o.Options)
	require.NoError(e.t, err)
	return e.svc.LoginPasskey(ctx, o.Token, answer, client)
}

func TestPasskeys_AddThenSignInWithoutPassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", anaPassword, true)
	a := app.Authenticated{UserID: u.ID}

	_, err := e.svc.StartPasskeyRegistration(ctx, a, "wrong password!!")
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)

	key := webauthntest.New(dashboard)
	p := e.addPasskey(u, key)
	require.Equal(t, domain.DefaultPasskeyName, p.Name)
	require.Len(t, e.jobsOf("identity.send_passkey_added"), 1)
	list, err := e.svc.ListPasskeys(ctx, a)
	require.NoError(t, err)
	require.Len(t, list, 1)

	// The same passkey cannot be added twice: the browser is told to exclude it.
	o, err := e.svc.StartPasskeyRegistration(ctx, a, anaPassword)
	require.NoError(t, err)
	require.Contains(t, string(o.Options), "excludeCredentials")

	res, err := e.passkeyLogin(key)
	require.NoError(t, err)
	require.Equal(t, u.ID, res.User.ID)
	require.NotEmpty(t, res.Token)
	in, ok, err := e.svc.Authenticate(ctx, res.Token)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, in.MFAEnabled, "a passkey counts as two steps for the companies that require them")

	// The ceremony works once.
	o, err = e.svc.StartPasskeyLogin(ctx, "", client)
	require.NoError(t, err)
	answer, err := key.Get(o.Options)
	require.NoError(t, err)
	_, err = e.svc.LoginPasskey(ctx, o.Token, answer, client)
	require.NoError(t, err)
	_, err = e.svc.LoginPasskey(ctx, o.Token, answer, client)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)

	renamed, err := e.svc.RenamePasskey(ctx, a, p.ID, " Teléfono ")
	require.NoError(t, err)
	require.Equal(t, "Teléfono", renamed.Name)
}

func TestPasskeys_SecondStepAfterThePassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", anaPassword, true)
	key := webauthntest.New(dashboard)
	e.addPasskey(u, key)

	res, err := e.svc.Login(ctx, u.Email, anaPassword, client)
	require.NoError(t, err)
	require.Equal(t, domain.ChallengeVerify, res.Mode, "a passkey turns the second step on")
	require.True(t, res.HasPasskey)
	require.False(t, res.HasApp)

	o, err := e.svc.StartPasskeyLogin(ctx, res.Challenge, client)
	require.NoError(t, err)
	require.Contains(t, string(o.Options), "allowCredentials")
	answer, err := key.Get(o.Options)
	require.NoError(t, err)
	c := client
	c.UserAgent, c.Remember = chromeMac, true
	done, err := e.svc.LoginMFAPasskey(ctx, res.Challenge, o.Token, answer, c)
	require.NoError(t, err)
	require.NotEmpty(t, done.Token)
	require.NotEmpty(t, done.DeviceToken, "the box works with a passkey too")

	// A passkey cannot answer a challenge of its owner that is gone.
	o, err = e.svc.StartPasskeyLogin(ctx, res.Challenge, client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired)
	require.Empty(t, o.Token)
}

func TestPasskeys_AnotherPersonsPasskeyNeverAnswers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := e.user("ana@example.com", anaPassword, true)
	bob := e.user("bob@example.com", anaPassword, true)
	anaKey, bobKey := webauthntest.New(dashboard), webauthntest.New(dashboard)
	anaPasskey := e.addPasskey(ana, anaKey)
	e.addPasskey(bob, bobKey)

	// Bob's second step with Ana's passkey.
	res, err := e.svc.Login(ctx, bob.Email, anaPassword, client)
	require.NoError(t, err)
	o, err := e.svc.StartPasskeyLogin(ctx, res.Challenge, client)
	require.NoError(t, err)
	answer, err := anaKey.Get(o.Options)
	require.NoError(t, err)
	_, err = e.svc.LoginMFAPasskey(ctx, res.Challenge, o.Token, answer, client)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)

	// Bob cannot rename, remove nor list Ana's.
	b := app.Authenticated{UserID: bob.ID}
	_, err = e.svc.RenamePasskey(ctx, b, anaPasskey.ID, "mine")
	require.ErrorIs(t, err, domain.ErrPasskeyNotFound)
	require.ErrorIs(t, e.svc.RemovePasskey(ctx, b, anaPasskey.ID, anaPassword), domain.ErrPasskeyNotFound)
	list, err := e.svc.ListPasskeys(ctx, b)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotEqual(t, anaPasskey.ID, list[0].ID)

	// A passkey that claims to be Ana's but is not stored.
	stranger := webauthntest.New(dashboard)
	stranger.UserHandle = ana.ID[:]
	_, err = e.passkeyLogin(stranger)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)
}

func TestPasskeys_RefusedAnswers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", anaPassword, true)
	a := app.Authenticated{UserID: u.ID}

	// Nobody unlocked the key: it does not count as two steps.
	unverified := webauthntest.New(dashboard)
	unverified.NoUserVerification = true
	o, err := e.svc.StartPasskeyRegistration(ctx, a, anaPassword)
	require.NoError(t, err)
	answer, err := unverified.Create(o.Options)
	require.NoError(t, err)
	_, err = e.svc.AddPasskey(ctx, a, o.Token, answer, "")
	require.ErrorIs(t, err, domain.ErrUserVerificationRequired)

	key := webauthntest.New(dashboard)
	key.Counting = true
	e.addPasskey(u, key)
	key.NoUserVerification = true
	_, err = e.passkeyLogin(key)
	require.ErrorIs(t, err, domain.ErrUserVerificationRequired)
	key.NoUserVerification = false

	// Another site's page.
	key.Origin = "https://evil.example"
	_, err = e.passkeyLogin(key)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)
	key.Origin = dashboard

	// A counter that goes back: possibly a copy. Refused, and the owner is warned.
	_, err = e.passkeyLogin(key)
	require.NoError(t, err)
	key.Count--
	_, err = e.passkeyLogin(key)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)
	require.Len(t, e.jobsOf("identity.send_passkey_rejected"), 1)

	// A token of another ceremony.
	reg, err := e.svc.StartPasskeyRegistration(ctx, a, anaPassword)
	require.NoError(t, err)
	login, err := e.svc.StartPasskeyLogin(ctx, "", client)
	require.NoError(t, err)
	answer, err = key.Get(login.Options)
	require.NoError(t, err)
	_, err = e.svc.LoginPasskey(ctx, reg.Token, answer, client)
	require.ErrorIs(t, err, domain.ErrPasskeyInvalid)
}

func TestPasskeys_CompanyRequirement(t *testing.T) {
	required := []uuid.UUID{uuid.New()}
	e := newEnv(t, func(d *app.Deps) {
		d.MFAPolicy = func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return required, nil }
	})
	ctx := context.Background()
	u := e.user("ana@example.com", anaPassword, true)
	a := app.Authenticated{UserID: u.ID}
	p := e.addPasskey(u, webauthntest.New(dashboard))

	// The password alone asks the passkey, not to set the app up.
	res, err := e.svc.Login(ctx, u.Email, anaPassword, client)
	require.NoError(t, err)
	require.Equal(t, domain.ChallengeVerify, res.Mode)

	// The last way to give the two steps stays.
	require.ErrorIs(t, e.svc.RemovePasskey(ctx, a, p.ID, anaPassword), domain.ErrLastFactor)
	second := e.addPasskey(u, webauthntest.New(dashboard))
	require.NoError(t, e.svc.RemovePasskey(ctx, a, p.ID, anaPassword))
	require.ErrorIs(t, e.svc.RemovePasskey(ctx, a, second.ID, anaPassword), domain.ErrLastFactor)

	// With a passkey the app can be turned off even though the company requires two steps.
	secret, _ := e.enable(u, anaPassword)
	require.NoError(t, e.svc.DisableMFA(ctx, a, anaPassword, e.code(secret), ""))
	st, err := e.svc.MFAStatus(ctx, a)
	require.NoError(t, err)
	require.False(t, st.Enabled)
	require.Equal(t, 1, st.Passkeys)

	// A reset by an admin removes the passkeys too.
	had, err := e.svc.ResetMFA(ctx, u.ID)
	require.NoError(t, err)
	require.True(t, had)
	require.Equal(t, 0, e.count(`SELECT count(*) FROM user_passkeys WHERE user_id = $1`, u.ID))
}

func TestPasskeys_SameSignatureTwiceAtOnceOpensOneSession(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", anaPassword, true)
	key := webauthntest.New(dashboard)
	key.Counting, key.Count = true, 1
	e.addPasskey(u, key)

	// Two ceremonies answered with the same counter (a copied key racing the real one).
	tokens, answers := make([]string, 2), make([][]byte, 2)
	for i := range 2 {
		o, err := e.svc.StartPasskeyLogin(ctx, "", client)
		require.NoError(t, err)
		key.Count = 5
		answers[i], err = key.Get(o.Options)
		require.NoError(t, err)
		tokens[i] = o.Token
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { _, errs[i] = e.svc.LoginPasskey(ctx, tokens[i], answers[i], client) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			require.ErrorIs(t, err, domain.ErrPasskeyInvalid)
		}
	}
	require.Equal(t, 1, ok)
}
