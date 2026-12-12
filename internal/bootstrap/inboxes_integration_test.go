//go:build integration

package bootstrap_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/tests/testkit"
)

type inboxBody struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	MyAccess   string `json:"my_access"`
	Connection struct {
		Provider       string  `json:"provider"`
		Status         string  `json:"status"`
		ExternalID     *string `json:"external_id"`
		CredentialsSet *bool   `json:"credentials_set"`
		WebhookURL     *string `json:"webhook_url"`
	} `json:"connection"`
}

// Spec 0008 §7 and §10 through the whole API: the status and code of each failure, who
// sees which fields, and that no answer carries credentials or the token outside of
// webhook_url.
func TestInboxes_HTTP(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	agent := e.Login(mustUser(e, "agent@example.com", tenant, "agent"))
	admin.Activate(tenant)
	agent.Activate(tenant)

	create := func(c *testkit.Client, account, token string) (string, int, string) {
		body := `{"provider":"dev_fake","name":"` + account + `","config":{"account":"` + account + `"},"credentials":{"token":"` + token + `"}}`
		rec := c.Do(http.MethodPost, "/api/v1/inboxes", body)
		return rec.Body.String(), rec.Code, account
	}

	// 403: an agent cannot create, nor read the list of providers.
	_, code, _ := create(agent, "agent-try", "tok-1")
	require.Equal(t, http.StatusForbidden, code)
	require.Equal(t, http.StatusForbidden, agent.Do(http.MethodGet, "/api/v1/providers", "").Code)

	// 201: the admin sees the webhook URL once, never the credentials.
	raw, code, _ := create(admin, "sales", "tok-SECRET-value")
	require.Equal(t, http.StatusCreated, code, raw)
	require.NotContains(t, raw, "tok-SECRET-value", "credentials are never returned")
	var created inboxBody
	rec := admin.Do(http.MethodPost, "/api/v1/inboxes", `{"provider":"dev_fake","name":"support","config":{"account":"support"},"credentials":{"token":"x"}}`)
	created = testkit.Decode[inboxBody](t, rec, http.StatusCreated)
	require.NotNil(t, created.Connection.WebhookURL)
	require.Contains(t, *created.Connection.WebhookURL, "/webhooks/dev_fake/")
	require.True(t, *created.Connection.CredentialsSet)

	// The detail repeats the URL for an admin; the list never has it.
	detail := testkit.Decode[inboxBody](t, admin.Do(http.MethodGet, "/api/v1/inboxes/"+created.ID, ""), http.StatusOK)
	require.Equal(t, *created.Connection.WebhookURL, *detail.Connection.WebhookURL)
	list := admin.Do(http.MethodGet, "/api/v1/inboxes", "").Body.String()
	require.NotContains(t, list, "webhook_url\":\"http")
	require.NotContains(t, list, "/webhooks/")

	// An agent who is not a member sees nothing of it: 404, like an id that does not exist.
	require.Equal(t, "not_found", testkit.Code(t, agent.Do(http.MethodGet, "/api/v1/inboxes/"+created.ID, ""), http.StatusNotFound))

	// 409: the same account and the same name.
	_, code, _ = create(admin, "support", "tok-2")
	require.Equal(t, http.StatusConflict, code)
	dup := admin.Do(http.MethodPost, "/api/v1/inboxes", `{"provider":"dev_fake","name":"support","config":{"account":"other"},"credentials":{"token":"x"}}`)
	require.Equal(t, "inbox_name_taken", testkit.Code(t, dup, http.StatusConflict))
	again := admin.Do(http.MethodPost, "/api/v1/inboxes", `{"provider":"dev_fake","name":"third","config":{"account":"support"},"credentials":{"token":"x"}}`)
	problem := testkit.Decode[map[string]any](t, again, http.StatusConflict)
	require.Equal(t, "already_connected", problem["code"])
	require.Equal(t, created.ID, problem["meta"].(map[string]any)["inbox_id"])

	// 422: rejected credentials; 503: provider down; nothing is written by either.
	rejected, code, _ := create(admin, "bad", "invalid")
	require.Equal(t, http.StatusUnprocessableEntity, code)
	require.Contains(t, rejected, "credentials_rejected")
	down, code, _ := create(admin, "slow", "down")
	require.Equal(t, http.StatusServiceUnavailable, code)
	require.Contains(t, down, "provider_unavailable")
	require.Zero(t, e.Count(`SELECT count(*) FROM inboxes WHERE name IN ('bad','slow')`))

	// 422: a field error and an unknown provider.
	require.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"dev_fake","name":"","config":{"account":"nameless"},"credentials":{"token":"x"}}`), http.StatusUnprocessableEntity))
	require.Equal(t, "unknown_provider", testkit.Code(t, admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"nope","name":"n","config":{},"credentials":{}}`), http.StatusUnprocessableEntity))

	// 400: a body over 16 KiB is refused.
	huge := `{"provider":"dev_fake","name":"` + strings.Repeat("a", 17<<10) + `"}`
	require.GreaterOrEqual(t, admin.Do(http.MethodPost, "/api/v1/inboxes", huge).Code, http.StatusBadRequest)

	// Nothing the API said about creating them put a credential or a token in the logs.
	logs := e.Logs.String()
	require.NotContains(t, logs, "tok-SECRET-value")
	require.NotContains(t, logs, strings.TrimPrefix(*created.Connection.WebhookURL, "http://localhost:5173/webhooks/dev_fake/"))
}

// mustUser makes a user who belongs to tenant with role and returns the email to log in.
func mustUser(e *testkit.Env, email string, tenant any, role string) string {
	uid := e.User(email)
	e.Exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, tenant, uid, role)
	return email
}

// Decision 13: creating an inbox calls the provider, so a company gets 10 tries an hour
// (successful or not) and then 429 with Retry-After.
func TestInboxes_CreateIsRateLimited(t *testing.T) {
	e := testkit.New(t)
	e.WithValkey()
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "admin@example.com", tenant, "admin"))
	admin.Activate(tenant)

	for i := range 10 {
		name := "box" + string(rune('a'+i))
		rec := admin.Do(http.MethodPost, "/api/v1/inboxes",
			`{"provider":"dev_fake","name":"`+name+`","config":{"account":"`+name+`"},"credentials":{"token":"x"}}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	rec := admin.Do(http.MethodPost, "/api/v1/inboxes",
		`{"provider":"dev_fake","name":"boxz","config":{"account":"boxz"},"credentials":{"token":"x"}}`)
	require.Equal(t, "rate_limited", testkit.Code(t, rec, http.StatusTooManyRequests))
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
}
