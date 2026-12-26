package isolation

import (
	"github.com/google/uuid"
	"github.com/riverqueue/river"

	ajobs "github.com/Olmedo1996/omni/internal/modules/attributes/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// attributesModule registers the operations, job and tables of spec 0038 (custom attributes and
// saved views).
func attributesModule() Module {
	attribute := Ref(func(c Company) uuid.UUID { return c.AttributeID })
	order := Ref(func(c Company) uuid.UUID { return c.OrderAttributeID })
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	contact := Ref(func(c Company) uuid.UUID { return c.ContactID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	view := Ref(func(c Company) uuid.UUID { return c.ViewID })
	filter := map[string]any{"conditions": []any{map[string]any{"field": "priority", "op": "is", "values": []string{"high"}}}}
	return Module{
		Name: "attributes",
		Seed: seedAttributes,
		Operations: []Operation{
			{ID: "listAttributes", Class: Tenant, Plain: map[string]string{"model": "contact"}},
			// Spec 0053: required to resolve in one inbox, which must be the company's own.
			{ID: "createAttribute", Class: Tenant, BodyIDs: map[string]Ref{"resolve_inbox_ids[]": inbox}, Body: func(c Company) map[string]any {
				return map[string]any{"model": "conversation", "key": "k" + id.New().String()[24:], "name": c.Mark + " attribute",
					"type": "text", "required_to_resolve": true}
			}, Rejections: map[string]Rejection{"resolve_inbox_ids[]": {Status: 422, Code: "validation_failed"}}},
			{ID: "updateAttribute", Class: Tenant, PathIDs: map[string]Ref{"id": order}, BodyIDs: map[string]Ref{"resolve_inbox_ids[]": inbox},
				Body: func(c Company) map[string]any {
					return map[string]any{"version": 1, "name": c.Mark + " changed", "required_to_resolve": true}
				}, Rejections: map[string]Rejection{"resolve_inbox_ids[]": {Status: 422, Code: "validation_failed"}}},
			{ID: "deleteAttribute", Class: Tenant, PathIDs: map[string]Ref{"id": attribute}},
			{ID: "getAttributeUsage", Class: Tenant, PathIDs: map[string]Ref{"id": attribute}},
			{ID: "setContactAttributes", Class: Tenant, PathIDs: map[string]Ref{"id": contact}, Body: func(Company) map[string]any {
				return map[string]any{"unset": []string{"seed_plan"}}
			}},
			{ID: "setConversationAttributes", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: func(Company) map[string]any {
				return map[string]any{"unset": []string{"seed_order"}}
			}},
			{ID: "listViews", Class: Tenant, Plain: map[string]string{"type": "conversation"}},
			{ID: "createView", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"type": "conversation", "name": c.Mark + " " + id.New().String()[24:], "shared": true, "filter": filter}
			}},
			{ID: "updateView", Class: Tenant, PathIDs: map[string]Ref{"id": view}, Body: func(c Company) map[string]any {
				return map[string]any{"name": c.Mark + " renamed", "filter": filter}
			}},
			{ID: "deleteView", Class: Tenant, PathIDs: map[string]Ref{"id": view}},
		},
		Jobs: []Job{
			// The key is defined in every company, so a cleaning that runs in the right one
			// stops at once and one that names another company is cancelled.
			{Kind: "attributes.purge_values", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, _ Company) river.JobArgs {
					return ajobs.PurgeArgs{Tenant: argsTenant, Model: "contact", Key: "seed_plan"}
				}},
		},
	}
}

// seedAttributes gives the company a list attribute of contacts with a value on its contact, a
// text attribute of conversations with a value, and a shared saved view.
func seedAttributes(e *testkit.Env, c *Company) {
	c.AttributeID, c.ViewID = id.New(), id.New()
	e.Exec(`INSERT INTO attribute_definitions (id, tenant_id, model, key, name, type, options) VALUES ($1, $2, 'contact', 'seed_plan', $3, 'list', '[{"id":"pro","label":"Pro"}]')`,
		c.AttributeID, c.ID, c.Mark+" plan")
	c.OrderAttributeID = id.New()
	e.Exec(`INSERT INTO attribute_definitions (id, tenant_id, model, key, name, type) VALUES ($1, $2, 'conversation', 'seed_order', $3, 'text')`,
		c.OrderAttributeID, c.ID, c.Mark+" order")
	e.Exec(`UPDATE contacts SET custom_attributes = '{"seed_plan":"pro"}' WHERE tenant_id = $1 AND id = $2`, c.ID, c.ContactID)
	e.Exec(`UPDATE conversations SET custom_attributes = jsonb_build_object('seed_order', $3::text) WHERE tenant_id = $1 AND id = $2`, c.ID, c.ConversationID, c.Mark)
	e.Exec(`INSERT INTO saved_views (id, tenant_id, type, name, filter, created_by) VALUES ($1, $2, 'conversation', $3, '{"conditions":[]}', $4)`,
		c.ViewID, c.ID, c.Mark+" view", c.AdminID)
}
