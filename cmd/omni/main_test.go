package main

import (
	"bytes"
	"context"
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
