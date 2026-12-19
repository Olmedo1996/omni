package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

// prodEnv is a complete production configuration whose secrets are recognisable, so the
// tests can check that no output repeats them.
func prodEnv(over map[string]string) func(string) string {
	m := map[string]string{
		"APP_ENV":                 "production",
		"DATABASE_URL":            "postgres://omni_api:app-secret-value@db/omni",
		"MIGRATION_DATABASE_URL":  "postgres://omni:owner-secret-value@db/omni",
		"APP_DB_PASSWORD":         "app-secret-value-long",
		"VALKEY_URL":              "redis://:valkey-secret-value@valkey:6379/0",
		"RATE_LIMIT_KEY":          "ratelimit-secret-value-0123456789abcdef",
		"APP_PUBLIC_URL":          "https://omni.example.com",
		"AUTH_SECRET":             "auth-secret-value-0123456789abcdef0123",
		"SMTP_HOST":               "smtp.example.com",
		"SMTP_FROM":               "Omni <no-reply@example.com>",
		"SMTP_PASSWORD":           "smtp-secret-value",
		"SECRETS_ENCRYPTION_KEYS": "1:" + base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")),
		"OMNI_VERSION":            "v0.1.0",
	}
	for k, v := range over {
		m[k] = v
	}
	return func(k string) string { return m[k] }
}

func requireNoSecrets(t *testing.T, out string) {
	t.Helper()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	for _, s := range []string{"secret-value", strings.TrimRight(key, "=")} {
		require.NotContains(t, out, s)
	}
}

func TestConfigCheck_OK(t *testing.T) {
	var out, errOut bytes.Buffer
	require.NoError(t, configCmd(context.Background(), []string{"check"}, prodEnv(nil), &out, &errOut))
	require.Contains(t, out.String(), "ok    config api")
	require.Contains(t, out.String(), "ok    config worker")
	require.Contains(t, out.String(), "ok    config migrate")
	require.Contains(t, out.String(), "config check: ok")
	require.Contains(t, out.String(), "note  WIDGET_PUBLIC_URL is not set")
	requireNoSecrets(t, out.String())

	out.Reset()
	require.NoError(t, configCmd(context.Background(), []string{"check"},
		prodEnv(map[string]string{"WIDGET_PUBLIC_URL": "https://chat.example.com"}), &out, &errOut))
	require.NotContains(t, out.String(), "WIDGET_PUBLIC_URL")
}

func TestConfigCheck_ReportsEveryProblemWithoutValues(t *testing.T) {
	var out bytes.Buffer
	err := configCmd(context.Background(), []string{"check"}, prodEnv(map[string]string{
		"AUTH_SECRET":            "",
		"MIGRATION_DATABASE_URL": "",
		"OMNI_VERSION":           "latest",
	}), &out, &bytes.Buffer{})
	require.ErrorIs(t, err, errCheckFailed)
	s := out.String()
	require.Contains(t, s, "FAIL  OMNI_VERSION")
	require.Contains(t, s, "FAIL  config api")
	require.Contains(t, s, "AUTH_SECRET is required")
	require.Contains(t, s, "FAIL  config migrate")
	require.Contains(t, s, "MIGRATION_DATABASE_URL is required")
	require.NotContains(t, s, "config check: ok")
	requireNoSecrets(t, s)
}

func TestConfigCheck_ConnectReportsUnreachableServices(t *testing.T) {
	var out bytes.Buffer
	// Port 1 on loopback refuses at once: every connection fails, without secrets in the output.
	err := configCmd(context.Background(), []string{"check", "--connect"}, prodEnv(map[string]string{
		"DATABASE_URL":           "postgres://omni_api:app-secret-value@127.0.0.1:1/omni?connect_timeout=2",
		"MIGRATION_DATABASE_URL": "postgres://omni:owner-secret-value@127.0.0.1:1/omni?connect_timeout=2",
		"VALKEY_URL":             "redis://:valkey-secret-value@127.0.0.1:1/0",
		"SMTP_HOST":              "127.0.0.1",
		"SMTP_PORT":              "1",
	}), &out, &bytes.Buffer{})
	require.ErrorIs(t, err, errCheckFailed)
	s := out.String()
	for _, name := range []string{"database (application user)", "valkey", "smtp", "database (owner of the tables)"} {
		require.Contains(t, s, "FAIL  "+name)
	}
	requireNoSecrets(t, s)
}

func TestConfigSecrets(t *testing.T) {
	var a, b bytes.Buffer
	require.NoError(t, configCmd(context.Background(), []string{"secrets"}, prodEnv(nil), &a, &bytes.Buffer{}))
	require.NoError(t, configCmd(context.Background(), []string{"secrets"}, prodEnv(nil), &b, &bytes.Buffer{}))
	require.NotEqual(t, a.String(), b.String(), "new values every time")

	got := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(a.String()), "\n") {
		k, v, ok := strings.Cut(l, "=")
		require.True(t, ok, l)
		got[k] = v
	}
	for _, k := range []string{"AUTH_SECRET", "RATE_LIMIT_KEY", "POSTGRES_PASSWORD", "APP_DB_PASSWORD", "VALKEY_PASSWORD", "S3_SECRET_KEY"} {
		require.Len(t, got[k], 64, k)
	}
	_, err := credcrypt.NewKeyring(got["SECRETS_ENCRYPTION_KEYS"])
	require.NoError(t, err, "a valid keyring")
	require.NotEmpty(t, got["VAPID_PUBLIC_KEY"])
	require.NotEmpty(t, got["VAPID_PRIVATE_KEY"])

	// The generated values pass the production checks.
	var out bytes.Buffer
	require.NoError(t, configCmd(context.Background(), []string{"check"}, prodEnv(map[string]string{
		"AUTH_SECRET": got["AUTH_SECRET"], "RATE_LIMIT_KEY": got["RATE_LIMIT_KEY"],
		"SECRETS_ENCRYPTION_KEYS": got["SECRETS_ENCRYPTION_KEYS"], "APP_DB_PASSWORD": got["APP_DB_PASSWORD"],
		"VAPID_PUBLIC_KEY": got["VAPID_PUBLIC_KEY"], "VAPID_PRIVATE_KEY": got["VAPID_PRIVATE_KEY"],
	}), &out, &bytes.Buffer{}), out.String())
}

func TestConfigCmd_Usage(t *testing.T) {
	for _, args := range [][]string{{}, {"nope"}, {"secrets", "x"}, {"check", "x"}} {
		require.ErrorIs(t, configCmd(context.Background(), args, prodEnv(nil), &bytes.Buffer{}, &bytes.Buffer{}), errUsage, "%v", args)
	}
}

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/readyz", r.URL.Path)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	getenv := func(string) string { return "" }

	require.NoError(t, healthcheck(context.Background(), []string{"--url", srv.URL + "/readyz"}, getenv, &bytes.Buffer{}))
	status = http.StatusServiceUnavailable
	require.Error(t, healthcheck(context.Background(), []string{"--url", srv.URL + "/readyz"}, getenv, &bytes.Buffer{}))
	require.Error(t, healthcheck(context.Background(), []string{"--url", "http://127.0.0.1:1/readyz"}, getenv, &bytes.Buffer{}))
	require.ErrorIs(t, healthcheck(context.Background(), []string{"extra"}, getenv, &bytes.Buffer{}), errUsage)
}
