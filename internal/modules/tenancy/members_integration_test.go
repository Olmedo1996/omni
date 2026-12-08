//go:build integration

package tenancy_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type tenantBody struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	DefaultLocale string    `json:"default_locale"`
	TimeZone      string    `json:"time_zone"`
	Version       int       `json:"version"`
	MyRole        string    `json:"my_role"`
}

type memberBody struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
}

// team is a company with an admin (ana), a supervisor (sam) and an agent (eva), each
// logged in with the company active.
type team struct {
	e                  *env
	id                 uuid.UUID
	ana, sam, eva      uuid.UUID
	admin, super, agnt *client
}

func newTeam(t *testing.T) team {
	t.Helper()
	e := newEnv(t)
	tm := team{e: e, ana: e.User("ana@example.com"), sam: e.User("sam@example.com"), eva: e.User("eva@example.com")}
	tm.id = e.Company("Acme", map[uuid.UUID]string{tm.ana: "admin", tm.sam: "supervisor", tm.eva: "agent"})
	tm.admin, tm.super, tm.agnt = e.Login("ana@example.com"), e.Login("sam@example.com"), e.Login("eva@example.com")
	for _, c := range []*client{tm.admin, tm.super, tm.agnt} {
		c.Activate(tm.id)
	}
	return tm
}

func TestSettings_ReadAndOptimisticUpdate(t *testing.T) {
	tm := newTeam(t)
	got := testkit.Decode[tenantBody](t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusOK)
	require.Equal(t, tenantBody{ID: tm.id, Name: "Acme", DefaultLocale: "es", TimeZone: "UTC", Version: 1, MyRole: "agent"}, got)

	// Acceptance criterion 5: agents and supervisors cannot change the settings.
	for _, c := range []*client{tm.agnt, tm.super} {
		require.Equal(t, "forbidden", testkit.Code(t, c.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"X","version":1}`), http.StatusForbidden))
	}

	got = testkit.Decode[tenantBody](t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"Acme 2","time_zone":"Europe/Madrid","version":1}`), http.StatusOK)
	require.Equal(t, 2, got.Version)
	require.Equal(t, "Acme 2", got.Name)
	require.Equal(t, "Europe/Madrid", got.TimeZone)
	require.Equal(t, "es", got.DefaultLocale, "absent fields keep their value")

	// Acceptance criterion 11: a second save with the same version loses.
	require.Equal(t, "version_conflict", testkit.Code(t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant", `{"name":"Other","version":1}`), http.StatusConflict))
	require.Equal(t, "validation_failed", testkit.Code(t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant", `{"default_locale":"fr","version":2}`), http.StatusUnprocessableEntity))
	require.Contains(t, tm.e.Logs.String(), `"event":"tenant.updated"`)
}

func TestSettings_WithoutActiveCompany(t *testing.T) {
	e := newEnv(t)
	e.User("ana@example.com")
	c := e.Login("ana@example.com")
	// Acceptance criterion 3.
	require.Equal(t, "no_active_tenant", testkit.Code(t, c.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusForbidden))
	require.Equal(t, "no_active_tenant", testkit.Code(t, c.Do(http.MethodGet, "/api/v1/tenant/members", ""), http.StatusForbidden))
	require.Equal(t, "no_active_tenant", testkit.Code(t, c.Do(http.MethodPost, "/api/v1/tenant/leave", ""), http.StatusForbidden))
}

func TestMembers_ListAndRoles(t *testing.T) {
	tm := newTeam(t)
	list := testkit.Decode[struct {
		Items []memberBody `json:"items"`
	}](t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant/members", ""), http.StatusOK)
	require.Len(t, list.Items, 3, "any member sees the members")
	byEmail := map[string]memberBody{}
	for _, m := range list.Items {
		byEmail[m.Email] = m
	}
	require.Equal(t, memberBody{UserID: tm.eva, DisplayName: "eva", Email: "eva@example.com", Role: "agent"}, byEmail["eva@example.com"])

	// Acceptance criterion 5.
	for _, c := range []*client{tm.agnt, tm.super} {
		require.Equal(t, "forbidden", testkit.Code(t, c.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.eva.String(), `{"role":"admin"}`), http.StatusForbidden))
		require.Equal(t, "forbidden", testkit.Code(t, c.Do(http.MethodDelete, "/api/v1/tenant/members/"+tm.eva.String(), ""), http.StatusForbidden))
	}

	// Acceptance criterion 7: the change applies on the next request, without logout.
	got := testkit.Decode[memberBody](t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.eva.String(), `{"role":"supervisor"}`), http.StatusOK)
	require.Equal(t, "supervisor", got.Role)
	require.Equal(t, "supervisor", testkit.Decode[tenantBody](t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusOK).MyRole)
	require.Contains(t, tm.e.Logs.String(), `"old_role":"agent","new_role":"supervisor"`)

	require.Equal(t, "validation_failed", testkit.Code(t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.eva.String(), `{"role":"owner"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "not_found", testkit.Code(t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+uuid.NewString(), `{"role":"agent"}`), http.StatusNotFound))
}

// Acceptance criterion 6 (one request at a time; the concurrent cases are in T13).
func TestMembers_LastAdmin(t *testing.T) {
	tm := newTeam(t)
	require.Equal(t, "last_admin", testkit.Code(t, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.ana.String(), `{"role":"agent"}`), http.StatusConflict))
	require.Equal(t, "last_admin", testkit.Code(t, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/members/"+tm.ana.String(), ""), http.StatusConflict))
	require.Equal(t, "last_admin", testkit.Code(t, tm.admin.Do(http.MethodPost, "/api/v1/tenant/leave", ""), http.StatusConflict))

	// With a second admin, the first one can step down.
	require.Equal(t, http.StatusOK, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.sam.String(), `{"role":"admin"}`).Code)
	require.Equal(t, http.StatusOK, tm.admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+tm.ana.String(), `{"role":"agent"}`).Code)
	// Ana is no longer admin: her next request cannot manage members.
	require.Equal(t, "forbidden", testkit.Code(t, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/members/"+tm.eva.String(), ""), http.StatusForbidden))
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND role = 'admin'`, tm.id))
}

// Acceptance criteria 10 and 3: removing or leaving deletes only the membership; the
// person's next request has no company.
func TestMembers_RemoveAndLeave(t *testing.T) {
	tm := newTeam(t)
	require.Equal(t, http.StatusNoContent, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/members/"+tm.eva.String(), "").Code)
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE id = $1`, tm.eva), "the user stays")
	require.Zero(t, tm.e.Count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND active_tenant_id IS NOT NULL`, tm.eva))
	require.Equal(t, "no_active_tenant", testkit.Code(t, tm.agnt.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusForbidden))
	require.Equal(t, http.StatusOK, tm.agnt.Do(http.MethodGet, "/api/v1/me", "").Code, "still logged in")
	require.Equal(t, "not_found", testkit.Code(t, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/members/"+tm.eva.String(), ""), http.StatusNotFound))

	require.Equal(t, http.StatusNoContent, tm.super.Do(http.MethodPost, "/api/v1/tenant/leave", "").Code)
	require.Equal(t, 1, tm.e.Count(`SELECT count(*) FROM users WHERE id = $1`, tm.sam))
	require.Equal(t, "no_active_tenant", testkit.Code(t, tm.super.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusForbidden))
	mine := testkit.Decode[myTenants](t, tm.super.Do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Empty(t, mine.Items)
	require.Nil(t, mine.ActiveTenantID)

	logs := tm.e.Logs.String()
	require.Contains(t, logs, `"event":"tenant.member_removed"`)
	require.Contains(t, logs, `"event":"tenant.member_left"`)
	require.NotContains(t, logs, "@example.com", "no emails in logs")
}
