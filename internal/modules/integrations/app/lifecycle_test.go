package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

func (e env) connected(t *testing.T, a string) domain.Connection {
	t.Helper()
	p, err := e.svc.Prepare(e.ctx(), "fake_one", cfg(a), cred(secretToken))
	require.NoError(t, err)
	c, err := e.svc.ConnectTx(e.ctx(), p, uuid.New())
	require.NoError(t, err)
	return c
}

func (e env) prepared(t *testing.T, a, token string) app.Prepared {
	t.Helper()
	p, err := e.svc.Prepare(e.ctx(), "fake_one", cfg(a), cred(token))
	require.NoError(t, err)
	return p
}

func TestDisconnectTx_IsIdempotentAndErasesSecrets(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	row := e.repo.rows[c.ID]
	require.Nil(t, row.CredentialsEnc)
	require.Nil(t, row.WebhookTokenEnc)
	require.Nil(t, row.WebhookTokenHash)

	logged := e.logs.Len()
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID), "second time changes nothing")
	require.Equal(t, logged, e.logs.Len(), "and logs nothing")

	require.ErrorIs(t, e.svc.DisconnectTx(e.ctx(), uuid.New()), domain.ErrNotFound)
}

func TestReconnectTx(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	oldHash := e.repo.rows[c.ID].WebhookTokenHash

	t.Run("an active connection is not reconnected", func(t *testing.T) {
		_, err := e.svc.ReconnectTx(e.ctx(), c.ID, e.prepared(t, "other-acct", secretToken))
		require.ErrorIs(t, err, domain.ErrNotDisconnected)
	})
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))

	t.Run("another account is refused", func(t *testing.T) {
		_, err := e.svc.ReconnectTx(e.ctx(), c.ID, e.prepared(t, "other-acct", secretToken))
		require.ErrorIs(t, err, domain.ErrExternalIDMismatch)
	})
	t.Run("the same account reuses the row with a new token", func(t *testing.T) {
		got, err := e.svc.ReconnectTx(e.ctx(), c.ID, e.prepared(t, account, "new-credentials"))
		require.NoError(t, err)
		require.Equal(t, c.ID, got.ID, "the id never changes")
		require.True(t, got.Active())
		require.NotEqual(t, oldHash, e.repo.rows[c.ID].WebhookTokenHash, "the old URL stops working")
	})
	t.Run("not found", func(t *testing.T) {
		_, err := e.svc.ReconnectTx(e.ctx(), uuid.New(), e.prepared(t, "free-acct", "x"))
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestReconnectTx_AccountTakenMeanwhile(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	p := e.prepared(t, account, secretToken)

	// Another company connects it.
	e.repo.taken[[2]string{"fake_one", account}] = true
	_, err := e.svc.ReconnectTx(e.ctx(), c.ID, p)
	var inUse *domain.AccountInUseError
	require.ErrorAs(t, err, &inUse)
	require.Equal(t, uuid.Nil, inUse.ConnectionID)
	require.Equal(t, domain.StatusDisconnected, e.repo.rows[c.ID].status, "nothing changed")
}

func TestDetails(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)

	d, err := e.svc.Details(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, cfg(account), d.Config)
	require.True(t, d.CredentialsSet)
	require.Regexp(t, `^https://app\.example\.com/webhooks/fake_one/[A-Za-z0-9_-]{64}$`, d.WebhookURL)

	// The URL carries the token whose hash is stored: it routes back to this connection.
	token := d.WebhookURL[len("https://app.example.com/webhooks/fake_one/"):]
	got, err := e.svc.ResolveWebhook(e.ctx(), token)
	require.NoError(t, err)
	require.Equal(t, c.ID, got.ID)

	// Disconnected: no URL.
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	d, err = e.svc.Details(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Empty(t, d.WebhookURL)
	require.False(t, d.Active())
}

func TestDetails_UndecryptableTokenGivesNoURLAndAnErrorWithoutData(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	e.repo.rows[c.ID].KeyID = 9 // a key this process does not have
	e.logs.Reset()

	d, err := e.svc.Details(e.ctx(), c.ID)
	require.NoError(t, err, "the page still works")
	require.Empty(t, d.WebhookURL)
	out := e.logs.String()
	require.Contains(t, out, "level=ERROR")
	require.Contains(t, out, "unknown_key")
	require.NotContains(t, out, account)
}

func TestResolveWebhook_AllFailuresLookAlike(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	d, _ := e.svc.Details(e.ctx(), c.ID)
	token := d.WebhookURL[len("https://app.example.com/webhooks/fake_one/"):]

	// A well formed token that matches nothing.
	forged, _ := domain.NewToken(e.tenant, make([]byte, 32))
	// A valid token of another company: the lookup runs as that company and finds nothing.
	foreign, _ := domain.NewToken(uuid.New(), make([]byte, 32))
	for name, tok := range map[string]string{"empty": "", "garbage": "!!!", "unknown": forged, "other company": foreign} {
		_, err := e.svc.ResolveWebhook(context.Background(), tok)
		require.ErrorIs(t, err, domain.ErrNotFound, name)
	}
	before := e.tx.opened
	_, err := e.svc.ResolveWebhook(context.Background(), "garbage")
	require.Error(t, err)
	require.Equal(t, before, e.tx.opened, "a malformed token opens no transaction")

	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	_, err = e.svc.ResolveWebhook(context.Background(), token)
	require.ErrorIs(t, err, domain.ErrNotFound, "a disconnected connection does not resolve")
}

func TestList_ReturnsOnlyTheCompanysConnections(t *testing.T) {
	e := newEnv(t)
	a, b := e.connected(t, "acct-1"), e.connected(t, "acct-2")
	got, err := e.svc.List(e.ctx(), []uuid.UUID{a.ID, b.ID, uuid.New()})
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, cfg("acct-1"), got[a.ID].Config)

	none, err := e.svc.List(e.ctx(), nil)
	require.NoError(t, err)
	require.Empty(t, none)

	foreign, err := e.svc.List(ptenancy.WithTenantID(context.Background(), uuid.New()), []uuid.UUID{a.ID})
	require.NoError(t, err)
	require.Empty(t, foreign, "another company sees nothing")
}

func TestResolveWebhookSecrets(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, account)
	d, _ := e.svc.Details(e.ctx(), c.ID)
	token := d.WebhookURL[len("https://app.example.com/webhooks/fake_one/"):]

	got, creds, err := e.svc.ResolveWebhookSecrets(context.Background(), token)
	require.NoError(t, err)
	require.Equal(t, c.ID, got.ID)
	require.NotEmpty(t, creds, "the decrypted credentials come with the connection")

	_, _, err = e.svc.ResolveWebhookSecrets(context.Background(), "garbage")
	require.ErrorIs(t, err, domain.ErrNotFound)

	e.repo.rows[c.ID].KeyID = 9 // a key this process does not have
	_, creds, err = e.svc.ResolveWebhookSecrets(context.Background(), token)
	require.Error(t, err, "cannot decrypt: no secrets, and an error the caller treats as unavailable")
	require.Nil(t, creds)
	require.NotContains(t, err.Error(), secretToken)
}
