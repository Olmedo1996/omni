package isolation

import (
	"crypto/rand"
	"fmt"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// inboxesModule registers the inboxes and integrations tables of spec 0008. Their
// operations are declared with the contract (task T9 of the spec).
func inboxesModule() Module {
	return Module{
		Name: "inboxes",
		Seed: seedInboxes,
	}
}

// seedInboxes adds an active connection, its inbox and one member to a company. The
// secrets are stand-in bytes: nothing opens them, the rows only have to satisfy the
// schema. The account is marked so a leak of it in a response is recognised.
func seedInboxes(e *testkit.Env, c *Company) {
	c.ConnectionID, c.InboxID = id.New(), id.New()
	hash := make([]byte, 32)
	_, _ = rand.Read(hash) // never fails since Go 1.24
	e.Exec(`INSERT INTO channel_connections
		(id, tenant_id, provider, external_id, status, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
		VALUES ($1, $2, 'simulator', $3, 'active', '\x01', '\x02', $4, 1, now())`,
		c.ConnectionID, c.ID, fmt.Sprintf("%s-account-%s", c.Mark, c.ConnectionID), hash)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.InboxID, c.ID, c.ConnectionID, fmt.Sprintf("%s inbox %s", c.Mark, c.InboxID), c.AdminID)
	e.Exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`, c.ID, c.InboxID, c.AgentID)
}
