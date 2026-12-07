package csrf_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
)

var (
	secret  = []byte("0123456789abcdef0123456789abcdef")
	session = uuid.MustParse("0193a6a4-0000-7000-8000-000000000001")
	origin  = "https://app.example.com"
)

func TestToken(t *testing.T) {
	tok := csrf.Token(secret, session)
	require.Regexp(t, `^[A-Za-z0-9_-]{43}$`, tok, "HMAC-SHA256 in base64url without padding")
	require.Equal(t, tok, csrf.Token(secret, session), "deterministic")
	require.NotEqual(t, tok, csrf.Token(secret, uuid.New()), "per session")
	require.NotEqual(t, tok, csrf.Token([]byte("another-secret-another-secret-xx"), session), "per secret")
}

type req struct {
	method, path, origin, fetchSite, token string
	session                                bool
}

func do(t *testing.T, rq req) (int, string) {
	t.Helper()
	public := func(r *http.Request) bool { return r.URL.Path == "/api/v1/auth/login" }
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := csrf.Protect(secret, origin, public, slog.New(slog.NewTextHandler(io.Discard, nil)))(next)
	r := httptest.NewRequest(rq.method, rq.path, nil)
	if rq.origin != "" {
		r.Header.Set("Origin", rq.origin)
	}
	if rq.fetchSite != "" {
		r.Header.Set("Sec-Fetch-Site", rq.fetchSite)
	}
	if rq.token != "" {
		r.Header.Set("X-CSRF-Token", rq.token)
	}
	if rq.session {
		r = r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{UserID: uuid.New(), SessionID: session}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var body struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Code
}

func TestProtect(t *testing.T) {
	good := csrf.Token(secret, session)
	tests := []struct {
		name string
		req  req
		want int
	}{
		{"GET is not checked", req{method: http.MethodGet, path: "/api/v1/me"}, 204},
		{"HEAD is not checked", req{method: http.MethodHead, path: "/api/v1/me"}, 204},
		{"OPTIONS is not checked", req{method: http.MethodOptions, path: "/api/v1/me"}, 204},
		{"POST without Origin nor Sec-Fetch-Site", req{method: http.MethodPost, path: "/api/v1/auth/login"}, 403},
		{"POST from a foreign Origin", req{method: http.MethodPost, path: "/api/v1/auth/login", origin: "https://evil.example"}, 403},
		{"POST cross-site even with right Origin spoof absent", req{method: http.MethodPost, path: "/api/v1/auth/login", fetchSite: "cross-site"}, 403},
		{"public POST with Origin", req{method: http.MethodPost, path: "/api/v1/auth/login", origin: origin}, 204},
		{"public POST same-origin fetch", req{method: http.MethodPost, path: "/api/v1/auth/login", fetchSite: "same-origin"}, 204},
		{"public POST with a session but no token", req{method: http.MethodPost, path: "/api/v1/auth/login", origin: origin, session: true}, 204},
		{"protected POST with session and token", req{method: http.MethodPatch, path: "/api/v1/me", origin: origin, session: true, token: good}, 204},
		{"protected POST with session, no token", req{method: http.MethodPatch, path: "/api/v1/me", origin: origin, session: true}, 403},
		{"protected POST with token of another session", req{method: http.MethodDelete, path: "/api/v1/me/sessions/x", origin: origin, session: true, token: csrf.Token(secret, uuid.New())}, 403},
		{"protected POST without session (handler answers 401)", req{method: http.MethodPost, path: "/api/v1/auth/logout", origin: origin}, 204},
		{"foreign Origin wins over same-origin fetch", req{method: http.MethodPost, path: "/api/v1/auth/login", origin: "https://evil.example", fetchSite: "same-origin"}, 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, problem := do(t, tt.req)
			require.Equal(t, tt.want, code)
			if tt.want == 403 {
				require.Equal(t, "csrf_failed", problem)
			}
		})
	}
}
