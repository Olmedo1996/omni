package auth_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
)

type fixed struct {
	p   auth.Principal
	ok  bool
	err error
}

func (f fixed) Authenticate(*http.Request) (auth.Principal, bool, error) { return f.p, f.ok, f.err }

func serve(a auth.Authenticator) (rec *httptest.ResponseRecorder, p auth.Principal, ok, called bool) {
	h := auth.Middleware(a, slog.New(slog.NewTextHandler(io.Discard, nil)))(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		called = true
		p, ok = auth.PrincipalFrom(r.Context())
	}))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec, p, ok, called
}

func TestMiddleware_Anonymous(t *testing.T) {
	_, _, ok, called := serve(auth.Anonymous{})
	require.True(t, called)
	require.False(t, ok)
}

func TestMiddleware_StoresPrincipal(t *testing.T) {
	want := auth.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	_, got, ok, _ := serve(fixed{p: want, ok: true})
	require.True(t, ok)
	require.Equal(t, want, got)
}

// Spec 0003: a database outage while checking the session is a 503, not an anonymous
// request (which would answer 401 and clear the cookies of every user).
func TestMiddleware_ErrorIs503(t *testing.T) {
	rec, _, _, called := serve(fixed{err: errors.New("db down")})
	require.False(t, called)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":"service_unavailable"`)
}
