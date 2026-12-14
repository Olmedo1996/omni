package app_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Spec 0020 §7: new credentials of the same account, checked at the provider with no
// transaction open, stored under the inbox lock.
func TestReplaceCredentials(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	e.conns.conns[in.ConnectionID].CredentialsState = integrations.CredentialsInvalid

	*e.log = nil
	v, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, map[string]string{"token": secret})
	require.NoError(t, err)
	require.Equal(t, []string{"prepare_replacement", "verify", "lock_inbox_update", "replace"}, *e.log,
		"the inbox lock comes after the network")
	require.False(t, e.conns.verifyInTx)
	require.Equal(t, "ok", v.Connection.CredentialsState)
	require.Contains(t, e.conns.counted, "dev_fake/credentials_replaced/ok")

	t.Run("provider failures", func(t *testing.T) {
		e.conns.verifyErr = integrations.ErrRejected
		_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrCredentialsRejected)
		e.conns.verifyErr = integrations.ErrUnavailable
		_, err = e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrProviderUnavailable)
		e.conns.verifyErr = nil
	})
	t.Run("another account", func(t *testing.T) {
		e.conns.prepareErr = integrations.ErrExternalIDMismatch
		_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrExternalIDMismatch)
		e.conns.prepareErr = nil
	})
	t.Run("disconnected meanwhile", func(t *testing.T) {
		e.conns.replaceErr = integrations.ErrNotActive
		_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrNotConnected)
		e.conns.replaceErr = nil
	})
	t.Run("forbidden, not found", func(t *testing.T) {
		_, err := e.svc.ReplaceCredentials(e.ctx(), uuid.New(), nil)
		require.ErrorIs(t, err, domain.ErrNotFound)
		e.as(e.agentActor())
		_, err = e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, errForbidden)
		e.as(e.admin)
	})
	t.Run("disconnected", func(t *testing.T) {
		require.NoError(t, e.svc.Disconnect(e.ctx(), in.ID))
		_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrNotConnected)
	})
	t.Run("archived", func(t *testing.T) {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err := e.svc.ReplaceCredentials(e.ctx(), in.ID, nil)
		require.ErrorIs(t, err, domain.ErrArchived)
	})
}

func TestTemplates(t *testing.T) {
	e := newEnv(t)
	in := e.seed(t, "Ventas")
	e.conns.templates = integrations.TemplatePage{Templates: []integrations.Template{{Name: "hello", Language: "es"}}, Next: "n"}

	page, err := e.svc.Templates(e.ctx(), in.ID, "")
	require.NoError(t, err)
	require.Len(t, page.Templates, 1)
	require.False(t, e.conns.templatesInTx, "the provider is asked with no transaction open")

	for want, got := range map[error]error{
		domain.ErrCapabilityUnsupported: integrations.ErrUnsupported,
		domain.ErrCredentialsInvalid:    integrations.ErrCredentialsInvalid,
		domain.ErrProviderUnavailable:   integrations.ErrUnavailable,
		domain.ErrNotConnected:          integrations.ErrNotFound,
	} {
		e.conns.templatesErr = got
		_, err := e.svc.Templates(e.ctx(), in.ID, "")
		require.ErrorIs(t, err, want)
	}
	e.conns.templatesErr = nil

	t.Run("an agent who is not a member does not see the inbox", func(t *testing.T) {
		e.as(e.agentActor())
		_, err := e.svc.Templates(e.ctx(), in.ID, "")
		require.ErrorIs(t, err, domain.ErrNotFound)
		e.as(e.admin)
	})
	t.Run("archived", func(t *testing.T) {
		_, _ = e.repo.Archive(e.ctx(), e.tenant, in.ID, t0)
		_, err := e.svc.Templates(e.ctx(), in.ID, "")
		require.ErrorIs(t, err, domain.ErrArchived)
	})
}
