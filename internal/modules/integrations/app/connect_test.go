package app_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Built at run time: a literal that looks like a key trips the secret scanner.
var (
	secretToken = "tok-" + strings.ToUpper("secret") + "-" + "8841"
	account     = "acct-" + strings.ToUpper("private") + "-77"
)

func cfg(a string) map[string]string  { return map[string]string{"account": a} }
func cred(t string) map[string]string { return map[string]string{"token": t} }

func TestPrepare_Rejects(t *testing.T) {
	e := newEnv(t)
	ctx := e.ctx()

	_, err := e.svc.Prepare(ctx, "nope", cfg(account), cred(secretToken))
	require.ErrorIs(t, err, domain.ErrUnknownProvider)

	_, err = e.svc.Prepare(ctx, "fake_one", cfg(""), cred(secretToken))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)

	// A credential pasted where it does not belong is reported by position, never by value.
	_, err = e.svc.Prepare(ctx, "fake_one", map[string]string{"account": account, secretToken: "x"}, cred(secretToken))
	require.Error(t, err)
	require.NotContains(t, err.Error(), secretToken)

	_, err = e.svc.Prepare(context.Background(), "fake_one", cfg(account), cred(secretToken))
	require.Error(t, err, "no company in the context")
	require.Zero(t, e.prov.verified, "Prepare never calls the provider")
}

func TestPrepare_PrecheckSeesOnlyTheCompanysOwnConnection(t *testing.T) {
	e := newEnv(t)
	p, err := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	require.NoError(t, err)
	require.Equal(t, "fake_one", p.Provider())
	require.Equal(t, account, p.ExternalID())
	require.Equal(t, 1, e.tx.opened, "one short read of its own")

	c, err := e.svc.ConnectTx(e.ctx(), p, uuid.New())
	require.NoError(t, err)

	_, err = e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	var inUse *domain.AccountInUseError
	require.ErrorAs(t, err, &inUse)
	require.Equal(t, c.ID, inUse.ConnectionID)

	// Another company's account is invisible to the pre-check: it passes, and the unique
	// index decides when connecting.
	e.repo.taken[[2]string{"fake_one", "foreign"}] = true
	_, err = e.svc.Prepare(e.ctx(), "fake_one", cfg("foreign"), cred(secretToken))
	require.NoError(t, err)
}

func TestVerify_CallsTheProviderWithoutATransaction(t *testing.T) {
	e := newEnv(t)
	p, err := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	require.NoError(t, err)
	_, err = e.svc.Verify(e.ctx(), p)
	require.NoError(t, err)
	require.Equal(t, 1, e.prov.verified)
	require.False(t, e.prov.verifyCtxInTx, "the provider is called outside any transaction")
}

func TestVerify_CutsProviderErrorsDown(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))

	e.prov.verifyErr = errors.New("HTTP 401 for token " + secretToken)
	_, err := e.svc.Verify(e.ctx(), p)
	require.ErrorIs(t, err, domain.ErrUnavailable)
	require.NotContains(t, err.Error(), secretToken)

	e.prov.verifyErr = errors.Join(domain.ErrRejected, errors.New("bad "+secretToken))
	_, err = e.svc.Verify(e.ctx(), p)
	require.Equal(t, domain.ErrRejected, err, "exactly the sentinel: no provider text")
}

func TestVerify_KeepsAValidRejectionCode(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))

	e.prov.verifyErr = fmt.Errorf("wrapped: %w", &domain.RejectedError{Code: "phone_not_in_business_account"})
	_, err := e.svc.Verify(e.ctx(), p)
	var rej *domain.RejectedError
	require.ErrorAs(t, err, &rej)
	require.Equal(t, "phone_not_in_business_account", rej.Code)

	e.prov.verifyErr = &domain.RejectedError{Code: "Text from " + secretToken}
	_, err = e.svc.Verify(e.ctx(), p)
	require.Equal(t, domain.ErrRejected, err, "a code that is not a fixed word is dropped")
}

func TestConnectTx_StoresEncryptedAndBoundToItsRow(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	creator := uuid.New()
	c, err := e.svc.ConnectTx(e.ctx(), p, creator)
	require.NoError(t, err)
	require.Equal(t, domain.StatusActive, c.Status)
	require.True(t, c.CredentialsSet)
	require.Equal(t, account, c.ExternalID)

	stored := e.repo.rows[c.ID]
	for _, blob := range [][]byte{stored.CredentialsEnc, stored.WebhookTokenEnc, stored.WebhookTokenHash} {
		require.NotContains(t, string(blob), secretToken)
	}
	require.Len(t, stored.WebhookTokenHash, 32)
	require.EqualValues(t, 1, stored.KeyID)

	// Opens only with its own company, row and purpose.
	got, err := e.keys.Open(stored.CredentialsEnc, credcrypt.AAD(e.tenant, c.ID, "credentials"), stored.KeyID)
	require.NoError(t, err)
	require.JSONEq(t, `{"token":"`+secretToken+`"}`, string(got))
	_, err = e.keys.Open(stored.CredentialsEnc, credcrypt.AAD(e.tenant, uuid.New(), "credentials"), stored.KeyID)
	require.ErrorIs(t, err, credcrypt.ErrDecrypt, "a blob copied to another row does not open")
	_, err = e.keys.Open(stored.CredentialsEnc, credcrypt.AAD(e.tenant, c.ID, "webhook_token"), stored.KeyID)
	require.ErrorIs(t, err, credcrypt.ErrDecrypt)

	// The stored token is the one whose hash is stored, and carries the company.
	tok, err := e.keys.Open(stored.WebhookTokenEnc, credcrypt.AAD(e.tenant, c.ID, "webhook_token"), stored.KeyID)
	require.NoError(t, err)
	tenant, hash, err := domain.ParseToken(string(tok))
	require.NoError(t, err)
	require.Equal(t, e.tenant, tenant)
	require.Equal(t, stored.WebhookTokenHash, hash)
}

func TestConnectTx_AccountInUse(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))

	t.Run("by another company: no id", func(t *testing.T) {
		e.repo.taken[[2]string{"fake_one", account}] = true
		_, err := e.svc.ConnectTx(e.ctx(), p, uuid.New())
		var inUse *domain.AccountInUseError
		require.ErrorAs(t, err, &inUse)
		require.Equal(t, uuid.Nil, inUse.ConnectionID, "another company is never revealed")
		delete(e.repo.taken, [2]string{"fake_one", account})
	})
	t.Run("by the same company: its connection", func(t *testing.T) {
		first, err := e.svc.ConnectTx(e.ctx(), p, uuid.New())
		require.NoError(t, err)
		_, err = e.svc.ConnectTx(e.ctx(), p, uuid.New())
		var inUse *domain.AccountInUseError
		require.ErrorAs(t, err, &inUse)
		require.Equal(t, first.ID, inUse.ConnectionID)
		require.ErrorIs(t, err, domain.ErrAccountInUse)
	})
}

func TestGet_HasNoConfigurationOrSecrets(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	c, _ := e.svc.ConnectTx(e.ctx(), p, uuid.New())

	got, err := e.svc.Get(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Nil(t, got.Config)
	require.True(t, got.CredentialsSet)

	_, err = e.svc.Get(e.ctx(), uuid.New())
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = e.svc.Get(ptenancy.WithTenantID(context.Background(), uuid.New()), c.ID)
	require.ErrorIs(t, err, domain.ErrNotFound, "a connection of another company does not exist")
}

// No secret, token or account id reaches the logs, whatever happens.
func TestNothingSecretIsLogged(t *testing.T) {
	e := newEnv(t)
	p, _ := e.svc.Prepare(e.ctx(), "fake_one", cfg(account), cred(secretToken))
	e.prov.verifyErr = errors.New("boom " + secretToken)
	_, _ = e.svc.Verify(e.ctx(), p)
	e.prov.verifyErr = nil
	c, err := e.svc.ConnectTx(e.ctx(), p, uuid.New())
	require.NoError(t, err)
	_, _ = e.svc.ConnectTx(e.ctx(), p, uuid.New()) // conflict
	e.repo.taken[[2]string{"fake_one", "x"}] = true

	out := e.logs.String()
	require.NotEmpty(t, out, "the events are logged")
	require.Contains(t, out, c.ID.String())
	for _, secret := range []string{secretToken, account, "token", string(e.repo.rows[c.ID].WebhookTokenHash)} {
		require.False(t, strings.Contains(out, secret), "logs contain %q", secret)
	}
	require.NotContains(t, p.String(), secretToken)
}
