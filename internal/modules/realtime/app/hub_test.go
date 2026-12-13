package app_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/realtime/app"
	"github.com/Olmedo1996/omni/internal/modules/realtime/domain"
)

func event(tenant, inbox uuid.UUID) domain.Event {
	return domain.Event{Type: domain.MessageCreated, TenantID: tenant, InboxID: inbox, ConversationID: uuid.New()}
}

func got(c *app.Client) int { return len(c.Send) }

func TestDispatch_OnlyTheCompanyAndTheInboxesOfTheClient(t *testing.T) {
	tenantA, tenantB := uuid.New(), uuid.New()
	inbox1, inbox2 := uuid.New(), uuid.New()
	h := app.NewHub()
	admin := app.NewClient(tenantA, uuid.New(), true, nil, func(string) {})
	member := app.NewClient(tenantA, uuid.New(), false, []uuid.UUID{inbox1}, func(string) {})
	nobody := app.NewClient(tenantA, uuid.New(), false, nil, func(string) {})
	foreignAdmin := app.NewClient(tenantB, uuid.New(), true, nil, func(string) {})
	for _, c := range []*app.Client{admin, member, nobody, foreignAdmin} {
		require.NoError(t, h.Register(c))
	}

	h.Dispatch(event(tenantA, inbox1))
	h.Dispatch(event(tenantA, inbox2))
	require.Equal(t, 2, got(admin), "an admin sees every inbox of the company")
	require.Equal(t, 1, got(member), "a member sees only their inbox")
	require.Zero(t, got(nobody))
	require.Zero(t, got(foreignAdmin), "never another company, even for an admin")

	member.SetAccess(false, nil) // removed from the inbox while connected
	h.Dispatch(event(tenantA, inbox1))
	require.Equal(t, 1, got(member))
}

func TestRegister_LimitsConnectionsPerUser(t *testing.T) {
	h := app.NewHub()
	user := uuid.New()
	var clients []*app.Client
	for range app.MaxConnectionsPerUser {
		c := app.NewClient(uuid.New(), user, false, nil, func(string) {})
		require.NoError(t, h.Register(c))
		clients = append(clients, c)
	}
	require.ErrorIs(t, h.Register(app.NewClient(uuid.New(), user, false, nil, func(string) {})), app.ErrTooManyConnections)
	h.Unregister(clients[0])
	h.Unregister(clients[0]) // twice is harmless
	require.NoError(t, h.Register(app.NewClient(uuid.New(), user, false, nil, func(string) {})))
}

func TestDispatch_SlowClientIsKickedNotWaitedFor(t *testing.T) {
	tenant, inbox := uuid.New(), uuid.New()
	h := app.NewHub()
	kicked := ""
	slow := app.NewClient(tenant, uuid.New(), true, nil, func(r string) { kicked = r })
	require.NoError(t, h.Register(slow))
	for range app.SendBuffer + 1 {
		h.Dispatch(event(tenant, inbox))
	}
	require.Equal(t, "slow consumer", kicked)
}
