//go:build integration

package tenancy_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

var setupCodeLog = regexp.MustCompile(`"setup_code":"([A-Z2-7-]+)"`)

// setupCode reads the installation code from the startup warning.
func (e *env) setupCode() string {
	e.t.Helper()
	m := setupCodeLog.FindStringSubmatch(e.logs.String())
	require.NotNil(e.t, m, "no setup code in the logs: %s", e.logs.String())
	return m[1]
}

func setupBody(sc, email, password string) string {
	return `{"code":"` + sc + `","email":"` + email + `","display_name":"Ana","password":"` + password + `","tenant_name":"Acme","time_zone":"Europe/Madrid"}`
}

func (e *env) setupAvailable() bool {
	e.t.Helper()
	return decode[struct {
		Available bool `json:"available"`
	}](e.t, e.anon().do(http.MethodGet, "/api/v1/setup", ""), http.StatusOK).Available
}

// Acceptance criterion: a new installation logs the code once; /setup with it creates
// the first admin and company, then closes.
func TestSetup_FirstAdmin(t *testing.T) {
	e := newEnv(t)
	sc := e.setupCode()
	require.Contains(t, e.logs.String(), `"setup_url":"`+origin+`/setup"`)
	require.True(t, e.setupAvailable())

	require.Equal(t, "invalid_setup_code", code(t, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody("AAAA-AAAA-AAAA-AAAA-AAAA", "ana@example.com", password)), http.StatusForbidden))

	c := e.anon()
	req := strings.ToLower(strings.ReplaceAll(sc, "-", " ")) // case and dashes do not matter
	rec := c.do(http.MethodPost, "/api/v1/setup", setupBody(req, "ana@example.com", password))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Empty(t, rec.Result().Cookies(), "no session: the page leads to the login")
	require.False(t, e.setupAvailable())

	ana := e.login("ana@example.com")
	mine := decode[myTenants](t, ana.do(http.MethodGet, "/api/v1/me/tenants", ""), http.StatusOK)
	require.Len(t, mine.Items, 1)
	require.Equal(t, "Acme", mine.Items[0].Name)
	require.Equal(t, "admin", mine.Items[0].Role)
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants WHERE time_zone = 'Europe/Madrid' AND default_locale = 'es'`))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM users WHERE email = 'ana@example.com' AND email_verified_at IS NOT NULL`))

	require.Equal(t, "setup_done", code(t, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody(sc, "max@example.com", password)), http.StatusConflict))

	logs := e.logs.String()
	require.Equal(t, 1, strings.Count(logs, sc), "the code only appears in the startup warning")
	require.Contains(t, logs, "installation.setup_completed")
	require.NotContains(t, logs, "ana@example.com")
	require.NotContains(t, logs, password)
}

// /setup never claims an existing account: 409 and nothing changes.
func TestSetup_ExistingEmailRollsBack(t *testing.T) {
	e := newEnv(t)
	sc := e.setupCode()
	e.user("ana@example.com")
	require.Equal(t, "account_exists", code(t, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody(sc, "ana@example.com", password)), http.StatusConflict))
	require.True(t, e.setupAvailable())
	require.Zero(t, e.count(`SELECT count(*) FROM tenants`))
}

func TestSetup_Validation(t *testing.T) {
	e := newEnv(t)
	sc := e.setupCode()
	require.Equal(t, http.StatusUnprocessableEntity, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody(sc, "ana@example.com", "short")).Code)
	rec := e.anon().do(http.MethodPost, "/api/v1/setup", `{"code":"`+sc+`","email":"ana@example.com","display_name":"Ana","password":"`+password+`","tenant_name":"  "}`)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "tenant_name")
	require.True(t, e.setupAvailable())
}

// Creating a company by any path closes /setup, and a configured installation logs no
// code at startup.
func TestSetup_ClosedByAnyCompany(t *testing.T) {
	e := newEnv(t)
	e.user("ana@example.com")
	ana := e.login("ana@example.com")
	require.Equal(t, http.StatusCreated, ana.do(http.MethodPost, "/api/v1/tenants", `{"name":"Acme"}`).Code)
	require.False(t, e.setupAvailable())

	e.logs.Reset()
	e.build()
	require.NotContains(t, e.logs.String(), "setup_code")
}

// Spec 0004 §7: 10 attempts every 15 minutes per IP.
func TestSetup_RateLimitPerIP(t *testing.T) {
	e := newEnv(t)
	e.withValkey()
	for range 10 {
		require.Equal(t, http.StatusForbidden, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody("WRONG", "ana@example.com", password)).Code)
	}
	require.Equal(t, "rate_limited", code(t, e.anon().do(http.MethodPost, "/api/v1/setup", setupBody("WRONG", "ana@example.com", password)), http.StatusTooManyRequests))
}

// In development the development user is admin of "Empresa demo" (idempotent) and the
// installation is configured.
func TestDevelopment_DemoCompany(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Env = config.Development; c.Auth.DevUserPassword = password })
	e.build() // twice: idempotent
	require.NotContains(t, e.logs.String(), "setup_code")
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants t JOIN memberships m ON m.tenant_id = t.id
		JOIN users u ON u.id = m.user_id WHERE t.name = 'Empresa demo' AND m.role = 'admin' AND u.email = 'dev@omni.local'`))
	require.Equal(t, 1, e.count(`SELECT count(*) FROM tenants`))
	require.False(t, e.setupAvailable())
}
