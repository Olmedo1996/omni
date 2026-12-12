package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun_Usage(t *testing.T) {
	for _, args := range [][]string{{}, {"web"}, {"migrate"}, {"migrate", "down"}, {"api", "extra"}} {
		err := run(context.Background(), args, &bytes.Buffer{}, &bytes.Buffer{})
		require.ErrorIs(t, err, errUsage, "%v", args)
	}
}

// Each role checks only the database URL it uses, before opening any connection.
func TestRun_RequiresTheURLOfItsRole(t *testing.T) {
	tests := []struct {
		args    []string
		set     map[string]string
		missing string
	}{
		{args: []string{"api"}, set: map[string]string{"MIGRATION_DATABASE_URL": "postgres://owner"}, missing: "DATABASE_URL is required"},
		{args: []string{"migrate", "up"}, set: map[string]string{"DATABASE_URL": "postgres://app"}, missing: "MIGRATION_DATABASE_URL is required"},
		{args: []string{"all"}, set: map[string]string{"DATABASE_URL": "postgres://app"}, missing: "MIGRATION_DATABASE_URL is required"},
	}
	for _, tt := range tests {
		t.Run(tt.args[0], func(t *testing.T) {
			t.Setenv("APP_ENV", "development")
			t.Setenv("DATABASE_URL", "")
			t.Setenv("MIGRATION_DATABASE_URL", "")
			for k, v := range tt.set {
				t.Setenv(k, v)
			}
			var stderr bytes.Buffer
			err := run(context.Background(), tt.args, &bytes.Buffer{}, &stderr)
			require.ErrorContains(t, err, tt.missing)
			require.Contains(t, stderr.String(), tt.missing)
		})
	}
}

func TestTenantCreate_Arguments(t *testing.T) {
	for _, args := range [][]string{
		{}, {"delete"}, {"create"}, {"create", "--name", "Acme"}, {"create", "--admin-email", "a@b.c"},
		{"create", "--name", "Acme", "--admin-email", "a@b.c", "extra"}, {"create", "--unknown"},
	} {
		var stderr bytes.Buffer
		_, err := parseTenantCreate(args, &stderr)
		require.ErrorIs(t, err, errUsage, "%v", args)
		require.Contains(t, stderr.String(), "usage: omni tenant create", "%v", args)
	}

	in, err := parseTenantCreate([]string{"create", "--name", "Acme", "--admin-email", "ana@example.com", "--time-zone", "Europe/Madrid"}, &bytes.Buffer{})
	require.NoError(t, err)
	require.Equal(t, "Acme", in.Name)
	require.Equal(t, "ana@example.com", in.AdminEmail)
	require.Nil(t, in.Locale)
	require.Equal(t, "Europe/Madrid", *in.TimeZone)
}

// The cli role needs only DATABASE_URL.
func TestTenantCreate_RequiresDatabaseURL(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "")
	var stderr bytes.Buffer
	err := run(context.Background(), []string{"tenant", "create", "--name", "Acme", "--admin-email", "a@b.c"}, &bytes.Buffer{}, &stderr)
	require.ErrorContains(t, err, "DATABASE_URL is required")
	require.NotContains(t, stderr.String(), "AUTH_SECRET")
}

// Without SECRETS_ENCRYPTION_KEYS a production process does not start for any role that
// serves requests or runs jobs, and the message names the variable without printing keys
// (spec 0008, ADR-0040). run is what main calls, so this is the real startup path.
func TestRun_ProductionNeedsTheEncryptionKeys(t *testing.T) {
	for _, role := range []string{"api", "worker", "all"} {
		t.Run(role, func(t *testing.T) {
			for k, v := range map[string]string{
				"APP_ENV": "production", "DATABASE_URL": "postgres://app", "MIGRATION_DATABASE_URL": "postgres://owner",
				"VALKEY_URL": "redis://localhost:6379/0", "RATE_LIMIT_KEY": strings.Repeat("r", 32),
				"APP_PUBLIC_URL": "https://app.example.com", "AUTH_SECRET": strings.Repeat("a", 32),
				"SMTP_HOST": "smtp.example.com", "SMTP_FROM": "no-reply@example.com",
				"SECRETS_ENCRYPTION_KEYS": "",
			} {
				t.Setenv(k, v)
			}
			var stderr bytes.Buffer
			err := run(context.Background(), []string{role}, &bytes.Buffer{}, &stderr)
			require.ErrorContains(t, err, "SECRETS_ENCRYPTION_KEYS is required")
			require.Contains(t, stderr.String(), "SECRETS_ENCRYPTION_KEYS is required")
		})
	}
}
