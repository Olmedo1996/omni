package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// registrar is the fake provider that also registers its webhook (spec 0021).
type registrar struct {
	*fakeProvider
	err      error
	url      string
	token    string
	inTx     bool
	disabled bool
}

func (r *registrar) Capabilities() domain.Capabilities {
	return domain.Capabilities{WebhookRegistration: !r.disabled}
}

func (r *registrar) RegisterWebhook(ctx context.Context, a domain.Account, url string) error {
	r.url, r.token, r.inTx = url, a.Credentials["token"], ctx.Value(txKey{}) != nil
	return r.err
}

func newRegistrarEnv(t *testing.T) (env, *registrar) {
	t.Helper()
	prov := &fakeProvider{}
	r := &registrar{fakeProvider: prov}
	return newEnvWith(t, r, prov, nil), r
}

// Spec 0021 §5.1: the provider gets the webhook URL of the connection and its credentials,
// with no transaction open, and the result is recorded on the connection.
func TestRegisterWebhook_RegistersTheConnectionURLOutsideTheTransaction(t *testing.T) {
	e, r := newRegistrarEnv(t)
	c := e.connected(t, "acct-1")
	got, err := e.svc.Get(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.WebhookPending, got.Webhook.State)

	reg, err := e.svc.RegisterWebhook(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.WebhookRegistered, reg.State)
	require.False(t, r.inTx)
	require.Equal(t, secretToken, r.token)
	require.True(t, strings.HasPrefix(r.url, "https://app.example.com/webhooks/fake_one/"), r.url)

	d, err := e.svc.Details(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, d.WebhookURL, r.url)
	require.Equal(t, domain.WebhookRegistered, d.Webhook.State)
	require.NotNil(t, d.Webhook.At)
}

func TestRegisterWebhook_RecordsWhyTheProviderRefused(t *testing.T) {
	cases := map[string]struct {
		err  error
		code string
	}{
		"url":         {&domain.RejectedError{Code: domain.WebhookURLRejected}, domain.WebhookURLRejected},
		"credentials": {domain.ErrRejected, domain.WebhookCredentialsRejected},
		"down":        {domain.ErrUnavailable, domain.WebhookUnavailable},
		"other":       {context.DeadlineExceeded, domain.WebhookUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e, r := newRegistrarEnv(t)
			r.err = tc.err
			c := e.connected(t, "acct-1")
			reg, err := e.svc.RegisterWebhook(e.ctx(), c.ID)
			require.NoError(t, err, "a refusal is a result, not an error")
			require.Equal(t, domain.WebhookFailed, reg.State)
			require.Equal(t, tc.code, reg.Code)
			got, err := e.svc.Get(e.ctx(), c.ID)
			require.NoError(t, err)
			require.Equal(t, tc.code, got.Webhook.Code)
			// Only a refusal of the credentials marks them invalid (as a failed send would).
			require.Equal(t, tc.code == domain.WebhookCredentialsRejected, got.CredentialsState == domain.CredentialsInvalid)
		})
	}
}

// Spec 0021 §6: new credentials make what is registered stale; a result about the old ones
// is not recorded over them.
func TestRegisterWebhook_NewCredentialsMakeTheRegistrationPendingAgain(t *testing.T) {
	e, _ := newRegistrarEnv(t)
	c := e.connected(t, "acct-1")
	_, err := e.svc.RegisterWebhook(e.ctx(), c.ID)
	require.NoError(t, err)

	p, err := e.svc.PrepareReplacement(e.ctx(), c.ID, cred("new-token"))
	require.NoError(t, err)
	_, err = e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, p)
	require.NoError(t, err)
	got, err := e.svc.Get(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.WebhookPending, got.Webhook.State)

	// A late result for version 1 changes nothing.
	ok, err := e.repo.SetWebhookState(e.ctx(), e.tenant, c.ID, 1, domain.WebhookRegistration{State: domain.WebhookRegistered}, fixedClock{}.Now())
	require.NoError(t, err)
	require.False(t, ok)
}

func TestRegisterWebhook_RefusesAProviderWithoutTheCapabilityOrAnInactiveConnection(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	_, err := e.svc.RegisterWebhook(e.ctx(), c.ID)
	require.ErrorIs(t, err, domain.ErrUnsupported)

	e2, r := newRegistrarEnv(t)
	r.disabled = true
	c2 := e2.connected(t, "acct-2")
	_, err = e2.svc.RegisterWebhook(e2.ctx(), c2.ID)
	require.ErrorIs(t, err, domain.ErrUnsupported)

	e3, _ := newRegistrarEnv(t)
	c3 := e3.connected(t, "acct-3")
	require.NoError(t, e3.svc.DisconnectTx(e3.ctx(), c3.ID))
	_, err = e3.svc.RegisterWebhook(e3.ctx(), c3.ID)
	require.ErrorIs(t, err, domain.ErrNotActive)
}
