package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

var registered = integrations.WebhookRegistration{State: integrations.WebhookRegistered, At: ptrTime(t0)}

func ptrTime(t time.Time) *time.Time { return &t }

// Spec 0021 §5.1: the webhook is registered after the commit, and a refusal does not undo
// the inbox.
func TestCreate_RegistersTheWebhookAfterTheCommit(t *testing.T) {
	e := newEnv(t)
	e.conns.registers = map[string]bool{"dev_fake": true}
	e.conns.registration = registered
	*e.log = nil

	v, err := e.svc.Create(e.ctx(), input("Ventas"))
	require.NoError(t, err)
	require.Equal(t, []string{"prepare", "verify", "lock_tenant", "count_inboxes", "connect", "insert_inbox", "register_webhook"}, *e.log)
	require.False(t, e.conns.registerInTx, "the provider is called with no transaction open")
	require.Equal(t, &registered, v.Connection.Admin.Webhook)

	t.Run("refused", func(t *testing.T) {
		e.conns.registration = integrations.WebhookRegistration{State: integrations.WebhookFailed, Code: integrations.WebhookURLRejected, At: ptrTime(t0)}
		v, err := e.svc.Create(e.ctx(), input("Soporte"))
		require.NoError(t, err, "the inbox exists; its tab says why")
		require.Equal(t, integrations.WebhookURLRejected, v.Connection.Admin.Webhook.Code)
	})
	t.Run("credentials rejected while registering", func(t *testing.T) {
		e.conns.registration = integrations.WebhookRegistration{State: integrations.WebhookFailed, Code: integrations.WebhookCredentialsRejected, At: ptrTime(t0)}
		v, err := e.svc.Create(e.ctx(), input("Compras"))
		require.NoError(t, err)
		require.Equal(t, "invalid", v.Connection.CredentialsState)
	})
	t.Run("not recorded", func(t *testing.T) {
		e.conns.registerErr = errors.New("db down")
		v, err := e.svc.Create(e.ctx(), input("Postventa"))
		require.NoError(t, err)
		require.Equal(t, integrations.WebhookRegistration{}, *v.Connection.Admin.Webhook, "pending: the tab offers to retry")
		e.conns.registerErr = nil
	})
}

func TestCreate_ProvidersWithoutRegistrationAreNotCalled(t *testing.T) {
	e := newEnv(t)
	*e.log = nil
	v, err := e.svc.Create(e.ctx(), input("Ventas"))
	require.NoError(t, err)
	require.NotContains(t, *e.log, "register_webhook")
	require.Nil(t, v.Connection.Admin.Webhook)
}

func TestReconnectAndReplace_RegisterAgain(t *testing.T) {
	e := newEnv(t)
	e.conns.registers = map[string]bool{"dev_fake": true}
	e.conns.registration = registered
	in := e.seed(t, "Ventas")

	*e.log = nil
	_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, map[string]string{"token": secret})
	require.NoError(t, err)
	require.Equal(t, "register_webhook", (*e.log)[len(*e.log)-1])

	require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
	*e.log = nil
	v, err := e.svc.Reconnect(e.ctx(), in.ID, app.ReconnectInput{Config: map[string]string{"account": "x"}, Credentials: map[string]string{"token": secret}})
	require.NoError(t, err)
	require.Equal(t, "register_webhook", (*e.log)[len(*e.log)-1])
	require.Equal(t, &registered, v.Connection.Admin.Webhook)
}

func TestRegisterWebhook_TriesAgainOnRequest(t *testing.T) {
	e := newEnv(t)
	e.conns.registers = map[string]bool{"dev_fake": true}
	in := e.seed(t, "Ventas")
	e.conns.registration = registered

	*e.log = nil
	v, err := e.svc.RegisterWebhook(e.ctx(), in.ID)
	require.NoError(t, err)
	require.Contains(t, *e.log, "register_webhook")
	require.False(t, e.conns.registerInTx)
	require.Equal(t, integrations.WebhookRegistered, v.Connection.Admin.Webhook.State)

	t.Run("errors", func(t *testing.T) {
		_, err := e.svc.RegisterWebhook(e.ctx(), uuid.New())
		require.ErrorIs(t, err, domain.ErrNotFound)

		e.as(e.agentActor())
		_, err = e.svc.RegisterWebhook(e.ctx(), in.ID)
		require.ErrorIs(t, err, errForbidden)
		e.as(e.admin)

		e.conns.registerErr = integrations.ErrNotActive
		_, err = e.svc.RegisterWebhook(e.ctx(), in.ID)
		require.ErrorIs(t, err, domain.ErrNotConnected, "disconnected between the read and the call")
		e.conns.registerErr = nil

		e.conns.registers = nil
		_, err = e.svc.RegisterWebhook(e.ctx(), in.ID)
		require.ErrorIs(t, err, domain.ErrCapabilityUnsupported)
		e.conns.registers = map[string]bool{"dev_fake": true}

		require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
		_, err = e.svc.RegisterWebhook(e.ctx(), in.ID)
		require.ErrorIs(t, err, domain.ErrNotConnected)

		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err = e.svc.RegisterWebhook(e.ctx(), in.ID)
		require.ErrorIs(t, err, domain.ErrArchived)
	})
}
