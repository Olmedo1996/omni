//go:build integration

package tenancy_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// Every operation on the active company answers 401 without a session and 403
// no_active_tenant with a session that has no company (spec 0005 §5.2 and §5.7).
func TestTenantOperations_WithoutSessionOrCompany(t *testing.T) {
	e := newEnv(t)
	e.User("ana@example.com")
	someone := e.Login("ana@example.com")
	other := uuid.NewString()

	for _, op := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/tenant", ""},
		{http.MethodPatch, "/api/v1/tenant", `{"name":"X","version":1}`},
		{http.MethodGet, "/api/v1/tenant/appearance", ""},
		{http.MethodPut, "/api/v1/tenant/appearance", `{"radius":"round","font_size":"large","version":1}`},
		{http.MethodGet, "/api/v1/tenant/appearance/images/favicon", ""},
		{http.MethodDelete, "/api/v1/tenant/appearance/images/favicon", ""},
		{http.MethodGet, "/api/v1/tenant/members", ""},
		{http.MethodPatch, "/api/v1/tenant/members/" + other, `{"role":"agent"}`},
		{http.MethodDelete, "/api/v1/tenant/members/" + other, ""},
		{http.MethodPost, "/api/v1/tenant/leave", ""},
		{http.MethodGet, "/api/v1/tenant/invitations", ""},
		{http.MethodPost, "/api/v1/tenant/invitations", `{"email":"zoe@example.com","role":"agent"}`},
		{http.MethodPost, "/api/v1/tenant/invitations/" + other + "/resend", ""},
		{http.MethodDelete, "/api/v1/tenant/invitations/" + other, ""},
	} {
		t.Run(op.method+" "+op.path, func(t *testing.T) {
			anon := e.Anon().Do(op.method, op.path, op.body)
			require.Equal(t, "unauthorized", testkit.Code(t, anon, http.StatusUnauthorized))
			require.Equal(t, "no_active_tenant", testkit.Code(t, someone.Do(op.method, op.path, op.body), http.StatusForbidden))
		})
	}
}
