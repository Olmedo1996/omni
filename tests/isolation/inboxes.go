package isolation

import (
	"crypto/rand"
	"fmt"
	"net/http"

	"github.com/google/uuid"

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
		Seed: seedInboxes,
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
	hash := make([]byte, 32)
	_, _ = rand.Read(hash) // never fails since Go 1.24
	creds, keyID, err := e.Cfg.Keyring.Seal([]byte(`{"token":"iso"}`), credcrypt.AAD(c.ID, c.ConnectionID, "credentials"))
	if err != nil {
		panic(err)
	}
	webhook, _, err := e.Cfg.Keyring.Seal([]byte("iso-webhook-token"), credcrypt.AAD(c.ID, c.ConnectionID, "webhook_token"))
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
}
