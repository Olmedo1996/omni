package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

func TestLoad_StorageDefaults(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(map[string]string{"APP_ENV": "development", "DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.Equal(t, "http://localhost:9000", cfg.Storage.Endpoint)
	require.Equal(t, "omni-attachments", cfg.Storage.Bucket)
	require.True(t, cfg.Storage.ForcePathStyle)
	require.True(t, cfg.Storage.Configured())
	require.Equal(t, int64(config.DefaultAttachmentsMaxMB)<<20, cfg.Storage.MaxBytes)
	require.Equal(t, config.DefaultMapTilesURL, cfg.Storage.MapTilesURL)
}

func TestLoad_StorageProductionHasNoDevDefaults(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleCLI, env(map[string]string{"APP_ENV": "production", "DATABASE_URL": appURL}))
	require.NoError(t, err)
	require.False(t, cfg.Storage.Configured())
	require.Empty(t, cfg.Storage.Endpoint)
}

func TestLoad_StorageValidation(t *testing.T) {
	tests := []struct {
		name    string
		vars    map[string]string
		wantErr string
		check   func(t *testing.T, s config.Storage)
	}{
		{name: "max mb", vars: map[string]string{"ATTACHMENTS_MAX_MB": "10"}, check: func(t *testing.T, s config.Storage) {
			require.Equal(t, int64(10)<<20, s.MaxBytes)
		}},
		{name: "max mb zero", vars: map[string]string{"ATTACHMENTS_MAX_MB": "0"}, wantErr: "ATTACHMENTS_MAX_MB"},
		{name: "max mb too big", vars: map[string]string{"ATTACHMENTS_MAX_MB": "101"}, wantErr: "ATTACHMENTS_MAX_MB"},
		{name: "map off", vars: map[string]string{"MAP_TILES_URL": "off"}, check: func(t *testing.T, s config.Storage) {
			require.Empty(t, s.MapTilesURL)
		}},
		{name: "map custom", vars: map[string]string{"MAP_TILES_URL": "https://tiles.example.com/{z}/{x}/{y}.png"}, check: func(t *testing.T, s config.Storage) {
			require.Equal(t, "https://tiles.example.com/{z}/{x}/{y}.png", s.MapTilesURL)
		}},
		{name: "map missing placeholder", vars: map[string]string{"MAP_TILES_URL": "https://tiles.example.com/{z}/{x}.png"}, wantErr: "MAP_TILES_URL"},
		{name: "map bad scheme", vars: map[string]string{"MAP_TILES_URL": "ftp://tiles.example.com/{z}/{x}/{y}.png"}, wantErr: "MAP_TILES_URL"},
		{name: "path style off", vars: map[string]string{"S3_FORCE_PATH_STYLE": "false"}, check: func(t *testing.T, s config.Storage) {
			require.False(t, s.ForcePathStyle)
		}},
		{name: "path style bad", vars: map[string]string{"S3_FORCE_PATH_STYLE": "maybe"}, wantErr: "S3_FORCE_PATH_STYLE"},
		{name: "endpoint bad", vars: map[string]string{"S3_ENDPOINT": "localhost:9000"}, wantErr: "S3_ENDPOINT"},
		{name: "public endpoint", vars: map[string]string{"S3_PUBLIC_ENDPOINT": "http://localhost:9000"}, check: func(t *testing.T, s config.Storage) {
			require.Equal(t, "http://localhost:9000", s.PublicEndpoint)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{"APP_ENV": "development", "DATABASE_URL": appURL}
			for k, v := range tt.vars {
				vars[k] = v
			}
			cfg, err := config.LoadFrom(config.RoleAPI, env(vars))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.check(t, cfg.Storage)
		})
	}
}

func TestLoad_StorageProductionRules(t *testing.T) {
	base := map[string]string{"APP_ENV": "production", "DATABASE_URL": appURL}

	vars := clone(base)
	vars["S3_BUCKET"] = "b"
	_, err := config.LoadFrom(config.RoleCLI, env(vars))
	require.ErrorContains(t, err, "S3_ACCESS_KEY and S3_SECRET_KEY are required")

	vars = clone(base)
	vars["S3_PUBLIC_ENDPOINT"] = "http://files.example.com"
	_, err = config.LoadFrom(config.RoleCLI, env(vars))
	require.ErrorContains(t, err, "must use https")

	vars = clone(base)
	vars["MAP_TILES_URL"] = "http://tiles.example.com/{z}/{x}/{y}.png"
	_, err = config.LoadFrom(config.RoleCLI, env(vars))
	require.ErrorContains(t, err, "MAP_TILES_URL")
}
