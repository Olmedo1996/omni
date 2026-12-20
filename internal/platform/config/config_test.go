package config_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

// productionDefaults are variables production requires. env uses them unless the test
// sets the key (also to "").
var productionDefaults = map[string]string{
	"VALKEY_URL":              "redis://localhost:6379/0",
	"RATE_LIMIT_KEY":          "0123456789abcdef0123456789abcdef",
	"APP_PUBLIC_URL":          "https://app.example.com",
	"AUTH_SECRET":             "0123456789abcdef0123456789abcdef",
	"SMTP_HOST":               "smtp.example.com",
	"SMTP_FROM":               "no-reply@example.com",
	"SECRETS_ENCRYPTION_KEYS": "1:BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc=",
}

func env(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		return productionDefaults[k]
	}
}

func TestLoad_AppEnv(t *testing.T) {
	tests := []struct {
		name    string
		appEnv  string
		want    config.Env
		wantErr bool
	}{
		{name: "missing means production", appEnv: "", want: config.Production},
		{name: "development", appEnv: "development", want: config.Development},
		{name: "test", appEnv: "test", want: config.Test},
		{name: "production", appEnv: "production", want: config.Production},
		{name: "unknown value is an error", appEnv: "dev", wantErr: true},
		{name: "case matters", appEnv: "Development", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
				"APP_ENV":      tt.appEnv,
				"DATABASE_URL": "postgres://u:p@localhost:5432/db",
			}))
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, cfg.Env)
		})
	}
}

func TestLoad_DatabaseURLRequired(t *testing.T) {
	_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development"}))
	require.ErrorContains(t, err, "DATABASE_URL")
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": "postgres://x"}))
	require.NoError(t, err)
	require.Equal(t, 8080, cfg.APIPort)
	require.Equal(t, slog.LevelInfo, cfg.LogLevel)
}

func TestLoad_PortAndLevel(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
		"DATABASE_URL": "postgres://x",
		"API_PORT":     "9090",
		"LOG_LEVEL":    "debug",
	}))
	require.NoError(t, err)
	require.Equal(t, 9090, cfg.APIPort)
	require.Equal(t, slog.LevelDebug, cfg.LogLevel)
}

func TestLoad_InvalidValues(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"port not a number": {"DATABASE_URL": "postgres://x", "API_PORT": "abc"},
		"port out of range": {"DATABASE_URL": "postgres://x", "API_PORT": "70000"},
		"unknown log level": {"DATABASE_URL": "postgres://x", "LOG_LEVEL": "loud"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := config.LoadFrom(config.RoleAPI, env(m))
			require.Error(t, err)
		})
	}
}

func TestConfig_IsDevelopment(t *testing.T) {
	require.True(t, config.Config{Env: config.Development}.IsDevelopment())
	require.False(t, config.Config{Env: config.Test}.IsDevelopment())
	require.False(t, config.Config{Env: config.Production}.IsDevelopment())
}

func TestLoad_APIHost(t *testing.T) {
	tests := []struct {
		name   string
		appEnv string
		host   string
		want   string
	}{
		{name: "development listens only on loopback", appEnv: "development", want: "127.0.0.1"},
		{name: "production listens on all interfaces", appEnv: "production", want: ""},
		{name: "explicit host wins", appEnv: "development", host: "0.0.0.0", want: "0.0.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
				"APP_ENV": tt.appEnv, "DATABASE_URL": "postgres://x", "API_HOST": tt.host,
			}))
			require.NoError(t, err)
			require.Equal(t, tt.want, cfg.APIHost)
		})
	}
}

// Spec 0009: the simulator is on outside production, off in production, and can be
// forced either way.
func TestLoad_SimulatorEnabled(t *testing.T) {
	cases := []struct {
		appEnv, value string
		want          bool
	}{
		{"development", "", true}, {"test", "", true}, {"production", "", false},
		{"production", "true", true}, {"development", "false", false},
	}
	for _, c := range cases {
		cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
			"APP_ENV": c.appEnv, "DATABASE_URL": "postgres://x", "SIMULATOR_ENABLED": c.value,
		}))
		require.NoError(t, err, c)
		require.Equal(t, c.want, cfg.SimulatorEnabled, c)
	}
	_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://x", "SIMULATOR_ENABLED": "maybe",
	}))
	require.Error(t, err)
}

// Spec 0023: the health checks run unless turned off.
func TestLoad_HealthChecksEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": true, "true": true, "false": false} {
		cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
			"APP_ENV": "development", "DATABASE_URL": "postgres://x", "HEALTH_CHECKS_ENABLED": value,
		}))
		require.NoError(t, err, value)
		require.Equal(t, want, cfg.HealthChecksEnabled, value)
	}
	_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://x", "HEALTH_CHECKS_ENABLED": "maybe",
	}))
	require.Error(t, err)
}

// Spec 0020: WhatsApp is off unless asked for; the version and the fake Meta URL are checked.
func TestLoad_WhatsApp(t *testing.T) {
	base := map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x"}
	with := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	cfg, err := config.LoadFrom(config.RoleAPI, env(base))
	require.NoError(t, err)
	require.False(t, cfg.WhatsApp.Enabled)

	cfg, err = config.LoadFrom(config.RoleAPI, env(with("WHATSAPP_ENABLED", "true", "WHATSAPP_GRAPH_API_VERSION", "v24.0",
		"WHATSAPP_GRAPH_BASE_URL", "http://127.0.0.1:9999/")))
	require.NoError(t, err)
	require.Equal(t, config.WhatsApp{Enabled: true, GraphAPIVersion: "v24.0", GraphBaseURL: "http://127.0.0.1:9999"}, cfg.WhatsApp)

	for _, kv := range [][]string{
		{"WHATSAPP_ENABLED", "maybe"},
		{"WHATSAPP_GRAPH_API_VERSION", "24"},
		{"WHATSAPP_GRAPH_API_VERSION", "v24.0/../x"},
		{"WHATSAPP_GRAPH_BASE_URL", "file:///etc/passwd"},
		{"WHATSAPP_GRAPH_BASE_URL", "http://user:pass@meta.test"},
	} {
		_, err := config.LoadFrom(config.RoleAPI, env(with(kv...)))
		require.Error(t, err, kv)
	}
	_, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "WHATSAPP_GRAPH_BASE_URL": "https://meta.test",
	}))
	require.ErrorContains(t, err, "WHATSAPP_GRAPH_BASE_URL")
}

// Spec 0021: Telegram is off unless asked for; the fake Telegram URL is for tests only.
func TestLoad_Telegram(t *testing.T) {
	base := map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x"}
	cfg, err := config.LoadFrom(config.RoleAPI, env(base))
	require.NoError(t, err)
	require.Equal(t, config.Telegram{}, cfg.Telegram)

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://x",
		"TELEGRAM_ENABLED": "true", "TELEGRAM_API_BASE_URL": "http://127.0.0.1:9098/",
	}))
	require.NoError(t, err)
	require.Equal(t, config.Telegram{Enabled: true, APIBaseURL: "http://127.0.0.1:9098"}, cfg.Telegram)

	for _, kv := range [][2]string{
		{"TELEGRAM_ENABLED", "maybe"},
		{"TELEGRAM_API_BASE_URL", "file:///etc/passwd"},
		{"TELEGRAM_API_BASE_URL", "http://user:pass@telegram.test"},
	} {
		_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x", kv[0]: kv[1]}))
		require.Error(t, err, kv)
	}
	_, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x", "TELEGRAM_API_BASE_URL": "https://telegram.test",
	}))
	require.ErrorContains(t, err, "TELEGRAM_API_BASE_URL")
}

// Spec 0021 §5.1: the webhooks hang from PUBLIC_BASE_URL when set (a tunnel in development),
// and from APP_PUBLIC_URL otherwise.
func TestLoad_PublicBaseURL(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x"}))
	require.NoError(t, err)
	require.Equal(t, "https://app.example.com", cfg.WebhookBaseURL())

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://x", "PUBLIC_BASE_URL": "https://abc.trycloudflare.com/",
	}))
	require.NoError(t, err)
	require.Equal(t, "https://abc.trycloudflare.com", cfg.WebhookBaseURL())

	for _, v := range []string{"abc.trycloudflare.com", "https://x.test/path", "https://x.test/?a=1", "ftp://x.test"} {
		_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x", "PUBLIC_BASE_URL": v}))
		require.Error(t, err, v)
	}
}

func TestLoad_AppDBUser(t *testing.T) {
	migrate := map[string]string{"MIGRATION_DATABASE_URL": "postgres://owner@db/omni"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range migrate {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	cfg, err := config.LoadFrom(config.RoleMigrate, env(migrate))
	require.NoError(t, err)
	require.Empty(t, cfg.AppDBPassword, "no password: migrate does not touch the user")

	cfg, err = config.LoadFrom(config.RoleMigrate, env(with(map[string]string{"APP_DB_PASSWORD": "a-long-production-password"})))
	require.NoError(t, err)
	require.Equal(t, "omni_api", cfg.AppDBUser)

	_, err = config.LoadFrom(config.RoleMigrate, env(with(map[string]string{"APP_DB_PASSWORD": "short"})))
	require.ErrorContains(t, err, "APP_DB_PASSWORD must have at least 16")
	require.NotContains(t, err.Error(), "short\"")

	cfg, err = config.LoadFrom(config.RoleMigrate, env(with(map[string]string{"APP_ENV": "development", "APP_DB_PASSWORD": "omni_api"})))
	require.NoError(t, err, "development keeps its short example password")
	require.Equal(t, "omni_api", cfg.AppDBPassword)

	_, err = config.LoadFrom(config.RoleMigrate, env(with(map[string]string{"APP_DB_PASSWORD": "a-long-production-password", "APP_DB_USER": "Bad-Name"})))
	require.ErrorContains(t, err, "APP_DB_USER")

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": "postgres://app@db/omni", "APP_DB_PASSWORD": "short"}))
	require.NoError(t, err, "only the migrate role reads it")
	require.Empty(t, cfg.AppDBPassword)
}

// Spec 0035: email is on by default, read every minute, public servers only.
func TestLoad_Email(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x"}))
	require.NoError(t, err)
	require.Equal(t, config.Email{Enabled: true, PollInterval: time.Minute}, cfg.Email)

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://x", "EMAIL_ENABLED": "false", "EMAIL_POLL_INTERVAL": "30s", "EMAIL_ALLOW_PRIVATE_NETWORK": "true",
	}))
	require.NoError(t, err)
	require.Equal(t, config.Email{PollInterval: 30 * time.Second, AllowPrivateNetwork: true}, cfg.Email)

	for _, kv := range [][2]string{{"EMAIL_ENABLED", "maybe"}, {"EMAIL_POLL_INTERVAL", "5s"}, {"EMAIL_POLL_INTERVAL", "2h"}, {"EMAIL_POLL_INTERVAL", "soon"}} {
		_, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x", kv[0]: kv[1]}))
		require.ErrorContains(t, err, kv[0])
	}
}
