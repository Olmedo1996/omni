package migrate_test

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/migrations"
)

func TestMigrationsAreEmbedded(t *testing.T) {
	files, err := fs.Glob(migrations.FS, "*.sql")
	require.NoError(t, err)
	require.Contains(t, files, "20261205120000_create_users.sql")
}
