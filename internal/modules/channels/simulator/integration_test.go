//go:build integration

package simulator_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// The simulator connects like any provider: secrets encrypted, one active connection per
// account on the whole platform, and the webhook token resolves to its company.
func TestSimulatorConnectsLikeAnyProvider(t *testing.T) {
	d := testdb.NewMigrated(t)
	keys, err := credcrypt.NewKeyring("1:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32)))
	require.NoError(t, err)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := integrations.New(integrations.Deps{Pool: d.AppPool, Logger: logger, Keyring: keys, PublicURL: "https://app.example.com"})
	require.NoError(t, simulator.Register(m))
	m.Freeze()
	r := tx.NewRunner(d.AppPool, logger)

	company := func() (tenant, user uuid.UUID) {
		tenant, user = id.New(), id.New()
		_, err := d.Pool.Exec(context.Background(), `INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'A')`, user, user.String()+"@example.com")
		require.NoError(t, err)
		_, err = d.Pool.Exec(context.Background(), `INSERT INTO tenants (id, name) VALUES ($1, 'C')`, tenant)
		require.NoError(t, err)
		return
	}
	connect := func(tenant, user uuid.UUID, account string) (integrations.Connection, error) {
		ctx := tenancy.WithTenantID(context.Background(), tenant)
		p, err := m.Prepare(ctx, simulator.Key, map[string]string{"account": account}, map[string]string{"signing_secret": string(secret)})
		if err != nil {
			return integrations.Connection{}, err
		}
		if p, err = m.Verify(ctx, p); err != nil {
			return integrations.Connection{}, err
		}
		var c integrations.Connection
		err = r.WithTenant(ctx, func(ctx context.Context) error {
			var err error
			c, err = m.ConnectTx(ctx, p, user)
			return err
		})
		return c, err
	}

	ta, ua := company()
	tb, ub := company()
	conn, err := connect(ta, ua, "Sim-One")
	require.NoError(t, err)
	require.Equal(t, "sim-one", conn.ExternalID)

	var raw string
	require.NoError(t, d.Pool.QueryRow(context.Background(), `SELECT row_to_json(x)::text FROM channel_connections x WHERE id = $1`, conn.ID).Scan(&raw))
	require.False(t, strings.Contains(raw, string(secret)), "the signing secret is not stored in the clear")

	_, err = connect(tb, ub, "sim-one")
	var inUse *integrations.AccountInUseError
	require.ErrorAs(t, err, &inUse, "the same account cannot be active in two companies")
	require.Equal(t, uuid.Nil, inUse.ConnectionID, "and nothing of the other company leaks")
}
