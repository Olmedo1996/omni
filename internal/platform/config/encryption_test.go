package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/config"
)

const goodKeys = "1:BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc="

func TestLoad_EncryptionKeysRequiredInProduction(t *testing.T) {
	for _, role := range []config.Role{config.RoleAPI, config.RoleWorker, config.RoleAll} {
		t.Run(string(role), func(t *testing.T) {
			m := prodAuth(map[string]string{"SECRETS_ENCRYPTION_KEYS": "", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db"})
			_, err := config.LoadFrom(role, env(m))
			require.ErrorContains(t, err, "SECRETS_ENCRYPTION_KEYS")
		})
	}
}

func TestLoad_EncryptionKeysProduction(t *testing.T) {
	cfg, err := config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"SECRETS_ENCRYPTION_KEYS": goodKeys})))
	require.NoError(t, err)
	require.NotNil(t, cfg.Keyring)
	require.EqualValues(t, 1, cfg.Keyring.CurrentID())
}

func TestLoad_EncryptionKeysInvalidAreRejectedWithoutPrintingThem(t *testing.T) {
	for _, bad := range []string{"1:c2hvcnQ=", "nonsense", "0:" + goodKeys[2:]} {
		_, err := config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"SECRETS_ENCRYPTION_KEYS": bad})))
		require.ErrorContains(t, err, "SECRETS_ENCRYPTION_KEYS")
		require.NotContains(t, err.Error(), bad)
	}
}

func TestLoad_EncryptionKeysNotNeededByMigrateAndCLI(t *testing.T) {
	_, err := config.LoadFrom(config.RoleMigrate, env(map[string]string{"APP_ENV": "production", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db"}))
	require.NoError(t, err)
	_, err = config.LoadFrom(config.RoleCLI, env(map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://u@localhost/db"}))
	require.NoError(t, err)
}

func TestLoad_EncryptionKeysDevelopmentAndTestHaveAFixedKey(t *testing.T) {
	for _, e := range []string{"development", "test"} {
		cfg, err := config.LoadFrom(config.RoleAll, env(map[string]string{
			"APP_ENV": e, "DATABASE_URL": "postgres://u@localhost/db", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db",
		}))
		require.NoError(t, err, e)
		require.NotNil(t, cfg.Keyring, e)
	}
}

// The development key is public (it is in the source): using it in production would
// encrypt nothing in practice.
func TestLoad_ProductionRejectsTheDevelopmentKey(t *testing.T) {
	dev, err := config.LoadFrom(config.RoleAll, env(map[string]string{
		"APP_ENV": "development", "DATABASE_URL": "postgres://u@localhost/db", "MIGRATION_DATABASE_URL": "postgres://o@localhost/db",
	}))
	require.NoError(t, err)
	_, err = config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"SECRETS_ENCRYPTION_KEYS": config.DevEncryptionKeys()})))
	require.ErrorContains(t, err, "development key")
	require.NotContains(t, err.Error(), config.DevEncryptionKeys())
	// And a keyring made from it is the one development uses.
	require.EqualValues(t, 1, dev.Keyring.CurrentID())

	// Also when it is one of several keys.
	_, err = config.LoadFrom(config.RoleAPI, env(prodAuth(map[string]string{"SECRETS_ENCRYPTION_KEYS": goodKeys + "," + "2:" + config.DevEncryptionKeys()[2:]})))
	require.ErrorContains(t, err, "development key")
}
