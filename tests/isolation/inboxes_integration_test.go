//go:build integration

package isolation_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/tests/isolation"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// realInbox creates an inbox of company c through the API (so its credentials and
// webhook token are really sealed) and returns its ids and the webhook token.
func realInbox(t *testing.T, w *isolation.World, c isolation.Company, account string) (inbox, connection uuid.UUID, token string) {
	t.Helper()
	rec := w.Admin(c).Do(http.MethodPost, "/api/v1/inboxes", fmt.Sprintf(
		`{"provider":"dev_fake","name":"%s %s","config":{"account":"%s"},"credentials":{"token":"x"}}`, c.Mark, account, account))
	created := testkit.Decode[struct {
		ID         uuid.UUID `json:"id"`
		Connection struct {
			WebhookURL string `json:"webhook_url"`
		} `json:"connection"`
	}](t, rec, http.StatusCreated)
	token = created.Connection.WebhookURL[strings.LastIndex(created.Connection.WebhookURL, "/")+1:]
	require.NoError(t, w.Env.DB.Pool.QueryRow(context.Background(),
		`SELECT connection_id FROM inboxes WHERE id = $1`, created.ID).Scan(&connection))
	return created.ID, connection, token
}

// Spec 0008 §11: A cannot read, change, disconnect, reconnect, archive or list the members
// of an inbox of B by its UUID, and it answers like an id that does not exist.
func TestInboxesAcrossCompanies(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	admin := w.Admin(a)
	bInbox, _, _ := realInbox(t, w, w.B, "adv-b-1")
	before := w.Snapshot(w.B)

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "", ""},
		{http.MethodPatch, "", `{"version":1,"name":"taken over"}`},
		{http.MethodGet, "/members", ""},
		{http.MethodPost, "/members", `{"user_ids":[]}`},
		{http.MethodDelete, "/members/" + a.AgentID.String(), ""},
		{http.MethodPost, "/disconnect", ""},
		{http.MethodPost, "/reconnect", `{"config":{"account":"adv-b-1"},"credentials":{"token":"x"}}`},
		{http.MethodPost, "/archive", ""},
	} {
		path := "/api/v1/inboxes/" + bInbox.String() + tc.path
		rec := admin.Do(tc.method, path, tc.body)
		missing := admin.Do(tc.method, strings.Replace(path, bInbox.String(), uuid.NewString(), 1), tc.body)
		require.Equal(t, "not_found", testkit.Code(t, rec, http.StatusNotFound), tc.method+" "+tc.path)
		require.Equal(t, testkit.ProblemDetail(t, missing), testkit.ProblemDetail(t, rec), tc.method+" "+tc.path)
		require.Empty(t, isolation.Leaks(rec, w.B))
	}
	require.Equal(t, before, w.Snapshot(w.B), "B is untouched")

	// The list of A shows nothing of B.
	require.Empty(t, isolation.Leaks(admin.Do(http.MethodGet, "/api/v1/inboxes?include_archived=true", ""), w.B))
}

// A person of B is not a member of A: 422 invalid_member, the same for a person that does
// not exist, and nothing is added.
func TestInboxMembersMustBelongToTheCompany(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	admin := w.Admin(a)
	inbox, _, _ := realInbox(t, w, a, "adv-a-members")
	before := w.Snapshot(a)

	foreign := admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox.String()+"/members", fmt.Sprintf(`{"user_ids":[%q]}`, w.B.AgentID))
	missing := admin.Do(http.MethodPost, "/api/v1/inboxes/"+inbox.String()+"/members", fmt.Sprintf(`{"user_ids":[%q]}`, uuid.New()))
	require.Equal(t, "invalid_member", testkit.Code(t, foreign, http.StatusUnprocessableEntity))
	require.Equal(t, testkit.ProblemDetail(t, missing), testkit.ProblemDetail(t, foreign))
	require.Empty(t, isolation.Leaks(foreign, w.B))
	require.Equal(t, before, w.Snapshot(a))
}

// The database itself refuses a cross-company reference, with no help from the code: the
// foreign keys are composite (tenant_id, id). It runs as the table owner, so RLS does not
// get in the way.
func TestCompositeForeignKeys(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	_, aConnection, _ := realInbox(t, w, a, "adv-fk-a")
	bInbox, _, _ := realInbox(t, w, w.B, "adv-fk-b")
	// A connection of B that no inbox uses, so that only the company can be what fails.
	bConnection := uuid.New()
	w.Env.Exec(`INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
		VALUES ($1, $2, 'dev_fake', 'adv-fk-spare', 'disconnected', now(), now())`, bConnection, w.B.ID)

	exec := func(sql string, args ...any) error {
		_, err := w.Env.DB.Pool.Exec(context.Background(), sql, args...)
		return err
	}
	violatesFK := func(err error, what string) {
		var pg *pgconn.PgError
		require.ErrorAs(t, err, &pg, what)
		require.Equal(t, "23503", pg.Code, what)
	}
	// An inbox of A pointing to the connection of B.
	violatesFK(exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, 'stolen', $4)`,
		uuid.New(), a.ID, bConnection, a.AdminID), "inbox of A -> connection of B")
	violatesFK(exec(`UPDATE inboxes SET connection_id = $1 WHERE tenant_id = $2 AND connection_id = $3`,
		bConnection, a.ID, aConnection), "move an inbox of A to the connection of B")
	// A member of A in an inbox of B, and a person who is not a member of A in its inbox.
	violatesFK(exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`,
		a.ID, bInbox, a.AgentID), "member of A in an inbox of B")
	inboxOfA := w.Env.Count(`SELECT 1 FROM inboxes WHERE tenant_id = $1 LIMIT 1`, a.ID)
	require.Equal(t, 1, inboxOfA)
	var aInbox uuid.UUID
	require.NoError(t, w.Env.DB.Pool.QueryRow(context.Background(), `SELECT id FROM inboxes WHERE tenant_id = $1 LIMIT 1`, a.ID).Scan(&aInbox))
	violatesFK(exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`,
		a.ID, aInbox, w.B.AgentID), "person of B as member of an inbox of A")
}

// A token that names company A but belongs to a row of B cannot resolve it: ResolveWebhook
// opens the transaction of the company the token names, and RLS hides the row of B there.
// The hash of the row is set to match the forgery, so that only isolation can reject it.
func TestResolveWebhookWithAnotherCompany(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	_, _, bToken := realInbox(t, w, w.B, "adv-hook-b")
	integ := integrations.New(integrations.Deps{
		Pool: w.Env.DB.AppPool, Logger: testkit.Discard, Keyring: w.Env.Cfg.Keyring, PublicURL: w.Env.Cfg.Auth.PublicURL.String(),
	})

	// Control: the true token finds its connection, in B.
	found, err := integ.ResolveWebhook(context.Background(), bToken)
	require.NoError(t, err)
	require.Equal(t, w.B.ID, found.TenantID)

	// The forgery: the secret of B's token behind the id of A, with the hash of the row set to it.
	raw, err := base64.RawURLEncoding.DecodeString(bToken)
	require.NoError(t, err)
	forged := base64.RawURLEncoding.EncodeToString(append(bytes.Clone(a.ID[:]), raw[16:]...))
	hash := sha256.Sum256([]byte(forged))
	w.Env.Exec(`UPDATE channel_connections SET webhook_token_hash = $1 WHERE id = $2`, hash[:], found.ID)
	_, err = integ.ResolveWebhook(context.Background(), forged)
	require.ErrorIs(t, err, integrations.ErrNotFound)

	// And the unchanged token with the id of A in front, which hashes to nothing.
	plain := base64.RawURLEncoding.EncodeToString(append(bytes.Clone(a.ID[:]), raw[16:]...))
	_, err = integ.ResolveWebhook(context.Background(), plain)
	require.ErrorIs(t, err, integrations.ErrNotFound)
}

// 409 external_id_in_use is the same for any account that another company holds, and it
// names nobody: no id, no company text.
func TestExternalIDInUseSaysNothing(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	admin := w.Admin(a)
	realInbox(t, w, w.B, "adv-taken-1")
	realInbox(t, w, w.B, "adv-taken-2")

	try := func(account string) *httptest.ResponseRecorder {
		return admin.Do(http.MethodPost, "/api/v1/inboxes", fmt.Sprintf(
			`{"provider":"dev_fake","name":"%s","config":{"account":"%s"},"credentials":{"token":"x"}}`, "mine "+account, account))
	}
	one, two := try("adv-taken-1"), try("adv-taken-2")
	require.Equal(t, "external_id_in_use", testkit.Code(t, one, http.StatusConflict))
	require.Equal(t, testkit.ProblemDetail(t, one), testkit.ProblemDetail(t, two), "the account does not change the answer")
	require.Empty(t, isolation.Leaks(one, w.B))
	require.NotContains(t, one.Body.String(), "adv-taken", "not even the account is repeated")
	require.NotContains(t, one.Body.String(), "inbox_id")
	require.Zero(t, w.Env.Count(`SELECT count(*) FROM inboxes WHERE tenant_id = $1 AND name LIKE 'mine %'`, a.ID))
}

// Sealed data is tied to its company and row (AAD): the token sealed for one row does not
// open in another, in another company or in another row of the same company. The detail
// then shows no webhook URL, and says nothing of the other row's token.
func TestSealedDataDoesNotMove(t *testing.T) {
	w := newWorld(t)
	a := w.NewA()
	_, aConn, aToken := realInbox(t, w, a, "adv-aad-a")
	_, bConn, _ := realInbox(t, w, w.B, "adv-aad-b")
	bAdmin := w.Admin(w.B)
	bInboxID := uuid.Nil
	require.NoError(t, w.Env.DB.Pool.QueryRow(context.Background(),
		`SELECT id FROM inboxes WHERE connection_id = $1`, bConn).Scan(&bInboxID))

	url := func(c *testkit.Client, inbox uuid.UUID) (string, string) {
		rec := c.Do(http.MethodGet, "/api/v1/inboxes/"+inbox.String(), "")
		body := testkit.Decode[struct {
			Connection struct {
				WebhookURL *string `json:"webhook_url"`
			} `json:"connection"`
		}](t, rec, http.StatusOK)
		if body.Connection.WebhookURL == nil {
			return "", rec.Body.String()
		}
		return *body.Connection.WebhookURL, rec.Body.String()
	}
	got, _ := url(bAdmin, bInboxID)
	require.NotEmpty(t, got, "control: B's own token opens")

	// A's sealed token and credentials copied over B's row.
	w.Env.Exec(`UPDATE channel_connections b SET webhook_token_enc = a.webhook_token_enc, credentials_enc = a.credentials_enc
		FROM channel_connections a WHERE a.id = $1 AND b.id = $2`, aConn, bConn)
	got, body := url(bAdmin, bInboxID)
	require.Empty(t, got, "A's sealed token does not open in B")
	require.NotContains(t, body, aToken)
	require.NotContains(t, body, a.ID.String())
}
