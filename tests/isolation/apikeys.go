package isolation

import (
	"crypto/rand"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// apikeysModule registers the operations and table of spec 0043 (company API keys).
func apikeysModule() Module {
	key := Ref(func(c Company) uuid.UUID { return c.APIKeyID })
	return Module{
		Name: "apikeys",
		Seed: seedAPIKeys,
		Operations: []Operation{
			{ID: "listAPIKeys", Class: Tenant},
			{ID: "createAPIKey", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " key " + id.New().String()[:8], "read_only": true, "expires_in_days": 30}
			}},
			{ID: "revokeAPIKey", Class: Tenant, PathIDs: map[string]Ref{"id": key}},
		},
	}
}

// seedAPIKeys adds an active key of the company with its own account.
func seedAPIKeys(e *testkit.Env, c *Company) {
	c.APIKeyID = id.New()
	user := id.New()
	hash := make([]byte, 32)
	_, _ = rand.Read(hash)
	e.Exec(`INSERT INTO users (id, email, display_name) VALUES ($1, $2, $3)`,
		user, "key-"+c.APIKeyID.String()+"@api-keys.omni.invalid", c.Mark+" key")
	e.Exec(`INSERT INTO api_keys (id, tenant_id, user_id, name, secret_hash, hint, read_only, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, 'abcd', false, $6, now())`, c.APIKeyID, c.ID, user, c.Mark+" key", hash, c.AdminID)
}
