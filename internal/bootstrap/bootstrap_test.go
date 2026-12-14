package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
)

func TestPublicAuthRoute(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/v1/auth/login":                     true,
		"/api/v1/auth/signup":                    true,
		"/api/v1/auth/password/reset":            true,
		"/api/v1/auth/email-verification/resend": true,
		"/api/v1/auth/logout":                    false,
		"/api/v1/auth/anything-new":              false,
		"/api/v1/me":                             false,
		"/api/v1/me/password":                    false,
		"/api/v1/invitations/preview":            true,
		"/api/v1/invitations/accept-new":         true,
		"/api/v1/invitations/accept":             false,
		"/api/v1/setup":                          true,
		"/api/v1/tenants":                        false,
		"/api/v1/me/active-tenant":               false,
		"/api/v1/auth/sso/discover":              true,
		"/api/v1/auth/sso/callback":              false,
	} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		require.Equal(t, want, bootstrap.PublicAuthRoute(r), path)
	}
	require.False(t, bootstrap.PublicAuthRoute(httptest.NewRequest(http.MethodDelete, "/api/v1/auth/login", nil)))
}

// Every auth, invitation and setup route of the contract is classified: public (Origin
// check only) or protected (logout, accepting with a session). A new route under those
// prefixes makes this fail until someone decides which it is.
func TestPublicAuthRoute_CoversTheContract(t *testing.T) {
	protected := map[string]bool{
		"/api/v1/auth/logout": true, "/api/v1/invitations/accept": true,
		// Spec 0022: GET only (the browser navigates to them), never a POST.
		"/api/v1/auth/sso/tenants/{tenant_id}": true, "/api/v1/auth/sso/start": true, "/api/v1/auth/sso/callback": true,
	}
	raw, err := os.ReadFile("../../contracts/openapi/openapi.yaml")
	require.NoError(t, err)
	paths := regexp.MustCompile(`(?m)^  (/api/v1/(?:auth/|invitations/|setup)[^:]*):`).FindAllStringSubmatch(string(raw), -1)
	require.NotEmpty(t, paths)
	for _, m := range paths {
		public := bootstrap.PublicAuthRoute(httptest.NewRequest(http.MethodPost, m[1], nil))
		require.True(t, public != protected[m[1]], "classify %s in bootstrap.publicAuthRoutes or here", m[1])
	}
}
