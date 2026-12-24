package isolation

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	intjobs "github.com/Olmedo1996/omni/internal/modules/integrations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// inboxesModule registers the operations and tables of spec 0008 (inboxes, inbox members
// and channel connections of the integrations module).
func inboxesModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	offInbox := Ref(func(c Company) uuid.UUID { return c.OffInboxID })
	member := Ref(func(c Company) uuid.UUID { return c.AgentID })
	// A person of the company who is not in the seeded inbox, so adding changes something.
	notYetMember := Ref(func(c Company) uuid.UUID { return c.SecondAdmin })
	body := func(m map[string]any) func(Company) map[string]any {
		return func(Company) map[string]any { return m }
	}
	credentials := map[string]any{"token": "demo-token"}
	// A person who is not a member of the company is rejected as invalid_member, the same
	// for a person of B and for one that does not exist; and removing someone who is not
	// in the inbox is an idempotent no-op that says nothing.
	invalidMember := Rejection{Status: http.StatusUnprocessableEntity, Code: "invalid_member"}

	return Module{
		Name: "inboxes",
		Seed: func(e *testkit.Env, c *Company) { seedInboxes(e, c); seedEmailOAuth(e, c) },
		Operations: []Operation{
			{ID: "listProviders", Class: Tenant},
			{ID: "listInboxes", Class: Tenant, Plain: map[string]string{"include_archived": "true"}},
			{ID: "createInbox", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"provider": "dev_fake", "name": c.Mark + " new inbox",
						"config": map[string]any{"account": "iso-" + id.New().String()}, "credentials": credentials}
				},
				BodyIDs:    map[string]Ref{"member_ids[]": member},
				Rejections: map[string]Rejection{"member_ids[]": invalidMember}},
			{ID: "getInbox", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "updateInbox", Class: Tenant, PathIDs: map[string]Ref{"id": inbox},
				Body: func(c Company) map[string]any { return map[string]any{"version": 1, "name": c.Mark + " renamed"} }},
			{ID: "listInboxMembers", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "addInboxMembers", Class: Tenant, PathIDs: map[string]Ref{"id": inbox},
				Body:       body(map[string]any{"user_ids": []any{}}),
				BodyIDs:    map[string]Ref{"user_ids[]": notYetMember},
				Rejections: map[string]Rejection{"user_ids[]": invalidMember}},
			// Spec 0027: a person who is not a member of the inbox is not_found.
			{ID: "updateInboxMember", Class: Tenant, PathIDs: map[string]Ref{"id": inbox, "user_id": member},
				Body: body(map[string]any{"auto_assign": false})},
			{ID: "removeInboxMember", Class: Tenant, PathIDs: map[string]Ref{"id": inbox, "user_id": member},
				Rejections: map[string]Rejection{"user_id": {Status: http.StatusNoContent}}},
			{ID: "disconnectInbox", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "reconnectInbox", Class: Tenant, PathIDs: map[string]Ref{"id": offInbox},
				Body: func(c Company) map[string]any {
					return map[string]any{"config": map[string]any{"account": c.OffAccount}, "credentials": credentials}
				}},
			{ID: "archiveInbox", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "listInboxTemplates", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}, Plain: map[string]string{"cursor": "next"}},
			{ID: "replaceInboxCredentials", Class: Tenant, PathIDs: map[string]Ref{"id": inbox},
				Body: func(Company) map[string]any { return map[string]any{"credentials": credentials} }},
			{ID: "registerInboxWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			// Spec 0023.
			{ID: "getInboxHealth", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "checkInboxHealth", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "rotateInboxWebhookToken", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			// Spec 0044: the providers are the installation's; a sign-in is kept for the person
			// and company of the session, and the callback finds only attempts of that company.
			{ID: "listEmailOAuthProviders", Class: Tenant},
			{ID: "startEmailOAuth", Class: Tenant, Plain: map[string]string{"provider": "google"},
				Body:    func(Company) map[string]any { return map[string]any{} },
				BodyIDs: map[string]Ref{"inbox_id": Ref(func(c Company) uuid.UUID { return c.OAuthInboxID })}},
			{ID: "finishEmailOAuth", Class: Tenant, Plain: map[string]string{
				"provider": "google", "state": "iso-state", "code": "iso-code", "error": "access_denied"}},
		},
		Jobs: []Job{
			{Kind: "integrations.check_connection", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return intjobs.CheckConnectionArgs{Tenant: argsTenant, ConnectionID: object.ConnectionID}
				}},
			// Global: they list the companies and visit each in its own transaction.
			{Kind: "integrations.schedule_health_checks", Class: SystemJob},
			{Kind: "integrations.reencrypt_credentials", Class: SystemJob},
			{Kind: "inboxes.purge_oauth_attempts", Class: SystemJob},
		},
	}
}

// seedInboxes adds to a company an active connection with its inbox (and one member), and
// a disconnected connection with its inbox, to reconnect. The credentials are sealed with
// the keyring of the suite, so the operations that read them (the templates) work, and so
// is a webhook token, which registering the webhook puts in its URL (spec 0021); its hash
// is random, so no webhook resolves to it. Accounts are valid dev_fake accounts, so the
// operations that go through the provider can use them.
func seedInboxes(e *testkit.Env, c *Company) {
	c.ConnectionID, c.InboxID = id.New(), id.New()
	c.OffConnectionID, c.OffInboxID = id.New(), id.New()
	c.OffAccount = fmt.Sprintf("iso-off-%s", c.OffConnectionID)
	// The hash matches the sealed token, as on a real connection: a rotation checks it.
	token := "iso-webhook-" + c.ConnectionID.String()
	sum := sha256.Sum256([]byte(token))
	hash := sum[:]
	creds, keyID, err := e.Cfg.Keyring.Seal([]byte(`{"token":"iso"}`), credcrypt.AAD(c.ID, c.ConnectionID, "credentials"))
	if err != nil {
		panic(err)
	}
	webhook, _, err := e.Cfg.Keyring.Seal([]byte(token), credcrypt.AAD(c.ID, c.ConnectionID, "webhook_token"))
	if err != nil {
		panic(err)
	}
	account := fmt.Sprintf("iso-%s", c.ConnectionID)
	e.Exec(`INSERT INTO channel_connections
		(id, tenant_id, provider, external_id, status, config, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
		VALUES ($1, $2, 'dev_fake', $3, 'active', jsonb_build_object('account', $3::text), $4, $5, $6, $7, now())`,
		c.ConnectionID, c.ID, account, creds, webhook, hash, keyID)
	e.Exec(`INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
		VALUES ($1, $2, 'dev_fake', $3, 'disconnected', now() - interval '1 day', now())`,
		c.OffConnectionID, c.ID, c.OffAccount)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.InboxID, c.ID, c.ConnectionID, fmt.Sprintf("%s inbox %s", c.Mark, c.InboxID), c.AdminID)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.OffInboxID, c.ID, c.OffConnectionID, fmt.Sprintf("%s off inbox %s", c.Mark, c.OffInboxID), c.AdminID)
	e.Exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`, c.ID, c.InboxID, c.AgentID)
	// Spec 0023: the health of the active connection, checked an hour ago. The seeded failed
	// receipt (seedChannels) is a problem the admins already heard about, so a check in the
	// suite changes data but sends no new alert.
	e.Exec(`INSERT INTO connection_health (connection_id, tenant_id, state, reasons, checked_at, evaluated_at,
			next_check_at, notified_state, alerted_problem)
		VALUES ($1, $2, 'problem', jsonb_build_array(jsonb_build_object('code', 'receipts_failing', 'since', now() - interval '1 hour')),
			now() - interval '1 hour', now() - interval '1 hour', now() + interval '5 hours', 'problem', true)`,
		c.ConnectionID, c.ID)
}

// seedEmailOAuth adds a mailbox connected with Google (spec 0044), to reconnect, with its
// reading cursor, and a sign-in attempt of the company's admin.
func seedEmailOAuth(e *testkit.Env, c *Company) {
	conn := id.New()
	c.OAuthInboxID = id.New()
	creds, keyID, err := e.Cfg.Keyring.Seal([]byte(`{"oauth_refresh_token":"iso"}`), credcrypt.AAD(c.ID, conn, "credentials"))
	if err != nil {
		panic(err)
	}
	token := "iso-webhook-" + conn.String()
	webhook, _, err := e.Cfg.Keyring.Seal([]byte(token), credcrypt.AAD(c.ID, conn, "webhook_token"))
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256([]byte(token))
	address := fmt.Sprintf("iso-%s@mail.test", conn)
	e.Exec(`INSERT INTO channel_connections
		(id, tenant_id, provider, external_id, status, config, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
		VALUES ($1, $2, 'email', $3, 'active', jsonb_build_object('address', $3::text, 'auth', 'google'), $4, $5, $6, $7, now())`,
		conn, c.ID, address, creds, webhook, sum[:], keyID)
	// Its reading cursor, not due: without it a poll that runs during the check adds one.
	e.Exec(`INSERT INTO email_mailboxes (connection_id, tenant_id, uid_validity, next_uid, next_poll_at)
		VALUES ($1, $2, 7, 3, now() + interval '1 day')`, conn, c.ID)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.OAuthInboxID, c.ID, conn, fmt.Sprintf("%s mailbox %s", c.Mark, c.OAuthInboxID), c.AdminID)
	hash := sha256.Sum256([]byte("iso-attempt-" + c.ID.String()))
	e.Exec(`INSERT INTO email_oauth_attempts (state_hash, tenant_id, user_id, provider, inbox_id, verifier, expires_at, created_at)
		VALUES ($1, $2, $3, 'google', $4, $5, now() + interval '1 hour', now())`,
		hash[:], c.ID, c.AdminID, c.OAuthInboxID, strings.Repeat("v", 43))
}
