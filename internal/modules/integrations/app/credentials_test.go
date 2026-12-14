package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
)

// Spec 0020 §6: an outbound adapter reads the credentials with their version, outside
// any transaction of its caller.
func TestSendingCredentials_ReturnsTheDecryptedCredentialsAndTheirVersion(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	s, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, secretToken, s.Credentials["token"])
	require.Equal(t, domain.CredentialsOK, s.Connection.CredentialsState)
	require.Equal(t, int32(1), s.Connection.CredentialsVersion)
	require.Equal(t, "acct-1", s.Connection.ExternalID)
}

func TestSendingCredentials_DisconnectedIsNotFound(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	_, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

// Five rejections of the same credentials change the state once (the concurrent case is
// proven against PostgreSQL in the integration tests).
func TestMarkCredentialsInvalid_OnlyTheFirstRejectionChangesTheState(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	changed := 0
	for range 5 {
		ok, err := e.svc.MarkCredentialsInvalid(e.ctx(), c.ID, 1)
		require.NoError(t, err)
		if ok {
			changed++
		}
	}
	require.Equal(t, 1, changed)
	s, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CredentialsInvalid, s.Connection.CredentialsState)
	require.Contains(t, e.logs.String(), "connection.credentials_invalid")
	require.NotContains(t, e.logs.String(), secretToken)
}

// A rejection of the old token, read before the new one was pasted, leaves the new one ok.
func TestMarkCredentialsInvalid_ARejectionOfReplacedCredentialsChangesNothing(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	p, err := e.svc.PrepareReplacement(e.ctx(), c.ID, cred("tok-2"))
	require.NoError(t, err)
	_, err = e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, p)
	require.NoError(t, err)

	ok, err := e.svc.MarkCredentialsInvalid(e.ctx(), c.ID, 1)
	require.NoError(t, err)
	require.False(t, ok)
	s, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CredentialsOK, s.Connection.CredentialsState)
	require.Equal(t, "tok-2", s.Credentials["token"])
	require.Equal(t, int32(2), s.Connection.CredentialsVersion)
}

func TestReplaceCredentials_MakesInvalidCredentialsValidAgain(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	_, err := e.svc.MarkCredentialsInvalid(e.ctx(), c.ID, 1)
	require.NoError(t, err)
	p, err := e.svc.PrepareReplacement(e.ctx(), c.ID, cred("tok-2"))
	require.NoError(t, err)
	got, err := e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, p)
	require.NoError(t, err)
	require.Equal(t, domain.CredentialsOK, got.CredentialsState)
	s, err := e.svc.SendingCredentials(e.ctx(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.CredentialsOK, s.Connection.CredentialsState)
}

func TestReplaceCredentials_RefusesAnotherAccountOrADisconnectedConnection(t *testing.T) {
	e := newEnv(t)
	c := e.connected(t, "acct-1")
	other := e.connected(t, "acct-2")
	p, err := e.svc.PrepareReplacement(e.ctx(), other.ID, cred("tok-2"))
	require.NoError(t, err)
	_, err = e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, p)
	require.ErrorIs(t, err, domain.ErrExternalIDMismatch)

	same, err := e.svc.PrepareReplacement(e.ctx(), c.ID, cred("tok-2"))
	require.NoError(t, err)
	require.NoError(t, e.svc.DisconnectTx(e.ctx(), c.ID))
	_, err = e.svc.ReplaceCredentialsTx(e.ctx(), c.ID, same)
	require.ErrorIs(t, err, domain.ErrNotActive)
	_, err = e.svc.PrepareReplacement(e.ctx(), c.ID, cred("tok-3"))
	require.ErrorIs(t, err, domain.ErrNotActive)
}
