//go:build integration

package tenancy_test

import (
	"crypto/sha256"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var inviteLink = regexp.MustCompile(origin + `/invite\?token=([A-Za-z0-9_-]{64})`)

// tokenOf returns the token of the link in an email body.
func tokenOf(t *testing.T, body string) string {
	t.Helper()
	m := inviteLink.FindStringSubmatch(body)
	require.NotNil(t, m, "no invitation link in %q", body)
	return m[1]
}

// storedHash is the token hash of the invitation in the database (nil until sent).
func (e *env) storedHash(invitationID uuid.UUID) []byte {
	e.T.Helper()
	var h []byte
	require.NoError(e.T, e.DB.Pool.QueryRow(e.T.Context(), `SELECT token_hash FROM invitations WHERE id = $1`, invitationID).Scan(&h))
	return h
}

func TestInvitationEmail_SentWithLinkInCompanyLanguage(t *testing.T) {
	tm := newTeam(t)
	mp := tm.e.WithMailpit()
	inv := tm.invite("zoe@example.com", "supervisor")

	msgs := mp.WaitFor(t, 1)
	require.Equal(t, "zoe@example.com", msgs[0].To)
	require.Contains(t, msgs[0].Subject, "Acme")
	require.Contains(t, msgs[0].Text, "supervisor/a", "Spanish: the company's default language")
	require.Contains(t, msgs[0].Text, "ana")

	// Only the hash of the token is stored, and it is the one of the link.
	tok := tokenOf(t, msgs[0].Text)
	h := sha256.Sum256([]byte(tok))
	require.Equal(t, h[:], tm.e.storedHash(inv.ID))
	require.NotNil(t, tm.invitations()[0].LastSentAt)

	// A resend makes a new link: the previous one stops working. (A resend while the
	// job still runs is absorbed by its uniqueness: the email in flight is the open one.)
	require.Eventually(t, func() bool { return tm.e.pendingJobs(inv.ID) == 0 }, 10*time.Second, 50*time.Millisecond)
	require.Equal(t, http.StatusAccepted, tm.admin.Do(http.MethodPost, "/api/v1/tenant/invitations/"+inv.ID.String()+"/resend", "").Code)
	msgs = mp.WaitFor(t, 2)
	tok2 := tokenOf(t, msgs[0].Text)
	require.NotEqual(t, tok, tok2)
	h2 := sha256.Sum256([]byte(tok2))
	require.Equal(t, h2[:], tm.e.storedHash(inv.ID))

	// Neither the email nor the token reach the logs.
	require.NotContains(t, tm.e.Logs.String(), "zoe@example.com")
	require.NotContains(t, tm.e.Logs.String(), tok)
}

func TestInvitationEmail_RevokedIsNotSent(t *testing.T) {
	tm := newTeam(t)
	inv := tm.invite("zoe@example.com", "agent")
	require.Equal(t, http.StatusNoContent, tm.admin.Do(http.MethodDelete, "/api/v1/tenant/invitations/"+inv.ID.String(), "").Code)

	mp := tm.e.WithMailpit()
	other := tm.invite("max@example.com", "agent").ID
	msgs := mp.WaitFor(t, 1)
	require.Len(t, msgs, 1)
	require.Equal(t, "max@example.com", msgs[0].To)
	require.Nil(t, tm.e.storedHash(inv.ID), "the revoked invitation never got a token")
	require.NotNil(t, tm.e.storedHash(other))
	require.Eventually(t, func() bool { return tm.e.pendingJobs(inv.ID) == 0 }, 10*time.Second, 100*time.Millisecond)
}
