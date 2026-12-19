//go:build integration

package bootstrap_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Spec 0031 §5.3: a snoozed conversation whose time came opens again. The job runs as the
// application user, under row level security, as it does in production.
func TestSnooze_WakesUnderTheAppUser(t *testing.T) {
	w := newAutomationWorld(t)
	conv := w.write("c1", "hola")
	later := w.write("c2", "buenas")
	w.e.Exec(`UPDATE conversations SET status = 'snoozed', snoozed_until = now() - interval '1 minute' WHERE id = $1`, conv)
	w.e.Exec(`UPDATE conversations SET status = 'snoozed', snoozed_until = now() + interval '1 hour' WHERE id = $1`, later)

	n, err := conversations.New(conversations.Deps{Pool: w.e.DB.AppPool, Logger: testkit.Discard}).WakeSnoozed(context.Background(), 50)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'open' AND snoozed_until IS NULL`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversation_events WHERE conversation_id = $1 AND kind = 'reopened'`, conv))
	require.Equal(t, 1, w.e.Count(`SELECT count(*) FROM conversations WHERE id = $1 AND status = 'snoozed'`, later),
		"one whose time has not come stays snoozed")
}
