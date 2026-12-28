package isolation

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// contactsModule registers the operations and tables of spec 0007. Each task that adds
// routes to the contract (T7a onward) adds its operations here; the tables are seeded now.
func contactsModule() Module {
	contact := Ref(func(c Company) uuid.UUID { return c.ContactID })
	note := Ref(func(c Company) uuid.UUID { return c.NoteID })
	memory := Ref(func(c Company) uuid.UUID { return c.MemoryID })
	blocked := Ref(func(c Company) uuid.UUID { return c.BlockedContactID })
	deleted := Ref(func(c Company) uuid.UUID { return c.DeletedContactID })
	mergeable := Ref(func(c Company) uuid.UUID { return c.MergeableContactID })
	merge := Ref(func(c Company) uuid.UUID { return c.MergeID })
	// The seeded contact is at version 1.
	ifMatch := func(Company) map[string]string { return map[string]string{"If-Match": `"1"`} }

	return Module{
		Name: "contacts",
		Seed: seedContacts,
		Operations: []Operation{
			{ID: "listContacts", Class: Tenant, Plain: map[string]string{"q": "contact", "sort": "name", "limit": "10", "deleted": "false", "blocked": "false", "cursor": "",
				// Spec 0038: a filter only narrows the company's own list; ids in it are never looked up.
				"filter": `{"conditions":[{"field":"blocked","op":"is","values":["false"]}]}`}},
			{ID: "blockContact", Class: Tenant, PathIDs: map[string]Ref{"id": contact},
				Body: func(c Company) map[string]any { return map[string]any{"reason": c.Mark + " spam"} }},
			{ID: "unblockContact", Class: Tenant, PathIDs: map[string]Ref{"id": blocked}},
			{ID: "deleteContact", Class: Tenant, PathIDs: map[string]Ref{"id": contact}},
			{ID: "restoreContact", Class: Tenant, PathIDs: map[string]Ref{"id": deleted}},
			{ID: "eraseContact", Class: Tenant, PathIDs: map[string]Ref{"id": contact},
				Body: func(Company) map[string]any { return map[string]any{"confirm": true} }},
			{ID: "listContactNotes", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Plain: map[string]string{"cursor": ""}},
			{ID: "createContactNote", Class: Tenant, PathIDs: map[string]Ref{"id": contact},
				Body: func(c Company) map[string]any { return map[string]any{"body": c.Mark + " a new note"} }},
			{ID: "updateContactNote", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "note_id": note},
				Body: func(c Company) map[string]any { return map[string]any{"body": c.Mark + " edited"} }},
			{ID: "deleteContactNote", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "note_id": note}},
			{ID: "listContactMemories", Class: Tenant, PathIDs: map[string]Ref{"id": contact}},
			{ID: "createContactMemory", Class: Tenant, PathIDs: map[string]Ref{"id": contact},
				Body: func(c Company) map[string]any { return map[string]any{"text": c.Mark + " a new memory"} }},
			{ID: "updateContactMemory", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "memory_id": memory},
				Body: func(c Company) map[string]any { return map[string]any{"text": c.Mark + " edited", "version": 1} }},
			{ID: "deleteContactMemory", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "memory_id": memory}},
			{ID: "listContactHistory", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Plain: map[string]string{"cursor": ""}},
			{ID: "createContact", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"name": c.Mark + " new contact", "email": "new-" + id.New().String() + "@example.test"}
				}},
			{ID: "getContact", Class: Tenant, PathIDs: map[string]Ref{"id": contact}},
			{ID: "updateContact", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Headers: ifMatch,
				Body: func(c Company) map[string]any { return map[string]any{"name": c.Mark + " renamed"} }},
			{ID: "previewContactMerge", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "other": mergeable}},
			{ID: "mergeContacts", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, BodyIDs: map[string]Ref{"other_id": mergeable},
				Body: func(c Company) map[string]any {
					return map[string]any{"other_id": c.MergeableContactID, "kept_version": 1, "other_version": 1,
						"picks": map[string]any{"name": "other", "email": "kept", "phone": "kept"}}
				}},
			{ID: "listContactMerges", Class: Tenant, PathIDs: map[string]Ref{"id": contact}},
			{ID: "setContactConsent", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Body: func(c Company) map[string]any {
				return map[string]any{"status": "revoked", "note": c.Mark + " dijo que no"}
			}},
			{ID: "listContactConsentEvents", Class: Tenant, PathIDs: map[string]Ref{"id": contact}},
			{ID: "undoContactMerge", Class: Tenant, PathIDs: map[string]Ref{"id": contact, "merge_id": merge}},
		},
		Jobs: []Job{
			{Kind: "contacts.purge_merge_undo", Class: SystemJob},
		},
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
	c.MemoryID = id.New()
	e.Exec(`INSERT INTO contact_memories (id, tenant_id, contact_id, text, source) VALUES ($1, $2, $3, $4, 'ai')`,
		c.MemoryID, c.ID, c.ContactID, c.Mark+" memory")
	c.BlockedContactID, c.DeletedContactID = id.New(), id.New()
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, blocked_at, blocked_by, block_reason) VALUES ($1, $2, $3, now(), $4, 'spam')`,
		c.BlockedContactID, c.ID, c.Mark+" blocked contact", c.AdminID)
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, deleted_at, deleted_by) VALUES ($1, $2, $3, now(), $4)`,
		c.DeletedContactID, c.ID, c.Mark+" deleted contact", c.AdminID)
	e.Exec(`INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id) VALUES ($1, $2, $3, $4, $5)`,
		id.New(), c.ID, c.ContactID, c.ConnectionID, "iso-"+c.ContactID.String())
	e.Exec(`INSERT INTO contact_events (id, tenant_id, contact_id, kind, actor_user_id) VALUES ($1, $2, $3, 'created', $4)`,
		id.New(), c.ID, c.ContactID, c.AdminID)
	c.MergeableContactID, c.MergedContactID, c.MergeID = id.New(), id.New(), id.New()
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, created_by) VALUES ($1, $2, $3, $4)`,
		c.MergeableContactID, c.ID, c.Mark+" mergeable contact", c.AdminID)
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, deleted_at, deleted_by, merged_into_id, merged_at) VALUES ($1, $2, $3, now(), $4, $5, now())`,
		c.MergedContactID, c.ID, c.Mark+" merged contact", c.AdminID, c.ContactID)
	undo := fmt.Sprintf(`{"kept":{"name":%q},"merged":{"name":%q},"conversations":[],"identities":[],"notes":[],"visitors":[]}`,
		c.Mark+" contact", c.Mark+" merged contact")
	e.Exec(`INSERT INTO contact_merges (id, tenant_id, kept_id, merged_id, actor_user_id, undo) VALUES ($1, $2, $3, $4, $5, $6)`,
		c.MergeID, c.ID, c.ContactID, c.MergedContactID, c.AdminID, undo)
}
