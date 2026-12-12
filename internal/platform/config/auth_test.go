package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

// prodAuth completes a production environment for the roles that serve HTTP or work jobs.
func prodAuth(extra map[string]string) map[string]string {
	m := map[string]string{
		"APP_ENV":        "production",
		"DATABASE_URL":   "postgres://u:p@localhost:5432/db",
		"APP_PUBLIC_URL": "https://app.example.com",
		"AUTH_SECRET":    "0123456789abcdef0123456789abcdef-secret",
		"SMTP_HOST":      "smtp.example.com",
		"SMTP_FROM":      "omni <no-reply@example.com>",
		// 32 bytes of 0x07 (base64): only for tests.
		"SECRETS_ENCRYPTION_KEYS": "1:BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc=",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestLoad_AuthProductionRequires(t *testing.T) {
	for _, key := range []string{"APP_PUBLIC_URL", "AUTH_SECRET", "SMTP_HOST", "SMTP_FROM"} {
		for _, role := range []config.Role{config.RoleAPI, config.RoleWorker, config.RoleAll} {
			t.Run(key+"/"+string(role), func(t *testing.T) {
				m := prodAuth(map[string]string{key: "", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db"})
				_, err := config.LoadFrom(role, env(m))
				require.ErrorContains(t, err, key)
			})
		}
	}
	// migrate does not need them.
	_, err := config.LoadFrom(config.RoleMigrate, env(map[string]string{"MIGRATION_DATABASE_URL": "postgres://o@localhost/db"}))
	require.NoError(t, err)
}

func TestLoad_AuthProduction(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{
		"SIGNUP_ENABLED": "true", "SMTP_PORT": "465", "SMTP_TLS": "tls", "AUTH_HASH_CONCURRENCY": "8",
		"SMTP_USERNAME": "u", "SMTP_PASSWORD": "p",
	})))
	require.NoError(t, err)
	require.Equal(t, "https://app.example.com", cfg.Auth.PublicURL.String())
	require.Equal(t, "https://app.example.com", cfg.Auth.PublicOrigin())
	require.True(t, cfg.Auth.SignupEnabled)
	require.True(t, cfg.Auth.TenantCreationEnabled, "defaults to SIGNUP_ENABLED")
	require.Equal(t, 8, cfg.Auth.HashConcurrency)
	require.True(t, cfg.Auth.SecureCookies())
	require.Equal(t, config.SMTP{Host: "smtp.example.com", Port: 465, Username: "u", Password: "p", From: "omni <no-reply@example.com>", TLS: config.SMTPTLS, Timeout: 10 * time.Second}, cfg.SMTP)
}

func TestLoad_AuthDevelopmentDefaults(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAll, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://u@localhost/db", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db",
		"APP_PUBLIC_URL": "", "AUTH_SECRET": "", "SMTP_HOST": "", "SMTP_FROM": "",
	}))
	require.NoError(t, err)
	require.Equal(t, "http://localhost:5173", cfg.Auth.PublicURL.String())
	require.Len(t, cfg.Auth.Secret, 32, "a fixed, known development secret")
	require.False(t, cfg.Auth.SignupEnabled)
	require.False(t, cfg.Auth.TenantCreationEnabled)
	require.Equal(t, 4, cfg.Auth.HashConcurrency)
	require.Equal(t, "omni-dev-password", cfg.Auth.DevUserPassword)
	require.False(t, cfg.Auth.SecureCookies(), "http://localhost has no Secure cookies")
	require.Equal(t, config.SMTP{Host: "localhost", Port: 1025, From: "omni <no-reply@omni.local>", TLS: config.SMTPNone, Timeout: 10 * time.Second}, cfg.SMTP)
}

func TestLoad_AuthDevUserPasswordOnlyInDevelopment(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"DEV_USER_PASSWORD": "x-x-x-x-x-x"})))
	require.NoError(t, err)
	require.Empty(t, cfg.Auth.DevUserPassword)
}

func TestLoad_AuthInvalid(t *testing.T) {
	tests := map[string]map[string]string{
		"short AUTH_SECRET":        {"AUTH_SECRET": "short"},
		"relative APP_PUBLIC_URL":  {"APP_PUBLIC_URL": "/app"},
		"APP_PUBLIC_URL with path": {"APP_PUBLIC_URL": "https://app.example.com/x"},
		"APP_PUBLIC_URL ftp":       {"APP_PUBLIC_URL": "ftp://app.example.com"},
		"APP_PUBLIC_URL http":      {"APP_PUBLIC_URL": "http://app.example.com"},
		"SIGNUP_ENABLED":           {"SIGNUP_ENABLED": "maybe"},
		"SMTP_TLS":                 {"SMTP_TLS": "ssl"},
		"SMTP_PORT":                {"SMTP_PORT": "0"},
		"AUTH_HASH_CONCURRENCY":    {"AUTH_HASH_CONCURRENCY": "0"},
	}
	for name, extra := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := config.LoadFrom(config.RoleAPI, env(prodAuth(extra)))
			require.Error(t, err)
			if v, ok := extra["AUTH_SECRET"]; ok {
				require.NotContains(t, err.Error(), v, "never echo a secret")
			}
		})
	}
}

// Review of spec 0003: only development uses the public development key.
func TestLoad_AuthSecretOutsideDevelopmentIsRandom(t *testing.T) {
	load := func() []byte {
		cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
			"APP_ENV": "test", "DATABASE_URL": "postgres://u@localhost/db", "AUTH_SECRET": "",
		}))
		require.NoError(t, err)
		return cfg.Auth.Secret
	}
	a, b := load(), load()
	require.Len(t, a, 32)
	require.NotEqual(t, a, b)
}

// Spec 0004 §7: TENANT_CREATION_ENABLED overrides the SIGNUP_ENABLED default.
func TestLoad_TenantCreationEnabled(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"SIGNUP_ENABLED": "true", "TENANT_CREATION_ENABLED": "false"})))
	require.NoError(t, err)
	require.True(t, cfg.Auth.SignupEnabled)
	require.False(t, cfg.Auth.TenantCreationEnabled)
	_, err = config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"TENANT_CREATION_ENABLED": "maybe"})))
	require.ErrorContains(t, err, "TENANT_CREATION_ENABLED")
}
