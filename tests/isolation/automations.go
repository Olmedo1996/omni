package isolation

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	ajobs "github.com/Olmedo1996/omni/internal/modules/automations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// automationsModule registers the operations, jobs and tables of spec 0031 (automation
// rules, their history and the automatic replies of inboxes).
func automationsModule() Module {
	rule := Ref(func(c Company) uuid.UUID { return c.AutomationID })
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	// A team or a person of another company in a rule is an unknown reference, the same as
	// one that does not exist.
	unknown := Rejection{Status: http.StatusUnprocessableEntity, Code: "validation_failed"}
	actionIDs := map[string]Ref{
		"actions[].team_id": Ref(func(c Company) uuid.UUID { return c.TeamID }),
		"actions[].user_id": Ref(func(c Company) uuid.UUID { return c.AgentID }),
		// spec 0034: a policy of another company is unknown too.
		"actions[].policy_id": Ref(func(c Company) uuid.UUID { return c.SLAPolicyID }),
		// spec 0063: a flow of another company is unknown too.
		"actions[].flow_id": Ref(func(c Company) uuid.UUID { return c.FlowID }),
	}
	actionRejections := map[string]Rejection{"actions[].team_id": unknown, "actions[].user_id": unknown, "actions[].policy_id": unknown,
		"actions[].flow_id": unknown}
	// The ids of an action are read only for its type: one body per attacked property.
	body := func(version bool, action string) func(Company) map[string]any {
		return func(c Company) map[string]any {
			m := map[string]any{
				"name": c.Mark + " rule " + id.New().String()[:8], "event": "message_received",
				"conditions": map[string]any{"match": "all", "conditions": []any{}},
				"actions":    []any{map[string]any{"type": action}},
			}
			if version {
				m["version"] = 1
			}
			return m
		}
	}
	fields := func(version bool) func(Company) map[string]any { return body(version, "assign") }
	fieldsFor := func(version bool) map[string]func(Company) map[string]any {
		return map[string]func(Company) map[string]any{
			"actions[].user_id":   body(version, "assign"),
			"actions[].team_id":   body(version, "set_team"),
			"actions[].policy_id": body(version, "apply_sla"),
			"actions[].flow_id":   body(version, "start_flow"),
		}
	}
	return Module{
		Name: "automations",
		Seed: seedAutomations,
		Operations: []Operation{
			{ID: "listAutomations", Class: Tenant},
			{ID: "createAutomation", Class: Tenant, Body: fields(false), BodyFor: fieldsFor(false), BodyIDs: actionIDs, Rejections: actionRejections},
			{ID: "getAutomation", Class: Tenant, PathIDs: map[string]Ref{"id": rule}},
			{ID: "updateAutomation", Class: Tenant, PathIDs: map[string]Ref{"id": rule}, Body: fields(true), BodyFor: fieldsFor(true),
				BodyIDs: actionIDs, Rejections: actionRejections},
			{ID: "deleteAutomation", Class: Tenant, PathIDs: map[string]Ref{"id": rule}},
			{ID: "setAutomationActive", Class: Tenant, PathIDs: map[string]Ref{"id": rule}, Body: func(Company) map[string]any {
				return map[string]any{"active": false}
			}},
			{ID: "cloneAutomation", Class: Tenant, PathIDs: map[string]Ref{"id": rule}, Body: func(Company) map[string]any {
				return map[string]any{"prefix": "Copia de"}
			}},
			{ID: "reorderAutomations", Class: Tenant, Body: func(Company) map[string]any { return map[string]any{} },
				BodyIDs:    map[string]Ref{"ids[]": rule},
				Rejections: map[string]Rejection{"ids[]": {Status: http.StatusUnprocessableEntity, Code: "invalid_order"}}},
			{ID: "testAutomation", Class: Tenant, Body: fields(false), BodyFor: fieldsFor(false), BodyIDs: actionIDs, Rejections: actionRejections,
				ReadOnly: "a test only reads the latest conversations"},
			{ID: "listAutomationRuns", Class: Tenant, PathIDs: map[string]Ref{"id": rule}, Plain: map[string]string{"cursor": "", "limit": "10"}},
			{ID: "getInboxAutoReplies", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "saveInboxAutoReplies", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}, Body: func(c Company) map[string]any {
				return map[string]any{"time_zone": "", "hours": []any{}, "greeting_message": c.Mark + " hola",
					"out_of_office_message": "", "version": 1}
			}},
		},
		Jobs: []Job{
			{Kind: "automations.evaluate", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return ajobs.EvaluateArgs{Tenant: argsTenant, Event: "message_received", ConversationID: object.ConversationID, EventID: id.New()}
				}},
			// Spec 0040: the AI classification of a run's step; it reads and writes only the
			// company of its metadata.
			{Kind: "automations.ai_classify", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return ajobs.ClassifyArgs{Tenant: argsTenant, RunID: id.New(), ConversationID: object.ConversationID,
						RuleID: object.AutomationID, RuleName: "rule"}
				}},
			// Global: the retention lists the companies, then works inside each one.
			{Kind: "automations.purge", Class: SystemJob},
			// Spec 0052: global; it lists the companies, then each one claims its own due waits.
			{Kind: "automations.waits", Class: SystemJob},
			// Spec 0082: global; it lists the companies, then closes the idle conversations of each.
			{Kind: "automations.auto_resolve", Class: SystemJob},
		},
	}
}

// seedAutomations adds an active rule that tags the conversation of every message, one run
// of it, business hours with a greeting for the inbox and one greeting sent.
func seedAutomations(e *testkit.Env, c *Company) {
	c.AutomationID = id.New()
	e.Exec(`INSERT INTO automation_rules (id, tenant_id, name, event, conditions, actions, position, active, created_by)
		VALUES ($1, $2, $3, 'message_received', '{"match":"all","conditions":[]}', '[{"type":"add_tags","tags":["vip"]}]', 1, true, $4)`,
		c.AutomationID, c.ID, c.Mark+" rule", c.AdminID)
	e.Exec(`INSERT INTO automation_runs (id, tenant_id, rule_id, rule_name, rule_version, rule_snapshot, event_id, event, conversation_id, depth, outcome)
		VALUES ($1, $2, $3, $4, 1, '{}', $5, 'message_received', $6, 0, 'no_match')`,
		id.New(), c.ID, c.AutomationID, c.Mark+" rule", id.New(), c.ConversationID)
	// Spec 0052: one wait armed in the conversation. Its rule is the one above (one rule
	// keeps the order operation simple); the job skips it as rule_changed.
	e.Exec(`INSERT INTO automation_waits (id, tenant_id, rule_id, conversation_id, kind, episode_seq, due_at)
		VALUES ($1, $2, $3, $4, 'no_team_reply', 1, now() + interval '1 day')`, id.New(), c.ID, c.AutomationID, c.ConversationID)
	e.Exec(`INSERT INTO inbox_auto_replies (tenant_id, inbox_id, greeting_message) VALUES ($1, $2, $3)`, c.ID, c.InboxID, c.Mark+" hola")
	e.Exec(`INSERT INTO auto_reply_sends (tenant_id, conversation_id, kind, day) VALUES ($1, $2, 'greeting', current_date)`, c.ID, c.ConversationID)
}
