package config_test

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

const (
	appURL   = "postgres://omni_api:p@localhost:5432/omni"
	ownerURL = "postgres://omni:p@localhost:5432/omni"
)

func TestLoad_DatabaseURLsByRole(t *testing.T) {
	tests := []struct {
		role    config.Role
		vars    map[string]string
		wantErr string
	}{
		{role: config.RoleAPI, vars: map[string]string{"DATABASE_URL": appURL}},
		{role: config.RoleAPI, vars: map[string]string{"MIGRATION_DATABASE_URL": ownerURL}, wantErr: "DATABASE_URL is required"},
		{role: config.RoleWorker, vars: map[string]string{"DATABASE_URL": appURL}},
		{role: config.RoleWorker, vars: map[string]string{}, wantErr: "DATABASE_URL is required"},
		{role: config.RoleMigrate, vars: map[string]string{"MIGRATION_DATABASE_URL": ownerURL}},
		{role: config.RoleMigrate, vars: map[string]string{"DATABASE_URL": appURL}, wantErr: "MIGRATION_DATABASE_URL is required"},
		{role: config.RoleAll, vars: map[string]string{"DATABASE_URL": appURL, "MIGRATION_DATABASE_URL": ownerURL}},
		{role: config.RoleAll, vars: map[string]string{"DATABASE_URL": appURL}, wantErr: "MIGRATION_DATABASE_URL is required"},
		{role: config.RoleAll, vars: map[string]string{"MIGRATION_DATABASE_URL": ownerURL}, wantErr: "DATABASE_URL is required"},
	}
	for _, tt := range tests {
		t.Run(string(tt.role)+" "+tt.wantErr, func(t *testing.T) {
			cfg, err := config.LoadFrom(tt.role, env(tt.vars))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.vars["DATABASE_URL"], cfg.DatabaseURL)
			require.Equal(t, tt.vars["MIGRATION_DATABASE_URL"], cfg.MigrationDatabaseURL)
		})
	}
}

func TestLoad_ValkeyAndRateLimitKeyRequiredInProductionAPI(t *testing.T) {
	for _, role := range []config.Role{config.RoleAPI, config.RoleAll} {
		base := map[string]string{"APP_ENV": "production", "DATABASE_URL": appURL, "MIGRATION_DATABASE_URL": ownerURL}

		vars := clone(base)
		vars["VALKEY_URL"] = ""
		_, err := config.LoadFrom(role, env(vars))
		require.ErrorContains(t, err, "VALKEY_URL is required", role)

		vars = clone(base)
		vars["RATE_LIMIT_KEY"] = ""
		_, err = config.LoadFrom(role, env(vars))
		require.ErrorContains(t, err, "RATE_LIMIT_KEY is required", role)

		vars = clone(base)
		vars["RATE_LIMIT_KEY"] = "short"
		_, err = config.LoadFrom(role, env(vars))
		require.ErrorContains(t, err, "at least 32", role)
	}
	// Processes that serve no HTTP do not need them.
	_, err := config.LoadFrom(config.RoleMigrate, env(map[string]string{
		"APP_ENV": "production", "MIGRATION_DATABASE_URL": ownerURL, "VALKEY_URL": "", "RATE_LIMIT_KEY": "",
	}))
	require.NoError(t, err)
	_, err = config.LoadFrom(config.RoleWorker, env(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": appURL, "VALKEY_URL": "", "RATE_LIMIT_KEY": "",
	}))
	require.NoError(t, err)
}

func TestLoad_DevelopmentWithoutValkeyOrKey(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": appURL, "VALKEY_URL": "", "RATE_LIMIT_KEY": "",
	}))
	require.NoError(t, err)
	require.Empty(t, cfg.ValkeyURL)
	require.Len(t, cfg.RateLimitKey, 32, "a random key is generated outside production")

	other, err := config.LoadFrom(config.RoleAPI, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": appURL, "RATE_LIMIT_KEY": "",
	}))
	require.NoError(t, err)
	require.NotEqual(t, cfg.RateLimitKey, other.RateLimitKey)
}

func TestLoad_RateLimitPerMinute(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.Equal(t, 1200, cfg.RateLimitIPPerMinute)
	require.Equal(t, []byte(productionDefaults["RATE_LIMIT_KEY"]), cfg.RateLimitKey)

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL, "RATE_LIMIT_IP_PER_MINUTE": "0"}))
	require.NoError(t, err)
	require.Zero(t, cfg.RateLimitIPPerMinute, "0 disables the limit")

	for _, bad := range []string{"-1", "many"} {
		_, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL, "RATE_LIMIT_IP_PER_MINUTE": bad}))
		require.ErrorContains(t, err, "RATE_LIMIT_IP_PER_MINUTE")
	}
}

func TestLoad_TrustedProxies(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.Empty(t, cfg.TrustedProxies)

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{
		"DATABASE_URL": appURL, "TRUSTED_PROXIES": " 10.0.0.0/8, 192.168.1.10 ,fd00::/8",
	}))
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.10/32"),
		netip.MustParsePrefix("fd00::/8"),
	}, cfg.TrustedProxies)

	_, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL, "TRUSTED_PROXIES": "10.0.0.0/33"}))
	require.ErrorContains(t, err, "TRUSTED_PROXIES")
}

func TestParseRole(t *testing.T) {
	for _, r := range []string{"api", "worker", "migrate", "all"} {
		got, err := config.ParseRole(r)
		require.NoError(t, err)
		require.Equal(t, config.Role(r), got)
	}
	_, err := config.ParseRole("web")
	require.Error(t, err)
}

func clone(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// omni tenant create (spec 0004): in production only DATABASE_URL is required.
func TestLoad_CLIRoleNeedsOnlyTheDatabase(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleCLI, env(map[string]string{"APP_ENV": "production", "DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.Equal(t, appURL, cfg.DatabaseURL)

	_, err = config.LoadFrom(config.RoleCLI, env(map[string]string{"APP_ENV": "production"}))
	require.ErrorContains(t, err, "DATABASE_URL is required")

	_, err = config.ParseRole("cli")
	require.Error(t, err, "cli is not a subcommand")
}

func TestLoad_RateLimitWebhookIPPerMinute(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.Equal(t, config.DefaultRateLimitWebhookIPPerMinute, cfg.RateLimitWebhookIPPerMinute)

	cfg, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL, "RATE_LIMIT_WEBHOOK_IP_PER_MINUTE": "0"}))
	require.NoError(t, err)
	require.Zero(t, cfg.RateLimitWebhookIPPerMinute, "0 disables the limit")

	for _, bad := range []string{"-1", "many"} {
		_, err = config.LoadFrom(config.RoleAPI, env(map[string]string{"DATABASE_URL": appURL, "RATE_LIMIT_WEBHOOK_IP_PER_MINUTE": bad}))
		require.ErrorContains(t, err, "RATE_LIMIT_WEBHOOK_IP_PER_MINUTE")
	}
}
