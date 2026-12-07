//go:build integration

package tenancy_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

type activeTenant struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Role string    `json:"role"`
}

type myTenants struct {
	Items []struct {
		ID         uuid.UUID `json:"id"`
		Name       string    `json:"name"`
		Role       string    `json:"role"`
		LastUsedAt *string   `json:"last_used_at"`
	} `json:"items"`
	ActiveTenantID *uuid.UUID `json:"active_tenant_id"`
}

// Acceptance criterion 1 (first part): the creator is admin and it is the active company.
func TestCreateTenant_AdminAndActive(t *testing.T) {
	e := newEnv(t)
	ana := e.user("ana@example.com")
	c := e.login("ana@example.com")

	mine := decode[myTenants](t, c.do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Empty(t, mine.Items)
	require.Nil(t, mine.ActiveTenantID, "no company after login")

	got := decode[activeTenant](t, c.do(http.MethodPost, "/api/v1/tenants", `{"name":"  Acme  ","default_locale":"en","time_zone":"Europe/Madrid"}`), http.StatusCreated)
	require.Equal(t, "Acme", got.Name)
	require.Equal(t, "admin", got.Role)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'admin'`, got.ID, ana))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants WHERE id = $1 AND default_locale = 'en' AND time_zone = 'Europe/Madrid' AND created_by = $2`, got.ID, ana))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM installation WHERE setup_completed_at IS NOT NULL`), "the first company closes /setup")

	mine = decode[myTenants](t, c.do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Len(t, mine.Items, 1)
	require.Equal(t, got.ID, *mine.ActiveTenantID)
	require.NotNil(t, mine.Items[0].LastUsedAt)
	require.Contains(t, e.logs.String(), `"event":"tenant.created"`)
}

func TestCreateTenant_DefaultsFromProfileAndValidation(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com")
	c := e.login("ana@example.com")
	got := decode[activeTenant](t, c.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`), http.StatusCreated)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants WHERE id = $1 AND default_locale = 'es' AND time_zone = 'UTC'`, got.ID))

	rec := c.do(http.MethodPost, "/api/v1/tenants", `{"name":" ","default_locale":"fr","time_zone":"Mars/Base"}`)
	p := decode[map[string]any](t, rec, http.StatusUnprocessableEntity)
	require.Equal(t, "validation_failed", p["code"])
	require.Len(t, p["errors"], 3)
}

// Acceptance criterion 2: creation disabled → 403; the sixth of the day → 429.
func TestCreateTenant_DisabledAndDailyLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Auth.TenantCreationEnabled = false })
	e.user("ana@example.com")
	c := e.login("ana@example.com")
	require.Equal(t, "tenant_creation_disabled", code(t, c.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`), http.StatusForbidden))

	e.cfg.Auth.TenantCreationEnabled = true
	e.withValkey()
	c = e.login("ana@example.com")
	for i := range 5 {
		require.Equal(t, http.StatusCreated, c.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`).Code, i)
	}
	rec := c.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`)
	require.Equal(t, "rate_limited", code(t, rec, http.StatusTooManyRequests))
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
}

func TestCreateTenant_NeedsSessionAndCSRF(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com")
	require.Equal(t, "unauthorized", code(t, e.anon().do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`), http.StatusUnauthorized))
	c := e.login("ana@example.com")
	c.csrf = ""
	require.Equal(t, "csrf_failed", code(t, c.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`), http.StatusForbidden))
}

// Acceptance criterion 4: a company of someone else and one that does not exist give the
// same 404.
func TestSetActiveTenant(t *testing.T) {
	e := newEnv(t)
	ana, bea := e.user("ana@example.com"), e.user("bea@example.com")
	acme := e.company("Acme", map[uuid.UUID]string{ana: "agent"})
	globex := e.company("Globex", map[uuid.UUID]string{bea: "admin"})
	c := e.login("ana@example.com")

	got := decode[activeTenant](t, c.do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+acme.String()+`"}`), http.StatusOK)
	require.Equal(t, activeTenant{ID: acme, Name: "Acme", Role: "agent"}, got)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND last_used_at IS NOT NULL`, acme, ana))
	mine := decode[myTenants](t, c.do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Equal(t, acme, *mine.ActiveTenantID)
	require.Contains(t, e.logs.String(), `"event":"tenant.active_changed"`)

	foreign := decode[map[string]any](t, c.do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+globex.String()+`"}`), http.StatusNotFound)
	missing := decode[map[string]any](t, c.do(http.MethodPost, "/api/v1/me/active-tenant", `{"tenant_id":"`+uuid.New().String()+`"}`), http.StatusNotFound)
	for _, k := range []string{"request_id", "trace_id"} {
		delete(foreign, k)
		delete(missing, k)
	}
	require.Equal(t, missing, foreign, "no way to tell a foreign company from a missing one")
	mine = decode[myTenants](t, c.do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Equal(t, acme, *mine.ActiveTenantID, "the active company did not change")
	require.Len(t, mine.Items, 1, "only her own companies")
}
