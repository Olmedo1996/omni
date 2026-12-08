//go:build integration

package tenancy_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// rival is company B, next to the team's company A in the same database: bob is its
// admin, with a member (bea) and an open invitation.
type rival struct {
	id, bob, bea uuid.UUID
	admin        *client
	invitation   uuid.UUID
}

func (tm team) rival() rival {
	tm.e.T.Helper()
	r := rival{bob: tm.e.User("bob@example.com"), bea: tm.e.User("bea@example.com")}
	r.id = tm.e.Company("Beta", map[uuid.UUID]string{r.bob: "admin", r.bea: "agent"})
	r.admin = tm.e.Login("bob@example.com")
	r.admin.Activate(r.id)
	inv := testkit.Decode[invitationBody](tm.e.T, r.admin.Do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"bx@example.com","role":"agent"}`), http.StatusCreated)
	r.invitation = inv.ID
	return r
}

// Acceptance criterion: the admin of A neither reads nor changes the members,
// invitations or settings of B, even with the ids of B.
func TestIsolation_AdminOfAGetsNothingOfB(t *testing.T) {
	tm := newTeam(t)
	b := tm.rival()
	a := tm.admin

	members := testkit.Decode[struct {
		Items []memberBody `json:"items"`
	}](t, a.Do(http.MethodGet, "/api/v1/tenant/members", ""), http.StatusOK).Items
	for _, m := range members {
		require.NotContains(t, []uuid.UUID{b.bob, b.bea}, m.UserID)
	}
	require.Len(t, tm.invitations(), 0)

	for _, r := range []struct{ method, path, body string }{
		{http.MethodPatch, "/api/v1/tenant/members/" + b.bea.String(), `{"role":"admin"}`},
		{http.MethodDelete, "/api/v1/tenant/members/" + b.bea.String(), ""},
		{http.MethodPost, "/api/v1/tenant/invitations/" + b.invitation.String() + "/resend", ""},
		{http.MethodPatch, "/api/v1/tenant/members/" + id.New().String(), `{"role":"admin"}`},
		{http.MethodPost, "/api/v1/tenant/invitations/" + id.New().String() + "/resend", ""},
	} {
		require.Equal(t, "not_found", testkit.Code(t, a.Do(r.method, r.path, r.body), http.StatusNotFound), r.path)
	}
	// Revoking is idempotent (204), but it does not touch B's invitation.
	a.Do(http.MethodDelete, "/api/v1/tenant/invitations/"+b.invitation.String(), "")
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM invitations WHERE id = $1 AND revoked_at IS NULL`, b.invitation))

	// Settings of A change only A.
	require.Equal(t, http.StatusOK, a.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"Acme 2","version":1}`).Code)
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM tenants WHERE id = $1 AND name = 'Beta' AND version = 1`, b.id))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'agent'`, b.id, b.bea))
}

// Choosing a company one is not a member of and one that does not exist give the same
// answer.
func TestIsolation_ActiveTenantForeignOrMissingIsTheSame404(t *testing.T) {
	tm := newTeam(t)
	b := tm.rival()
	foreign := tm.admin.Do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+b.id.String()+`"}`)
	missing := tm.admin.Do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+id.New().String()+`"}`)
	require.Equal(t, "not_found", testkit.Code(t, foreign, http.StatusNotFound))
	require.Equal(t, "not_found", testkit.Code(t, missing, http.StatusNotFound))
	require.Equal(t, testkit.ProblemDetail(t, foreign), testkit.ProblemDetail(t, missing))
	require.Equal(t, http.StatusOK, tm.admin.Do(http.MethodGet, "/api/v1/tenant", "").Code, "A stays active")
}

// A token of B with the company changed to A is invalid in A.
func TestIsolation_TokenOfBInAIsInvalid(t *testing.T) {
	tm := newTeam(t)
	b := tm.rival()
	tokB := team{e: tm.e, id: b.id}.linkToken(b.invitation)
	raw, err := base64.RawURLEncoding.DecodeString(tokB)
	require.NoError(t, err)
	swapped := base64.RawURLEncoding.EncodeToString(append(tm.id[:], raw[16:]...))
	require.Equal(t, "invalid_token", testkit.Code(t, tm.e.Anon().Do(http.MethodPost, "/api/v1/invitations/preview", tokenBody(swapped)), http.StatusBadRequest))
	require.Equal(t, "Beta", tm.preview(tokB).TenantName)
}

// In a ForUser transaction only the user's own memberships are visible (ADR-0037).
func TestIsolation_ForUserSeesOnlyOwnMemberships(t *testing.T) {
	tm := newTeam(t)
	tm.rival()
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: tm.ana})
	var rows []uuid.UUID
	require.NoError(t, tx.NewRunner(tm.e.DB.AppPool, discard).ForUser(ctx, "test.isolation", func(ctx context.Context) error {
		q, err := tx.From(ctx)
		if err != nil {
			return err
		}
		r, err := q.Query(ctx, `SELECT user_id FROM memberships`)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var u uuid.UUID
			if err := r.Scan(&u); err != nil {
				return err
			}
			rows = append(rows, u)
		}
		return r.Err()
	}))
	require.Equal(t, []uuid.UUID{tm.ana}, rows)
}

// A tab left on company A while another tab switched the session to B gets 409
// active_tenant_changed and changes nothing of B; switching companies is never blocked.
func TestIsolation_StaleTabGetsActiveTenantChanged(t *testing.T) {
	tm := newTeam(t)
	a := tm.admin
	acme := tm.id
	beta := tm.e.Company("Beta", map[uuid.UUID]string{a.UserID: "admin"})

	other := *a // a second tab of the same session
	other.Expect = uuid.Nil
	require.Equal(t, http.StatusOK, other.Do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+beta.String()+`"}`).Code)

	a.Expect = acme
	require.Equal(t, "active_tenant_changed", testkit.Code(t, a.Do(http.MethodGet, "/api/v1/tenant/members", ""), http.StatusConflict))
	require.Equal(t, "active_tenant_changed", testkit.Code(t, a.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"Oops","version":1}`), http.StatusConflict))
	require.Equal(t, "active_tenant_changed", testkit.Code(t, a.Do(http.MethodPost, "/api/v1/tenant/leave", ""), http.StatusConflict))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM tenants WHERE id = $1 AND name = 'Beta' AND version = 1`, beta))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = $2`, beta, a.UserID))

	// Listing and switching companies do not depend on the active one.
	require.Equal(t, http.StatusOK, a.Do(http.MethodGet, "/api/v1/me/tenants", "").Code)
	a.Expect = beta
	require.Equal(t, http.StatusOK, a.Do(http.MethodGet, "/api/v1/tenant", "").Code)
	require.Equal(t, http.StatusOK, a.Do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+acme.String()+`"}`).Code)

	a.Expect = uuid.Nil
	require.Equal(t, http.StatusOK, a.Do(http.MethodGet, "/api/v1/tenant", "").Code, "without the header there is no check")
}
