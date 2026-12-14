package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

func TestHealth_OnlyAdministratorsSeeIt(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	until := t0.Add(time.Hour)
	e.conns.prevUntil = &until
	e.conns.health = integrations.HealthView{}
	e.conns.health.State = integrations.HealthWarning

	h, err := e.svc.Health(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Equal(t, integrations.HealthWarning, h.State)
	require.True(t, h.Active)
	require.Equal(t, &until, h.PreviousTokenUntil)

	_, err = e.svc.Health(e.ctx(), uuid.New())
	require.ErrorIs(t, err, domain.ErrNotFound)

	e.as(e.agentActor())
	_, err = e.svc.Health(e.ctx(), in.ID)
	require.ErrorIs(t, err, errForbidden)
}

func TestHealthState_InTheListForEveryMember(t *testing.T) {
	e := newEnv(t)
	a := e.seed(t, "Ventas")
	b := e.seed(t, "Soporte")
	e.conns.states = map[uuid.UUID]integrations.HealthState{a.ConnectionID: integrations.HealthProblem}

	list, err := e.svc.List(e.ctx(), false)
	require.NoError(t, err)
	got := map[uuid.UUID]string{}
	for _, v := range list {
		got[v.ID] = v.HealthState
	}
	require.Equal(t, "problem", got[a.ID])
	require.Equal(t, "unknown", got[b.ID], "never evaluated yet")

	// A disconnected inbox has no health.
	require.NoError(t, e.svc.Disconnect(e.ctx(), a.ID))
	v, err := e.svc.Get(e.ctx(), a.ID)
	require.NoError(t, err)
	require.Empty(t, v.HealthState)
}

func TestCheckHealth(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	require.NoError(t, e.svc.CheckHealth(e.ctx(), in.ID))

	e.conns.checkErr = &integrations.CheckTooSoonError{RetryAfter: 40 * time.Second}
	var soon *domain.CheckTooSoonError
	require.ErrorAs(t, e.svc.CheckHealth(e.ctx(), in.ID), &soon)
	require.Equal(t, 40*time.Second, soon.RetryAfter)
	e.conns.checkErr = nil

	require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
	require.ErrorIs(t, e.svc.CheckHealth(e.ctx(), in.ID), domain.ErrNotConnected)

	e.as(e.agentActor())
	require.ErrorIs(t, e.svc.CheckHealth(e.ctx(), in.ID), errForbidden)
}

func TestRotateWebhookToken_RegistersAgainAfterTheCommit(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	e.conns.rotated = integrations.Rotated{WebhookURL: "https://omni.example/webhooks/dev_fake/new", PreviousValidUntil: t0.Add(24 * time.Hour)}

	// A provider whose webhook is pasted by hand: only the new URL.
	*e.log = nil
	r, err := e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"rotate"}, *e.log)
	require.True(t, e.conns.rotateInTx)
	require.Equal(t, "https://omni.example/webhooks/dev_fake/new", r.WebhookURL)
	require.Nil(t, r.Webhook)

	// A provider whose webhook omni registers: registered again, outside the transaction.
	e.conns.registers = map[string]bool{"dev_fake": true}
	e.conns.registration = registered
	*e.log = nil
	r, err = e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"rotate", "register_webhook"}, *e.log)
	require.False(t, e.conns.registerInTx)
	require.Equal(t, &registered, r.Webhook)

	// The registration failing to be recorded does not undo the rotation.
	e.conns.registerErr = errors.New("db down")
	r, err = e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Equal(t, integrations.WebhookPending, r.Webhook.State)
	e.conns.registerErr = nil

	e.conns.rotateErr = integrations.ErrStaleConnection
	_, err = e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.ErrorIs(t, err, domain.ErrStaleConnection)
	e.conns.rotateErr = nil

	e.lim.deny = true
	var rl *domain.RateLimitedError
	_, err = e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.ErrorAs(t, err, &rl)
	e.lim.deny = false

	e.as(e.agentActor())
	_, err = e.svc.RotateWebhookToken(e.ctx(), in.ID)
	require.ErrorIs(t, err, errForbidden)
}

