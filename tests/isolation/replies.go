package isolation

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// repliesModule registers the operations, job and tables of spec 0024 (canned replies and
// macros).
func repliesModule() Module {
	reply := Ref(func(c Company) uuid.UUID { return c.ReplyID })
	macro := Ref(func(c Company) uuid.UUID { return c.MacroID })
	conversation := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	// A team or a person of another company in a macro is an invalid action, the same as
	// one that does not exist.
	invalidAction := Rejection{Status: http.StatusUnprocessableEntity, Code: "invalid_action"}
	// Both ids land in the one action of the example: every team and person a macro names
	// must be of the company, whatever the type of the action.
	macroIDs := map[string]Ref{
		"actions[].team_id": Ref(func(c Company) uuid.UUID { return c.TeamID }),
		"actions[].user_id": Ref(func(c Company) uuid.UUID { return c.AgentID }),
	}
	macroRejections := map[string]Rejection{"actions[].team_id": invalidAction, "actions[].user_id": invalidAction}
	assignMacro := func(create bool) func(Company) map[string]any {
		return func(c Company) map[string]any {
			m := map[string]any{"name": c.Mark + " macro " + id.New().String()[:8],
				"actions": []any{map[string]any{"type": "assign", "to": "user"}}}
			if create {
				m["scope"] = "shared"
			} else {
				m["version"] = 1
			}
			return m
		}
	}

	return Module{
		Name: "replies",
		Seed: seedReplies,
		Operations: []Operation{
			{ID: "listReplies", Class: Tenant, Plain: map[string]string{"q": "a", "scope": "all"}},
			{ID: "createReply", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"scope": "shared", "shortcut": "n" + id.New().String()[:8], "title": c.Mark + " reply", "body": "Hola {{contact.first_name}}"}
			}},
			{ID: "updateReply", Class: Tenant, PathIDs: map[string]Ref{"id": reply}, Body: func(c Company) map[string]any {
				return map[string]any{"version": 1, "shortcut": "changed", "title": c.Mark + " changed", "body": "Changed"}
			}},
			{ID: "deleteReply", Class: Tenant, PathIDs: map[string]Ref{"id": reply}},
			{ID: "listMacros", Class: Tenant},
			{ID: "createMacro", Class: Tenant, Body: assignMacro(true), BodyIDs: macroIDs, Rejections: macroRejections},
			{ID: "getMacro", Class: Tenant, PathIDs: map[string]Ref{"id": macro}},
			{ID: "updateMacro", Class: Tenant, PathIDs: map[string]Ref{"id": macro}, Body: assignMacro(false),
				BodyIDs: macroIDs, Rejections: macroRejections},
			{ID: "deleteMacro", Class: Tenant, PathIDs: map[string]Ref{"id": macro}},
			{ID: "previewMacro", Class: Tenant, PathIDs: map[string]Ref{"id": conversation, "macro_id": macro},
				ReadOnly: "a preview runs the macro in a transaction it always rolls back"},
			{ID: "getMySignature", Class: Tenant},
			{ID: "setMySignature", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"body": c.Mark + " firma", "default_on": "email"}
			}},
			{ID: "applyMacro", Class: Tenant, PathIDs: map[string]Ref{"id": conversation, "macro_id": macro},
				Body: func(Company) map[string]any {
					return map[string]any{"idempotency_key": id.New().String(), "macro_version": 1}
				}},
		},
		Jobs: []Job{
			{Kind: "replies.purge_applications", Class: SystemJob},
		},
	}
}

// seedReplies adds to a company a shared reply, a shared macro that tags a conversation
// and one application of it.
func seedReplies(e *testkit.Env, c *Company) {
	c.ReplyID, c.MacroID = id.New(), id.New()
	e.Exec(`INSERT INTO canned_replies (id, tenant_id, shortcut, title, body, created_by) VALUES ($1, $2, 'hola', $3, 'Hola {{contact.first_name}}', $4)`,
		c.ReplyID, c.ID, c.Mark+" reply", c.AdminID)
	e.Exec(`INSERT INTO macros (id, tenant_id, name, actions, created_by) VALUES ($1, $2, $3, '[{"type":"add_tags","tags":["vip"]}]', $4)`,
		c.MacroID, c.ID, c.Mark+" macro", c.AdminID)
	e.Exec(`INSERT INTO macro_applications (id, tenant_id, idempotency_key, macro_id, conversation_id, actor_user_id, result) VALUES ($1, $2, $3, $4, $5, $6, '{}')`,
		id.New(), c.ID, "seed-"+c.Mark, c.MacroID, c.ConversationID, c.AdminID)
	e.Exec(`INSERT INTO agent_signatures (tenant_id, user_id, body) VALUES ($1, $2, $3)`, c.ID, c.AdminID, c.Mark+" firma")
}
