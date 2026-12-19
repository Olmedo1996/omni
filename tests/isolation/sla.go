package isolation

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// slaModule registers the operations, job and tables of spec 0034 (SLA). A foreign policy,
// inbox, team or agent in a report filter reads as one without misses: zeros.
func slaModule() Module {
	policy := Ref(func(c Company) uuid.UUID { return c.SLAPolicyID })
	conv := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	zeros := Rejection{Status: http.StatusOK}
	today := time.Now().UTC().Format(time.DateOnly)
	week := time.Now().UTC().AddDate(0, 0, -6).Format(time.DateOnly)
	rng := map[string]string{"from": week, "to": today}
	input := func(version bool) func(Company) map[string]any {
		return func(c Company) map[string]any {
			m := map[string]any{"name": c.Mark + " sla " + id.New().String()[:8], "first_response_seconds": 900, "business_hours": false}
			if version {
				m["version"] = 1
			}
			return m
		}
	}
	return Module{
		Name: "sla",
		Seed: seedSLA,
		Operations: []Operation{
			{ID: "listSLAPolicies", Class: Tenant, Plain: map[string]string{"archived": "true"}},
			{ID: "createSLAPolicy", Class: Tenant, Body: input(false)},
			{ID: "updateSLAPolicy", Class: Tenant, PathIDs: map[string]Ref{"id": policy}, Body: input(true)},
			{ID: "archiveSLAPolicy", Class: Tenant, PathIDs: map[string]Ref{"id": policy}},
			{ID: "restoreSLAPolicy", Class: Tenant, PathIDs: map[string]Ref{"id": policy}},
			{ID: "applyConversationSLA", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body: func(Company) map[string]any { return map[string]any{} }, BodyIDs: map[string]Ref{"policy_id": policy}},
			{ID: "removeConversationSLA", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "getReportsSLA", Class: Tenant, Plain: rng,
				PathIDs: map[string]Ref{
					"policy_id": policy, "inbox_id": Ref(func(c Company) uuid.UUID { return c.InboxID }),
					"team_id": Ref(func(c Company) uuid.UUID { return c.TeamID }), "agent_id": Ref(func(c Company) uuid.UUID { return c.AgentID }),
				},
				Rejections: map[string]Rejection{"policy_id": zeros, "inbox_id": zeros, "team_id": zeros, "agent_id": zeros}},
		},
		Jobs: []Job{
			// Global: it lists the companies, then checks inside each one (spec 0034 §6).
			{Kind: "sla.check", Class: SystemJob},
		},
	}
}

// seedSLA applies a policy to the open conversation with a wait, a pause and a missed first
// response. The cycle is evaluated and not due, so the periodic check leaves it as it is
// while a test compares the company before and after a job.
func seedSLA(e *testkit.Env, c *Company) {
	c.SLAPolicyID, c.ConversationSLAID = id.New(), id.New()
	e.Exec(`INSERT INTO sla_policies (id, tenant_id, name, first_response_seconds, resolution_seconds, created_by)
		VALUES ($1, $2, $3, 900, 86400, $4)`, c.SLAPolicyID, c.ID, c.Mark+" sla", c.AdminID)
	e.Exec(`INSERT INTO conversation_slas (id, tenant_id, conversation_id, policy_id, policy_name, first_response_seconds,
			resolution_seconds, business_hours, inbox_id, started_at, applied_by_type, applied_by_id, first_response_due_at,
			first_response_status, resolution_due_at, resolution_status, dirty, next_check_at, evaluated_at)
		SELECT $1, $2, id, $3, $4, 900, 86400, false, inbox_id, now() - interval '1 hour', 'user', $5,
			now() - interval '45 minutes', 'missed', now() + interval '23 hours', 'running', false,
			now() + interval '23 hours', now()
		FROM conversations WHERE tenant_id = $2 AND id = $6`,
		c.ConversationSLAID, c.ID, c.SLAPolicyID, c.Mark+" sla", c.AdminID, c.ConversationID)
	e.Exec(`INSERT INTO sla_waits (tenant_id, conversation_sla_id, started_at, ended_at)
		VALUES ($1, $2, now() - interval '50 minutes', now() - interval '40 minutes')`, c.ID, c.ConversationSLAID)
	e.Exec(`INSERT INTO sla_pauses (tenant_id, conversation_sla_id, started_at, ended_at)
		VALUES ($1, $2, now() - interval '30 minutes', now() - interval '20 minutes')`, c.ID, c.ConversationSLAID)
	e.Exec(`INSERT INTO sla_misses (tenant_id, conversation_sla_id, kind, wait_started_at, conversation_id, policy_id, inbox_id,
			due_at, missed_at)
		SELECT $1, $2, 'first_response', '1970-01-01', $3, $4, inbox_id, now() - interval '45 minutes', now() - interval '45 minutes'
		FROM conversations WHERE tenant_id = $1 AND id = $3`, c.ID, c.ConversationSLAID, c.ConversationID, c.SLAPolicyID)
}
