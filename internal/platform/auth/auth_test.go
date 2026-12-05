package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
)

type fixed struct{ p auth.Principal }

func (f fixed) Authenticate(*http.Request) (auth.Principal, bool) { return f.p, true }

func principalSeenBy(a auth.Authenticator) (auth.Principal, bool) {
	var p auth.Principal
	var ok bool
	h := auth.Middleware(a)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		p, ok = auth.PrincipalFrom(r.Context())
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	return p, ok
}

func TestMiddleware_Anonymous(t *testing.T) {
	_, ok := principalSeenBy(auth.Anonymous{})
	require.False(t, ok)
}

func TestMiddleware_StoresPrincipal(t *testing.T) {
	want := auth.Principal{UserID: uuid.New()}
	got, ok := principalSeenBy(fixed{p: want})
	require.True(t, ok)
	require.Equal(t, want, got)
}
