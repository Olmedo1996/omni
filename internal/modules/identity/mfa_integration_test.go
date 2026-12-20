//go:build integration

package identity_test

import (
	"context"
	"encoding/base32"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)



// secretOf reads the secret of a setup the way an authenticator app does: from the link.
func secretOf(t *testing.T, s domain.MFASetup) []byte {
	t.Helper()
	u, err := url.Parse(s.OTPAuthURL)
	require.NoError(t, err)
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(u.Query().Get("secret"))
	require.NoError(t, err)
	return secret
}

func (e *env) code(secret []byte) string {
	return domain.TOTPCode(secret, domain.TOTPStepAt(e.clock.Now()))
}

// enable turns two-step sign-in on for u through the profile and returns the secret and
// the backup codes. The clock moves one step so the next code is a new one.
func (e *env) enable(u domain.User, password string) ([]byte, []string) {
	e.t.Helper()
	ctx := context.Background()
	login, err := e.svc.Login(ctx, u.Email, password, client)
	require.NoError(e.t, err)
	a := app.Authenticated{UserID: u.ID, SessionID: login.SessionID}
	setup, err := e.svc.StartMFA(ctx, a, password)
	require.NoError(e.t, err)
	require.Contains(e.t, setup.QRSVG, "<svg")
	secret := secretOf(e.t, setup)
	codes, err := e.svc.VerifyMFA(ctx, a, e.code(secret))
	require.NoError(e.t, err)
	require.Len(e.t, codes, domain.BackupCodeCount)
	e.clock.Add(domain.TOTPStep)
	return secret, codes
}

func TestMFA_EnableThenLoginNeedsTheCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")
	require.Len(t, e.jobsOf("identity.send_mfa_enabled"), 1)

	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.NotEmpty(t, res.Challenge)
	require.Equal(t, domain.ChallengeVerify, res.Mode)
	require.Empty(t, res.Token, "no session before the second step")

	_, err = e.svc.LoginMFA(ctx, res.Challenge, "000000", "", client)
	require.ErrorIs(t, err, domain.ErrInvalidMFACode)

	code := e.code(secret)
	done, err := e.svc.LoginMFA(ctx, res.Challenge, code, "", client)
	require.NoError(t, err)
	require.NotEmpty(t, done.Token)
	require.Equal(t, u.ID, done.User.ID)

	// The challenge was consumed, and the same code does not work twice.
	_, err = e.svc.LoginMFA(ctx, res.Challenge, code, "", client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired)
	again, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	_, err = e.svc.LoginMFA(ctx, again.Challenge, code, "", client)
	require.ErrorIs(t, err, domain.ErrInvalidMFACode)

	st, err := e.svc.MFAStatus(ctx, app.Authenticated{UserID: u.ID})
	require.NoError(t, err)
	require.True(t, st.Enabled)
	require.Equal(t, domain.BackupCodeCount, st.BackupCodesLeft)
}

func TestMFA_VerifyClosesTheOtherSessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	_, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	e.enable(u, "correct horse battery")
	require.Equal(t, 1, e.activeSessions(u.ID), "only the session that turned it on stays")
}

func TestMFA_BackupCodeWorksOnce(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	_, codes := e.enable(u, "correct horse battery")

	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	_, err = e.svc.LoginMFA(ctx, res.Challenge, "", codes[0], client)
	require.NoError(t, err)
	require.Len(t, e.jobsOf("identity.send_mfa_backup_code_used"), 1)

	res, err = e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	_, err = e.svc.LoginMFA(ctx, res.Challenge, "", codes[0], client)
	require.ErrorIs(t, err, domain.ErrInvalidMFACode)
	st, err := e.svc.MFAStatus(ctx, app.Authenticated{UserID: u.ID})
	require.NoError(t, err)
	require.Equal(t, domain.BackupCodeCount-1, st.BackupCodesLeft)
}

func TestMFA_ChallengeEndsAfterFiveTriesAndWhenItExpires(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	for range domain.ChallengeMaxAttempts {
		_, err = e.svc.LoginMFA(ctx, res.Challenge, "000000", "", client)
		require.ErrorIs(t, err, domain.ErrInvalidMFACode)
	}
	_, err = e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired, "a right code after five wrong ones does not count")

	res, err = e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	e.clock.Add(domain.ChallengeTTL + time.Second)
	_, err = e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired)
}

func TestMFA_PasswordChangeKillsTheChallenge(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.NoError(t, e.deps.Tx.WithoutTenant(ctx, "test", func(ctx context.Context) error {
		return e.deps.Identities.SetPassword(ctx, u.ID, crypto.HashWith("another good password", crypto.DefaultParams), e.clock.Now())
	}))
	_, err = e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired)
	require.Equal(t, 0, e.activeSessions(u.ID)-1, "no new session")
}

func TestMFA_DisableNeedsPasswordAndCodeAndIsBlockedByACompany(t *testing.T) {
	required := []uuid.UUID{}
	e := newEnv(t, func(d *app.Deps) {
		d.MFAPolicy = func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return required, nil }
	})
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, codes := e.enable(u, "correct horse battery")
	a := app.Authenticated{UserID: u.ID}

	require.ErrorIs(t, e.svc.DisableMFA(ctx, a, "wrong password!!", e.code(secret), ""), domain.ErrInvalidCredentials)
	require.ErrorIs(t, e.svc.DisableMFA(ctx, a, "correct horse battery", "000000", ""), domain.ErrInvalidMFACode)

	required = []uuid.UUID{uuid.New()}
	require.ErrorIs(t, e.svc.DisableMFA(ctx, a, "correct horse battery", e.code(secret), ""), domain.ErrMFARequiredByTenant)

	required = nil
	require.NoError(t, e.svc.DisableMFA(ctx, a, "correct horse battery", "", codes[1]))
	require.Len(t, e.jobsOf("identity.send_mfa_disabled"), 1)
	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.Empty(t, res.Challenge, "off again: the password opens a session")
	require.NotEmpty(t, res.Token)
}

func TestMFA_CompanyRequirementSetsTheAppUpDuringLogin(t *testing.T) {
	e := newEnv(t, func(d *app.Deps) {
		d.MFAPolicy = func(context.Context, uuid.UUID) ([]uuid.UUID, error) { return []uuid.UUID{uuid.New()}, nil }
	})
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)

	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.Equal(t, domain.ChallengeEnroll, res.Mode)
	require.Empty(t, res.Token)

	setup, err := e.svc.StartMFAEnrollment(ctx, res.Challenge, client)
	require.NoError(t, err)
	done, err := e.svc.LoginMFA(ctx, res.Challenge, e.code(secretOf(t, setup)), "", client)
	require.NoError(t, err)
	require.NotEmpty(t, done.Token)
	require.Len(t, done.BackupCodes, domain.BackupCodeCount)

	// A verify challenge cannot be used to set the app up.
	e.clock.Add(domain.TOTPStep)
	res, err = e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	require.Equal(t, domain.ChallengeVerify, res.Mode)
	_, err = e.svc.StartMFAEnrollment(ctx, res.Challenge, client)
	require.ErrorIs(t, err, domain.ErrMFAChallengeExpired)
}

func TestMFA_SameBackupCodeTwiceAtOnceOpensOneSession(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	_, codes := e.enable(u, "correct horse battery")

	const n = 4
	challenges := make([]string, n)
	for i := range n {
		res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
		require.NoError(t, err)
		challenges[i] = res.Challenge
	}
	before := e.activeSessions(u.ID)
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.LoginMFA(ctx, challenges[i], "", codes[2], client)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			require.ErrorIs(t, err, domain.ErrInvalidMFACode)
		}
	}
	require.Equal(t, 1, ok)
	require.Equal(t, before+1, e.activeSessions(u.ID))
}

func TestMFA_SameAppCodeTwiceAtOnceOpensOneSession(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")

	const n = 4
	challenges := make([]string, n)
	for i := range n {
		res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
		require.NoError(t, err)
		challenges[i] = res.Challenge
	}
	code := e.code(secret)
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.LoginMFA(ctx, challenges[i], code, "", client)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		}
	}
	require.Equal(t, 1, ok, "one code, one session")
}

func TestMFA_ResetByTheOperator(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	e.enable(u, "correct horse battery")

	had, err := e.svc.ResetMFAByEmail(ctx, "ANA@example.com")
	require.NoError(t, err)
	require.True(t, had)
	require.Equal(t, 0, e.activeSessions(u.ID))
	require.Len(t, e.jobsOf("identity.send_mfa_reset"), 1)
	had, err = e.svc.ResetMFAByEmail(ctx, "ana@example.com")
	require.NoError(t, err)
	require.False(t, had)
	_, err = e.svc.ResetMFAByEmail(ctx, "nobody@example.com")
	require.ErrorIs(t, err, domain.ErrUserNotFound)
}

func TestMFA_SecretIsSealedAndReencrypted(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u := e.user("ana@example.com", "correct horse battery", true)
	secret, _ := e.enable(u, "correct horse battery")
	require.Zero(t, e.count(`SELECT count(*) FROM user_mfa WHERE position($1::bytea IN secret_ciphertext) > 0`, secret),
		"the secret is not stored in clear")

	// A second key becomes current: the daily job re-seals with it and the code still works.
	k, err := credcryptWithTwoKeys()
	require.NoError(t, err)
	e.svc.SetKeyring(k)
	n, err := e.svc.ReencryptMFASecrets(ctx, 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM user_mfa WHERE secret_key_id = 2`))
	res, err := e.svc.Login(ctx, u.Email, "correct horse battery", client)
	require.NoError(t, err)
	_, err = e.svc.LoginMFA(ctx, res.Challenge, e.code(secret), "", client)
	require.NoError(t, err)
}
