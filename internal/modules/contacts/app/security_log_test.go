package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSecurityEvent_HoldsOnlyIDsAndTheAction(t *testing.T) {
	var buf bytes.Buffer
	s := NewService(Deps{Logger: slog.New(slog.NewJSONHandler(&buf, nil))})
	tenant, actor, contact := uuid.New(), uuid.New(), uuid.New()

	s.securityEvent(context.Background(), SecurityEvent{
		Action: ActionErase, Result: "ok", TenantID: tenant, Actor: actor, Contact: contact,
	})

	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	require.Equal(t, "erase", entry["action"])
	require.Equal(t, "ok", entry["result"])
	require.Equal(t, tenant.String(), entry["tenant_id"])
	require.Equal(t, actor.String(), entry["actor_user_id"])
	require.Equal(t, contact.String(), entry["contact_id"])
	// Only these keys: a new attribute must be a deliberate change of this test.
	for key := range entry {
		require.Contains(t, []string{"time", "level", "msg", "action", "result", "tenant_id", "actor_user_id", "contact_id"}, key)
	}
}

func TestSecurityEvent_SkipsMissingIDs(t *testing.T) {
	var buf bytes.Buffer
	s := NewService(Deps{Logger: slog.New(slog.NewTextHandler(&buf, nil))})
	s.securityEvent(context.Background(), SecurityEvent{Action: ActionBlock, Result: "ok"})
	require.NotContains(t, buf.String(), "tenant_id")
	require.NotContains(t, buf.String(), uuid.Nil.String())
}

func TestMetrics_Count(_ *testing.T) {
	s := NewService(Deps{})
	// No meter provider is installed in unit tests: counting must still be safe.
	s.countResolved(context.Background(), ResultCreated)
	s.countAction(context.Background(), ActionBlock)
}
