//go:build integration

package identity_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/crypto"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// together runs fn n times at once (released by one barrier) and waits for all.
func together(n int, fn func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			fn(i)
		})
	}
	close(start)
	wg.Wait()
}

// Spec 0003 §6: 20 sign-ups with the same email at once → one user, one identity, the
// same answer for all and at most one pending confirmation job.
func TestConcurrent_SignupSameEmail(t *testing.T) {
	e := newEnv(t)
	var errs atomic.Int32
	together(20, func(i int) {
		err := e.svc.Signup(context.Background(), app.SignupInput{
			Email: "ana@example.com", DisplayName: fmt.Sprintf("Ana %d", i), Password: "correct horse battery", TimeZone: "UTC", Locale: "es",
		}, client)
		if err != nil {
			errs.Add(1)
			t.Error(err)
		}
	})
	require.Zero(t, errs.Load())
	require.Equal(t, 1, e.count(`SELECT count(*) FROM users WHERE email = 'ana@example.com'`))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM auth_identities`))
	require.Len(t, e.jobsOf(kindVerification), 1)
}

// Spec 0003 §6: 10 uses of the same link at once → exactly one wins.
func TestConcurrent_VerifySameToken(t *testing.T) {
	e := newEnv(t)
	u := e.user("bob@example.com", "bob original password", false)
	require.NoError(t, e.svc.SendEmail(context.Background(), app.EmailVerification, u.ID, "es"))
	token := tokenFrom(t, e.mail.Sent()[0].Text, "https://app.example.com/verify-email")

	var ok, invalid atomic.Int32
	together(10, func(int) {
		err := e.svc.VerifyEmail(context.Background(), token, client)
		switch {
		case err == nil:
			ok.Add(1)
		case errors.Is(err, domain.ErrInvalidToken):
			invalid.Add(1)
		default:
			t.Error(err)
		}
	})
	require.EqualValues(t, 1, ok.Load())
	require.EqualValues(t, 9, invalid.Load())
}

// Spec 0003 §6: a password reset racing a login with the old password never leaves a
// session alive. The login locks the identity (FOR SHARE) and checks
// password_changed_at, and the reset updates the hash before revoking sessions.
func TestConcurrent_ResetVersusLogin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const rounds = 15
	for r := range rounds {
		email := fmt.Sprintf("user%d@example.com", r)
		u := e.user(email, "old password here", true)
		token := e.resetLink(email)

		var resetErr error
		together(4, func(i int) {
			if i == 0 {
				resetErr = e.svc.ResetPassword(ctx, token, "brand new password", client)
				return
			}
			_, err := e.svc.Login(ctx, email, "old password here", client)
			if err != nil && !errors.Is(err, domain.ErrInvalidCredentials) {
				t.Error(err)
			}
		})
		require.NoError(t, resetErr)
		require.Zero(t, e.activeSessions(u.ID), "round %d: a session made with the old password survived the reset", r)
	}
}

// Spec 0003 §5: a login of an unknown email takes about as long as a wrong password
// (the dummy hash). Wide tolerance: it only catches a missing Argon2id computation.
func TestEnumeration_LoginTiming(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.user("ana@example.com", "correct horse battery", true)
	timeLogin := func(email string) time.Duration {
		start := time.Now()
		_, err := e.svc.Login(ctx, email, "wrong horse battery", client)
		elapsed := time.Since(start)
		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
		return elapsed
	}

	// Warm up both paths: the dummy hash of unknown emails is computed lazily on first use.
	timeLogin("ana@example.com")
	timeLogin("nobody@example.com")

	// Alternate known/unknown so a noisy moment on a shared runner hits both kinds alike,
	// and compare medians so a few outliers cannot move the result.
	const pairs = 15
	known := make([]time.Duration, 0, pairs)
	unknown := make([]time.Duration, 0, pairs)
	for range pairs {
		known = append(known, timeLogin("ana@example.com"))
		unknown = append(unknown, timeLogin("nobody@example.com"))
	}
	mk, mu := median(known), median(unknown)
	ratio := float64(mu) / float64(mk)
	require.InDelta(t, 1.0, ratio, 0.6, "known %v, unknown %v", mk, mu)
}

// median returns the middle value of ds (the upper middle for an even count).
func median(ds []time.Duration) time.Duration {
	sorted := slices.Clone(ds)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}

// Review of spec 0003: simultaneous logins of a user whose hash has old parameters all
// succeed. Rehashing inside the FOR SHARE transaction deadlocked them (one got 503).
func TestConcurrent_LoginsWhileRehashing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	old := crypto.HashWith("correct horse battery", crypto.Params{Memory: 8 * 1024, Time: 1, Threads: 1})
	ana := e.userWithHash("ana@example.com", old, true)

	const n = 8
	var failed atomic.Int32
	together(n, func(int) {
		if _, err := e.svc.Login(ctx, "ana@example.com", "correct horse battery", client); err != nil {
			t.Log(err)
			failed.Add(1)
		}
	})
	require.Zero(t, failed.Load())
	require.Equal(t, n, e.activeSessions(ana.ID))
	var hash string
	require.NoError(t, e.db.Pool.QueryRow(ctx, `SELECT password_hash FROM auth_identities WHERE user_id = $1`, ana.ID).Scan(&hash))
	require.Contains(t, hash, "m=19456,t=2,p=1")
}
