//go:build integration

package bootstrap_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

const devOrigin = "http://localhost:5173"

// loadConfig returns the configuration of env as the process would load it, with the
// production variables filled.
func loadConfig(t *testing.T, env config.Env) config.Config {
	t.Helper()
	vars := map[string]string{
		"APP_ENV": string(env), "DATABASE_URL": "postgres://unused", "APP_PUBLIC_URL": devOrigin,
		"VALKEY_URL": "redis://unused", "RATE_LIMIT_KEY": "0123456789abcdef0123456789abcdef",
		"AUTH_SECRET": "0123456789abcdef0123456789abcdef", "SMTP_HOST": "localhost", "SMTP_FROM": "no-reply@omni.local",
	}
	// A key made at run time: production refuses the public development key.
	vars["SECRETS_ENCRYPTION_KEYS"] = "1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	cfg, err := config.LoadFrom(config.RoleAPI, func(k string) string { return vars[k] })
	require.NoError(t, err)
	cfg.ValkeyURL = ""
	return cfg
}

func countDevUsers(t *testing.T, d *testdb.DB) int {
	t.Helper()
	var n int
	require.NoError(t, d.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM users WHERE email = 'dev@omni.local' AND email_verified_at IS NOT NULL`).Scan(&n))
	return n
}

// login posts the development credentials and returns the cookies.
func login(t *testing.T, h http.Handler, password string) (*httptest.ResponseRecorder, []*http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"dev@omni.local","password":"`+password+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", devOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, rec.Result().Cookies()
}

func getWith(t *testing.T, h http.Handler, path string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Spec 0003: in development dev@omni.local exists, verified, with DEV_USER_PASSWORD; the
// API needs a real login (no more development authenticator).
func TestDevUser_LoginAndMe(t *testing.T) {
	d := testdb.NewMigrated(t)
	cfg := loadConfig(t, config.Development)
	h, err := bootstrap.Build(context.Background(), cfg, d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)

	require.Equal(t, http.StatusUnauthorized, get(t, h, "/api/v1/me").Code, "no session, no user")

	rec, _ := login(t, h, "wrong-password-here")
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec, cookies := login(t, h, "omni-dev-password")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Len(t, cookies, 2)

	rec = getWith(t, h, "/api/v1/me", cookies)
	require.Equal(t, http.StatusOK, rec.Code)
	var me struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Locale        string `json:"locale"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
	require.Equal(t, "dev@omni.local", me.Email)
	require.True(t, me.EmailVerified)
	require.Equal(t, "es", me.Locale)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	// Starting again reuses the same user and keeps the password.
	cfg.Auth.DevUserPassword = "another-dev-password"
	h, err = bootstrap.Build(context.Background(), cfg, d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)
	require.Equal(t, 1, countDevUsers(t, d))
	rec, _ = login(t, h, "another-dev-password")
	require.Equal(t, http.StatusOK, rec.Code, "a changed DEV_USER_PASSWORD is applied")
}

func TestDevUser_OnlyInDevelopment(t *testing.T) {
	for _, env := range []config.Env{config.Production, config.Test} {
		t.Run(string(env), func(t *testing.T) {
			d := testdb.NewMigrated(t)
			h, err := bootstrap.Build(context.Background(), loadConfig(t, env), d.AppPool, bootstrap.Infra{}, discard)
			require.NoError(t, err)
			rec := get(t, h, "/api/v1/me")
			require.Equal(t, http.StatusUnauthorized, rec.Code)
			require.Equal(t, "unauthorized", problem(t, rec)["code"])
			require.Zero(t, countDevUsers(t, d), "no dev user outside development")
		})
	}
}

// Spec 0003 §4: a revoked session answers 401 and the response deletes the cookies.
func TestLogout_RevokesAndClearsCookies(t *testing.T) {
	d := testdb.NewMigrated(t)
	h, err := bootstrap.Build(context.Background(), loadConfig(t, config.Development), d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)
	_, cookies := login(t, h, "omni-dev-password")

	var csrfToken string
	for _, c := range cookies {
		if c.Name == "omni_csrf" {
			csrfToken = c.Value
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Origin", devOrigin)
	req.Header.Set("X-CSRF-Token", csrfToken)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code)

	rec = getWith(t, h, "/api/v1/me", cookies)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	cleared := map[string]int{}
	for _, c := range rec.Result().Cookies() {
		cleared[c.Name] = c.MaxAge
	}
	require.Equal(t, map[string]int{"omni_session": -1, "omni_csrf": -1}, cleared)
}

// Spec 0003 §5: with a session, a request that changes data needs the X-CSRF-Token.
func TestCSRF_LogoutWithoutTokenIsForbidden(t *testing.T) {
	d := testdb.NewMigrated(t)
	h, err := bootstrap.Build(context.Background(), loadConfig(t, config.Development), d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)
	_, cookies := login(t, h, "omni-dev-password")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.Header.Set("Origin", devOrigin)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code)
	require.Equal(t, "csrf_failed", problem(t, rec)["code"])
	require.Equal(t, http.StatusOK, getWith(t, h, "/api/v1/me", cookies).Code, "the session is still valid")
}

// Spec 0003 §11: the CSRF token of another session and a foreign Origin are refused, also on
// the public login route; the right token from the dashboard origin passes.
func TestCSRF_OtherSessionTokenAndForeignOrigin(t *testing.T) {
	d := testdb.NewMigrated(t)
	h, err := bootstrap.Build(context.Background(), loadConfig(t, config.Development), d.AppPool, bootstrap.Infra{}, discard)
	require.NoError(t, err)
	_, a := login(t, h, "omni-dev-password")
	_, b := login(t, h, "omni-dev-password")
	cookie := func(cs []*http.Cookie, name string) *http.Cookie {
		for _, c := range cs {
			if c.Name == name {
				return c
			}
		}
		t.Fatalf("no cookie %s", name)
		return nil
	}
	revokeOthers := func(origin, token string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/sessions/revoke-others", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(cookie(a, "omni_session"))
		req.AddCookie(cookie(a, "omni_csrf"))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	require.Equal(t, http.StatusForbidden, revokeOthers(devOrigin, cookie(b, "omni_csrf").Value), "token of another session")
	require.Equal(t, http.StatusForbidden, revokeOthers("https://evil.example", cookie(a, "omni_csrf").Value), "foreign Origin")
	require.Equal(t, http.StatusOK, getWith(t, h, "/api/v1/me", b).Code, "nothing was revoked")
	require.Equal(t, http.StatusNoContent, revokeOthers(devOrigin, cookie(a, "omni_csrf").Value))
	require.Equal(t, http.StatusUnauthorized, getWith(t, h, "/api/v1/me", b).Code)

	rec := post(t, h, "/api/v1/auth/login", `{"email":"dev@omni.local","password":"omni-dev-password"}`, "Origin", "https://evil.example")
	require.Equal(t, http.StatusForbidden, rec.Code, "login from a foreign origin")
}
