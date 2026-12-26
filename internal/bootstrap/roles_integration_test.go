//go:build integration

package bootstrap_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type customRoleJSON struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	ConversationScope string   `json:"conversation_scope"`
	Permissions       []string `json:"permissions"`
	Members           int      `json:"members"`
	Version           int      `json:"version"`
}

type myTenantsJSON struct {
	Items []struct {
		ID          string   `json:"id"`
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
		CustomRole  *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"custom_role"`
	} `json:"items"`
}

// Spec 0056 §12: a custom role adds permissions to the agent and its members act with them at
// once; an administrator's permission can never be granted; deleting a role moves its members.
func TestCustomRoles_GrantAndTakeBack(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "bruno@example.com", tenant, "admin"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	admin.Activate(tenant)
	ana.Activate(tenant)
	const summary = "/api/v1/reports/summary?from=2026-12-01&to=2026-12-02"

	// An agent does not see the reports, nor manage roles.
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodGet, summary, "").Code)
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodPost, "/api/v1/tenant/roles", `{"name":"x","permissions":[]}`).Code)

	// No custom role may hold an administrator's permission, by the API either.
	rec := admin.Do(http.MethodPost, "/api/v1/tenant/roles", `{"name":"Todo","permissions":["members.manage"]}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())

	role := testkit.Decode[customRoleJSON](t, admin.Do(http.MethodPost, "/api/v1/tenant/roles",
		`{"name":"Agente con informes","description":"Atiende y ve los informes","permissions":["reports.read","reports.read"]}`), http.StatusCreated)
	assert.Equal(t, []string{"reports.read"}, role.Permissions)
	assert.Equal(t, "all", role.ConversationScope)
	assert.Equal(t, 1, role.Version)

	// The same name, in any case, is taken.
	rec = admin.Do(http.MethodPost, "/api/v1/tenant/roles", `{"name":"agente con INFORMES","permissions":[]}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "role_name_taken")

	// Given to Ana, she reads the reports from her next request, and her companies say so.
	rec = admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+ana.UserID.String(), `{"custom_role_id":"`+role.ID+`"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"name":"Agente con informes"`)
	require.Equal(t, http.StatusOK, ana.Do(http.MethodGet, summary, "").Code)
	mine := testkit.Decode[myTenantsJSON](t, ana.Do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Len(t, mine.Items, 1)
	require.NotNil(t, mine.Items[0].CustomRole)
	assert.Equal(t, "agent", mine.Items[0].Role)
	assert.Contains(t, mine.Items[0].Permissions, "reports.read")
	assert.NotContains(t, mine.Items[0].Permissions, "members.manage")
	// Still no administrator's action.
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodPost, "/api/v1/tenant/roles", `{"name":"y","permissions":[]}`).Code)

	list := testkit.Decode[struct {
		Items     []customRoleJSON `json:"items"`
		Grantable []string         `json:"grantable"`
	}](t, ana.Do(http.MethodGet, "/api/v1/tenant/roles", ""), http.StatusOK)
	require.Len(t, list.Items, 1)
	assert.Equal(t, 1, list.Items[0].Members)
	assert.Contains(t, list.Grantable, "conversations.reassign")

	// Taking the permission out of the role takes it from Ana at once; an old version conflicts.
	edited := testkit.Decode[customRoleJSON](t, admin.Do(http.MethodPatch, "/api/v1/tenant/roles/"+role.ID,
		`{"name":"Agente con informes","permissions":["sla.apply"],"version":1}`), http.StatusOK)
	assert.Equal(t, 2, edited.Version)
	require.Equal(t, http.StatusForbidden, ana.Do(http.MethodGet, summary, "").Code)
	rec = admin.Do(http.MethodPatch, "/api/v1/tenant/roles/"+role.ID, `{"name":"Otro","permissions":[],"version":1}`)
	require.Equal(t, http.StatusConflict, rec.Code)

	// Deleting it moves Ana to the role chosen.
	require.Equal(t, http.StatusNoContent, admin.Do(http.MethodDelete, "/api/v1/tenant/roles/"+role.ID+"?version=2&move_to=supervisor", "").Code)
	members := admin.Do(http.MethodGet, "/api/v1/tenant/members", "")
	require.Equal(t, http.StatusOK, members.Code)
	assert.Contains(t, members.Body.String(), `"role":"supervisor"`)
	assert.NotContains(t, members.Body.String(), "custom_role")
	require.Equal(t, http.StatusOK, ana.Do(http.MethodGet, summary, "").Code, "a supervisor reads the reports")

	// Every change is in the audit log.
	log := admin.Do(http.MethodGet, "/api/v1/audit-log", "").Body.String()
	for _, action := range []string{"role.created", "role.updated", "role.deleted", "member.role_changed"} {
		assert.Contains(t, log, action)
	}
}

// The last administrator cannot take a custom role: it would leave the company without one.
func TestCustomRoles_LastAdmin(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "bruno@example.com", tenant, "admin"))
	admin.Activate(tenant)
	role := testkit.Decode[customRoleJSON](t, admin.Do(http.MethodPost, "/api/v1/tenant/roles", `{"name":"Atención","permissions":[]}`), http.StatusCreated)
	rec := admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+admin.UserID.String(), `{"custom_role_id":"`+role.ID+`"}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "last_admin")
}
