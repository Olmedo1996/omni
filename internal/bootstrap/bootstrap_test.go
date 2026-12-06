package bootstrap_test

import (
	"net/http"
	"net/http/httptest"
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
		"/api/v1/me":                             false,
		"/api/v1/me/password":                    false,
	} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		require.Equal(t, want, bootstrap.PublicAuthRoute(r), path)
	}
}
