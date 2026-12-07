//go:build integration

package tenancy_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// probeEnv is the API with a probe route that answers what the company middleware put
// in the context (spec 0004 §4 "Petición con empresa").
func probeEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	ten := tenancy.New(tenancy.Deps{Pool: e.d.AppPool, Logger: discard, Auth: e.cfg.Auth, Identity: e.ident})
	probe := func(r chi.Router) {
		r.Get("/api/v1/tenant/probe", func(w http.ResponseWriter, r *http.Request) {
			m, err := tenancy.Authorize(r.Context(), tenancy.PermTenantUpdate)
			if err != nil {
				httpx.WriteError(w, r, discard, err)
				return
			}
			tid, _ := ptenancy.TenantID(r.Context())
			require.Equal(t, m.TenantID, tid, "the platform tenant is the member's company")
			_, _ = w.Write([]byte(`{"tenant_id":"` + tid.String() + `","role":"` + string(m.Role) + `"}`))
		})
		r.Get("/api/v1/me/probe", func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.PrincipalFrom(r.Context())
			_, _ = w.Write([]byte(`{"active_tenant_id":"` + p.ActiveTenantID.String() + `"}`))
		})
	}
	e.h = bootstrap.NewRouter(discard, func(context.Context) error { return nil }, bootstrap.API{
		Authn:     e.ident.Authenticator(),
		CSRF:      csrf.Protect(e.cfg.Auth.Secret, origin, bootstrap.PublicAuthRoute, discard),
		AfterCSRF: []func(http.Handler) http.Handler{ten.Middleware()},
	}, e.ident.Mount, probe)
	return e
}

func TestMiddleware_ActiveCompanyAndRole(t *testing.T) {
	e := probeEnv(t)
	ana := e.user("ana@example.com")
	acme := e.company("Acme", map[uuid.UUID]string{ana: "admin"})
	c := e.login("ana@example.com")

	require.Equal(t, "no_active_tenant", code(t, c.do(http.MethodGet, "/api/v1/tenant/probe", ""), http.StatusForbidden), "no active company after login")

	c.activate(acme)
	got := decode[map[string]string](t, c.do(http.MethodGet, "/api/v1/tenant/probe", ""), http.StatusOK)
	require.Equal(t, map[string]string{"tenant_id": acme.String(), "role": "admin"}, got)

	// A role change is seen by the next request, without logging out.
	e.exec(`UPDATE memberships SET role = 'agent' WHERE user_id = $1`, ana)
	require.Equal(t, "forbidden", code(t, c.do(http.MethodGet, "/api/v1/tenant/probe", ""), http.StatusForbidden))
}

func TestMiddleware_NoLongerMemberClearsTheSession(t *testing.T) {
	e := probeEnv(t)
	ana := e.user("ana@example.com")
	acme := e.company("Acme", map[uuid.UUID]string{ana: "admin"})
	c := e.login("ana@example.com")
	c2 := e.login("ana@example.com")
	c.activate(acme)
	require.Equal(t, http.StatusOK, c.do(http.MethodGet, "/api/v1/tenant/probe", "").Code)

	e.exec(`DELETE FROM memberships WHERE user_id = $1`, ana)
	require.Equal(t, "no_active_tenant", code(t, c.do(http.MethodGet, "/api/v1/tenant/probe", ""), http.StatusForbidden))
	require.Zero(t, e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND active_tenant_id IS NOT NULL`, ana),
		"every session of the user drops the company")
	require.Equal(t, http.StatusOK, c2.do(http.MethodGet, "/api/v1/me", "").Code, "the sessions stay valid")

	// Same request: the Principal no longer has the company.
	e.exec(`UPDATE sessions SET active_tenant_id = $1 WHERE user_id = $2`, acme, ana)
	got := decode[map[string]string](t, c.do(http.MethodGet, "/api/v1/me/probe", ""), http.StatusOK)
	require.Equal(t, uuid.Nil.String(), got["active_tenant_id"])
}

func TestMiddleware_DatabaseDownIs503(t *testing.T) {
	e := probeEnv(t)
	ana := e.user("ana@example.com")
	acme := e.company("Acme", map[uuid.UUID]string{ana: "admin"})
	c := e.login("ana@example.com")
	c.activate(acme)
	// The membership query fails (the table is gone) while authentication still works.
	e.exec(`ALTER TABLE memberships RENAME TO memberships_gone`)
	require.Equal(t, "service_unavailable", code(t, c.do(http.MethodGet, "/api/v1/tenant/probe", ""), http.StatusServiceUnavailable))
}
