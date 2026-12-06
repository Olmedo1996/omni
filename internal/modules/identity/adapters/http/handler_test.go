package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	identityhttp "github.com/Olmedo1996/omni/internal/modules/identity/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/csrf"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

var (
	uid     = uuid.MustParse("0193a6a4-0000-7000-8000-000000000001")
	sid     = uuid.MustParse("0193a6a4-0000-7000-8000-0000000000aa")
	secret  = []byte("0123456789abcdef0123456789abcdef")
	devUser = domain.User{ID: uid, Email: "dev@omni.local", DisplayName: "Dev", Locale: "es", TimeZone: "UTC", EmailVerified: true}
)

// stub implements the use cases the handler calls.
type stub struct {
	identityhttp.UseCases // methods a test does not set panic
	signup                app.SignupInput
	user                  domain.User
	err                   error
	login                 app.LoginResult
	gotEmail              string
	gotIP                 string
	loggedOut             app.Authenticated
}

func (s *stub) GetMe(context.Context, uuid.UUID) (domain.User, error) { return s.user, s.err }
func (s *stub) Login(_ context.Context, email, _ string, c app.Client) (app.LoginResult, error) {
	s.gotEmail, s.gotIP = email, c.IP.String()
	return s.login, s.err
}
func (s *stub) Logout(_ context.Context, a app.Authenticated) error { s.loggedOut = a; return s.err }
func (s *stub) Signup(_ context.Context, in app.SignupInput, _ app.Client) error {
	s.signup = in
	return s.err
}

type fixed struct{ p *auth.Principal }

func (f fixed) Authenticate(*http.Request) (auth.Principal, bool, error) {
	if f.p == nil {
		return auth.Principal{}, false, nil
	}
	return *f.p, true, nil
}

func serve(t *testing.T, uc identityhttp.UseCases, p *auth.Principal, secure bool, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	r := chi.NewRouter()
	r.Use(auth.Middleware(fixed{p: p}, discard), identityhttp.RequestInfo(nil))
	identityhttp.HandlerFromMux(identityhttp.NewStrictHandlerWithOptions(identityhttp.NewServer(uc, identityhttp.Cookies{Secure: secure, Secret: secret}), nil,
		identityhttp.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
			ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(discard),
		}), r)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "203.0.113.7:4000"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	var p map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	require.NotContains(t, rec.Body.String(), "connection refused")
	return p["code"].(string)
}

func TestGetMe(t *testing.T) {
	signedIn := &auth.Principal{UserID: uid, SessionID: sid}
	rec := serve(t, &stub{user: devUser}, signedIn, true, http.MethodGet, "/api/v1/me", "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"id":"0193a6a4-0000-7000-8000-000000000001","email":"dev@omni.local","display_name":"Dev","locale":"es","time_zone":"UTC","email_verified":true}`, rec.Body.String())

	rec = serve(t, &stub{err: errors.New("must not be called")}, nil, true, http.MethodGet, "/api/v1/me", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "unauthorized", problemCode(t, rec))

	rec = serve(t, &stub{err: domain.ErrUserNotFound}, signedIn, true, http.MethodGet, "/api/v1/me", "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = serve(t, &stub{err: errors.New("connection refused")}, signedIn, true, http.MethodGet, "/api/v1/me", "")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "service_unavailable", problemCode(t, rec))
}

func cookies(rec *httptest.ResponseRecorder) map[string]*http.Cookie {
	out := map[string]*http.Cookie{}
	for _, c := range rec.Result().Cookies() {
		out[c.Name] = c
	}
	return out
}

// Spec 0003 §5: session cookie HttpOnly, CSRF cookie readable, both Secure + SameSite=Lax
// + Path=/ + 30 days, with the __Host- prefix; plain names without Secure in development.
func TestLogin_SetsCookies(t *testing.T) {
	uc := &stub{login: app.LoginResult{User: devUser, SessionID: sid, Token: "session-token"}}
	rec := serve(t, uc, nil, true, http.MethodPost, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"x"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "dev@omni.local", uc.gotEmail)
	require.Equal(t, "203.0.113.7", uc.gotIP)
	require.Contains(t, rec.Body.String(), `"email":"dev@omni.local"`)

	c := cookies(rec)
	s, x := c["__Host-omni_session"], c["__Host-omni_csrf"]
	require.NotNil(t, s)
	require.NotNil(t, x)
	require.Equal(t, "session-token", s.Value)
	require.True(t, s.HttpOnly)
	require.False(t, x.HttpOnly)
	require.Equal(t, csrf.Token(secret, sid), x.Value)
	for _, ck := range []*http.Cookie{s, x} {
		require.True(t, ck.Secure)
		require.Equal(t, http.SameSiteLaxMode, ck.SameSite)
		require.Equal(t, "/", ck.Path)
		require.Equal(t, int((30 * 24 * time.Hour).Seconds()), ck.MaxAge)
	}

	rec = serve(t, uc, nil, false, http.MethodPost, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"x"}`)
	c = cookies(rec)
	require.NotNil(t, c["omni_session"])
	require.False(t, c["omni_session"].Secure)
	require.NotNil(t, c["omni_csrf"])
}

func TestLogin_Errors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrInvalidCredentials, 401, "invalid_credentials"},
		{domain.ErrEmailNotVerified, 403, "email_not_verified"},
		{&domain.RateLimitedError{RetryAfter: 90 * time.Second}, 429, "rate_limited"},
		{domain.FieldErr("email", domain.CodeInvalidEmail), 422, "validation_failed"},
		{domain.ErrBusy, 503, "service_unavailable"},
	}
	for _, tt := range tests {
		rec := serve(t, &stub{err: tt.err}, nil, true, http.MethodPost, "/api/v1/auth/login", `{"email":"a@example.com","password":"x"}`)
		require.Equal(t, tt.status, rec.Code, tt.code)
		require.Equal(t, tt.code, problemCode(t, rec))
		require.Empty(t, rec.Result().Cookies())
		if tt.status == 429 {
			require.Equal(t, "90", rec.Header().Get("Retry-After"))
		}
	}
}

func TestLogout(t *testing.T) {
	uc := &stub{}
	rec := serve(t, uc, &auth.Principal{UserID: uid, SessionID: sid}, true, http.MethodPost, "/api/v1/auth/logout", "")
	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Equal(t, app.Authenticated{UserID: uid, SessionID: sid}, uc.loggedOut)
	c := cookies(rec)
	require.Equal(t, -1, c["__Host-omni_session"].MaxAge)
	require.Equal(t, -1, c["__Host-omni_csrf"].MaxAge)

	// Without a session: also 204 (idempotent).
	rec = serve(t, &stub{err: errors.New("must not be called")}, nil, true, http.MethodPost, "/api/v1/auth/logout", "")
	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestSignup(t *testing.T) {
	uc := &stub{}
	rec := serve(t, uc, nil, true, http.MethodPost, "/api/v1/auth/signup",
		`{"email":"ana@example.com","display_name":"Ana","password":"correct horse battery","time_zone":"Europe/Madrid"}`,
		"Accept-Language", "en-US,en;q=0.9")
	require.Equal(t, http.StatusAccepted, rec.Code)
	require.JSONEq(t, `{"status":"accepted"}`, rec.Body.String())
	require.Equal(t, app.SignupInput{Email: "ana@example.com", DisplayName: "Ana", Password: "correct horse battery", TimeZone: "Europe/Madrid", Locale: "en"}, uc.signup)

	rec = serve(t, &stub{err: domain.ErrSignupDisabled}, nil, true, http.MethodPost, "/api/v1/auth/signup", `{"email":"a@example.com","display_name":"A","password":"x"}`)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "signup_disabled", problemCode(t, rec))

	rec = serve(t, &stub{err: domain.FieldErr("password", domain.CodePasswordTooShort)}, nil, true, http.MethodPost, "/api/v1/auth/signup", `{"email":"a@example.com","display_name":"A","password":"x"}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	require.Contains(t, rec.Body.String(), `"errors":[{"field":"password","code":"password_too_short"}]`)
}
