//go:build integration

package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
)

const strongPassword = "correct horse battery"

// tenant inserts a company row (as the owner) and returns a context with it.
func (e *env) tenant() (context.Context, uuid.UUID) {
	e.t.Helper()
	tid := id.New()
	_, err := e.db.Pool.Exec(context.Background(), `INSERT INTO tenants (id, name) VALUES ($1, 'Acme')`, tid)
	require.NoError(e.t, err)
	return tenancy.WithTenantID(context.Background(), tid), tid
}

// inTenant runs fn in a tenant transaction, like tenancy's use cases.
func (e *env) inTenant(ctx context.Context, fn func(ctx context.Context) error) error {
	r, ok := e.deps.Tx.(interface {
		WithTenant(context.Context, func(context.Context) error) error
	})
	require.True(e.t, ok)
	return r.WithTenant(ctx, fn)
}

func (e *env) tryLogin(email, password string) (app.LoginResult, error) {
	return e.svc.Login(context.Background(), email, password, app.Client{})
}

// Plan 0004 §5: the Tx API works inside the caller's tenant transaction and rolls back
// with it.
func TestCreateUserTx_InsideTenantTransaction(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.tenant()
	p, err := e.svc.PreparePassword(ctx, "eva@example.com", strongPassword)
	require.NoError(t, err)

	var userID uuid.UUID
	require.NoError(t, e.inTenant(ctx, func(ctx context.Context) error {
		userID, err = e.svc.CreateUserTx(ctx, app.NewUser{Email: "Eva@Example.com", DisplayName: " Eva ", Locale: "xx", TimeZone: "Nope/Zone"}, p)
		return err
	}))
	u, err := e.userByEmail("eva@example.com")
	require.NoError(t, err)
	require.Equal(t, userID, u.ID)
	require.True(t, u.EmailVerified)
	require.Equal(t, "Eva", u.DisplayName)
	require.Equal(t, "es", u.Locale)
	require.Equal(t, "UTC", u.TimeZone)
	_, err = e.tryLogin("eva@example.com", strongPassword)
	require.NoError(t, err, "the prepared password logs in")

	// An existing email, confirmed or not, is never claimed by CreateUserTx.
	e.user("pending@example.com", "whatever password 1", false)
	for _, email := range []string{"eva@example.com", "pending@example.com"} {
		err = e.inTenant(ctx, func(ctx context.Context) error {
			_, err := e.svc.CreateUserTx(ctx, app.NewUser{Email: email, DisplayName: "X"}, p)
			return err
		})
		require.ErrorIs(t, err, domain.ErrAccountExists, email)
	}

	// The caller's rollback undoes the user.
	boom := errors.New("boom")
	err = e.inTenant(ctx, func(ctx context.Context) error {
		if _, err := e.svc.CreateUserTx(ctx, app.NewUser{Email: "gone@example.com", DisplayName: "G"}, p); err != nil {
			return err
		}
		return boom
	})
	require.ErrorIs(t, err, boom)
	_, err = e.userByEmail("gone@example.com")
	require.ErrorIs(t, err, domain.ErrUserNotFound)
}

func TestPreparePassword_PolicyAndEmailCheckedAgain(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.PreparePassword(context.Background(), "", "short")
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)

	// Unknown email at prepare time: the "equals email" rule applies in the transaction.
	p, err := e.svc.PreparePassword(context.Background(), "", "same@example.com")
	require.NoError(t, err)
	ctx, _ := e.tenant()
	err = e.inTenant(ctx, func(ctx context.Context) error {
		_, err := e.svc.CreateOrClaimUserTx(ctx, app.NewUser{Email: "same@example.com", DisplayName: ""}, p)
		return err
	})
	require.ErrorAs(t, err, &ve)
	require.ElementsMatch(t, []domain.FieldError{{Field: "display_name", Code: domain.CodeRequired}, {Field: "password", Code: domain.CodePasswordEqualsEmail}}, ve.Fields)
}

func TestCreateOrClaimUserTx(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.tenant()
	p, err := e.svc.PreparePassword(ctx, "", strongPassword)
	require.NoError(t, err)
	claim := func(email string) (uuid.UUID, error) {
		var got uuid.UUID
		err := e.inTenant(ctx, func(ctx context.Context) error {
			var err error
			got, err = e.svc.CreateOrClaimUserTx(ctx, app.NewUser{Email: email, DisplayName: "Eva"}, p)
			return err
		})
		return got, err
	}

	t.Run("new account is confirmed", func(t *testing.T) {
		got, err := claim("new@example.com")
		require.NoError(t, err)
		u, err := e.userByEmail("new@example.com")
		require.NoError(t, err)
		require.Equal(t, got, u.ID)
		require.True(t, u.EmailVerified)
	})

	t.Run("unconfirmed account is claimed", func(t *testing.T) {
		squatter := e.user("squat@example.com", "squatter password 1", false)
		require.NoError(t, e.deps.Tx.WithoutTenant(context.Background(), "test", func(ctx context.Context) error {
			return e.deps.Sessions.Insert(ctx, app.NewSession{ID: id.New(), TokenHash: []byte("squat-session"), UserID: squatter.ID}, t0)
		}))
		got, err := claim("squat@example.com")
		require.NoError(t, err)
		require.Equal(t, squatter.ID, got)
		require.Zero(t, e.activeSessions(squatter.ID), "the squatter's sessions are revoked")
		_, err = e.tryLogin("squat@example.com", "squatter password 1")
		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
		res, err := e.tryLogin("squat@example.com", strongPassword)
		require.NoError(t, err)
		require.True(t, res.User.EmailVerified)
	})

	t.Run("confirmed account is not claimed", func(t *testing.T) {
		e.user("ana@example.com", "ana password 123", true)
		_, err := claim("ana@example.com")
		require.ErrorIs(t, err, domain.ErrAccountExists)
		_, err = e.tryLogin("ana@example.com", "ana password 123")
		require.NoError(t, err)
	})
}

func TestAccountStateAndLookups(t *testing.T) {
	e := newEnv(t)
	ana := e.user("ana@example.com", "ana password 123", true)
	bea := e.user("bea@example.com", "bea password 123", false)
	for email, want := range map[string]app.AccountState{
		"ana@example.com": app.AccountVerified, "BEA@example.com": app.AccountUnverified, "nobody@example.com": app.AccountNone,
	} {
		got, err := e.svc.AccountState(context.Background(), email)
		require.NoError(t, err)
		require.Equal(t, want, got, email)
	}

	ctx, _ := e.tenant()
	require.NoError(t, e.inTenant(ctx, func(ctx context.Context) error {
		users, err := e.svc.UsersByIDsTx(ctx, []uuid.UUID{ana.ID, bea.ID, id.New()})
		require.NoError(t, err)
		require.Len(t, users, 2)
		require.Equal(t, "ana@example.com", users[ana.ID].Email)
		require.False(t, users[bea.ID].EmailVerified)

		got, ok, err := e.svc.UserIDByEmailTx(ctx, "Ana@Example.com")
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, ana.ID, got)
		_, ok, err = e.svc.UserIDByEmailTx(ctx, "nobody@example.com")
		require.NoError(t, err)
		require.False(t, ok)
		return nil
	}))
}

// Spec 0004 §5: the active company lives in the session and Authenticate returns it.
func TestActiveTenantInTheSession(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com", "ana password 123", true)
	res, err := e.tryLogin("ana@example.com", "ana password 123")
	require.NoError(t, err)
	a, ok, err := e.svc.Authenticate(context.Background(), res.Token)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, uuid.Nil, a.ActiveTenantID, "no company after login")

	ctx, tid := e.tenant()
	require.NoError(t, e.inTenant(ctx, func(ctx context.Context) error {
		return e.svc.SetActiveTenantTx(ctx, res.SessionID, res.User.ID, tid)
	}))
	a, _, err = e.svc.Authenticate(context.Background(), res.Token)
	require.NoError(t, err)
	require.Equal(t, tid, a.ActiveTenantID)

	// Another user's session is not touched.
	err = e.inTenant(ctx, func(ctx context.Context) error {
		return e.svc.SetActiveTenantTx(ctx, res.SessionID, id.New(), tid)
	})
	require.ErrorIs(t, err, domain.ErrSessionNotFound)

	require.NoError(t, e.inTenant(ctx, func(ctx context.Context) error {
		return e.svc.ClearActiveTenantTx(ctx, res.User.ID, tid)
	}))
	a, _, err = e.svc.Authenticate(context.Background(), res.Token)
	require.NoError(t, err)
	require.Equal(t, uuid.Nil, a.ActiveTenantID)
}
