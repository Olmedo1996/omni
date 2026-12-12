package isolation

import (
	"fmt"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// contactsModule registers the operations and tables of spec 0007. Each task that adds
// routes to the contract (T7a onward) adds its operations here; the tables are seeded now.
func contactsModule() Module {
	return Module{
		Name: "contacts",
		Seed: seedContacts,
	}
}

// seedContacts gives the company a contact with an identity on the seeded connection, a note and a history entry. The owner role
// inserts them: the tables are not writable without a company set.
func seedContacts(e *testkit.Env, c *Company) {
	c.ContactID, c.NoteID = id.New(), id.New()
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, email, phone, created_by) VALUES ($1, $2, $3, $4, $5, $6)`,
		c.ContactID, c.ID, fmt.Sprintf("%s contact", c.Mark), fmt.Sprintf("contact-%s@example.test", c.ContactID),
		"+346"+fmt.Sprintf("%08d", c.ContactID.ID()%100000000), c.AdminID)
	e.Exec(`INSERT INTO contact_notes (id, tenant_id, contact_id, author_user_id, body) VALUES ($1, $2, $3, $4, $5)`,
		c.NoteID, c.ID, c.ContactID, c.AdminID, c.Mark+" note")
	e.Exec(`INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id) VALUES ($1, $2, $3, $4, $5)`,
		id.New(), c.ID, c.ContactID, c.ConnectionID, "iso-"+c.ContactID.String())
	e.Exec(`INSERT INTO contact_events (id, tenant_id, contact_id, kind, actor_user_id) VALUES ($1, $2, $3, 'created', $4)`,
		id.New(), c.ID, c.ContactID, c.AdminID)
}
