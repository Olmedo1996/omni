package isolation

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/tests/testkit"
)

// reportsModule registers the operations of spec 0033 (reports). Its tables are filled by
// triggers from the conversations of the company, never by a request. A foreign agent, team
// or inbox in a filter reads as one without facts: zeros, never the other company's numbers.
func reportsModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	agent := Ref(func(c Company) uuid.UUID { return c.AgentID })
	team := Ref(func(c Company) uuid.UUID { return c.TeamID })
	zeros := Rejection{Status: http.StatusOK}
	today := time.Now().UTC().Format(time.DateOnly)
	week := time.Now().UTC().AddDate(0, 0, -6).Format(time.DateOnly)
	rng := map[string]string{"from": week, "to": today, "business_hours": "false"}
	// At most one filter at a time: each case sends only the one it checks.
	filters := map[string]Ref{"agent_id": agent, "team_id": team, "inbox_id": inbox}
	filtersZero := map[string]Rejection{"agent_id": zeros, "team_id": zeros, "inbox_id": zeros}
	return Module{
		Name: "reports",
		Seed: seedReports,
		Operations: []Operation{
			{ID: "getReportsLive", Class: Tenant,
				PathIDs: map[string]Ref{"team_id": team, "inbox_id": inbox}, Rejections: map[string]Rejection{"team_id": zeros, "inbox_id": zeros}},
			{ID: "getReportsLiveAgents", Class: Tenant,
				PathIDs: map[string]Ref{"team_id": team, "inbox_id": inbox}, Rejections: map[string]Rejection{"team_id": zeros, "inbox_id": zeros}},
			{ID: "getReportsLiveTeams", Class: Tenant,
				PathIDs: map[string]Ref{"inbox_id": inbox}, Rejections: map[string]Rejection{"inbox_id": zeros}},
			{ID: "getReportsSummary", Class: Tenant, Plain: rng, PathIDs: filters, Rejections: filtersZero},
			{ID: "getReportsSeries", Class: Tenant, Plain: merge(rng, map[string]string{"metric": "conversations_created", "group_by": "day"}),
				PathIDs: filters, Rejections: filtersZero},
			{ID: "getReportsAgents", Class: Tenant, Plain: rng},
			{ID: "getReportsTeams", Class: Tenant, Plain: rng},
			{ID: "getReportsInboxes", Class: Tenant, Plain: rng},
			{ID: "getReportsMe", Class: Tenant, Plain: rng},
			// Spec 0048: the assistant's attentions, read from the conversation events.
			{ID: "getReportsAssistant", Class: Tenant, Plain: map[string]string{"from": week, "to": today},
				PathIDs: map[string]Ref{"team_id": team, "inbox_id": inbox}, Rejections: map[string]Rejection{"team_id": zeros, "inbox_id": zeros}},
			{ID: "getReportsTone", Class: Tenant, Plain: map[string]string{"from": week, "to": today},
				PathIDs: map[string]Ref{"team_id": team, "inbox_id": inbox}, Rejections: map[string]Rejection{"team_id": zeros, "inbox_id": zeros}},
		},
		Jobs: []Job{
			// Global: it lists the companies, then rolls up inside each one (spec 0033 §6).
			{Kind: "analytics.rollup", Class: SystemJob},
		},
	}
}

// seedReports gives the company a recomputed day; its facts come from the triggers on the
// conversations and messages of the world.
func seedReports(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO report_days (tenant_id, day) VALUES ($1, current_date) ON CONFLICT DO NOTHING`, c.ID)
	e.Exec(`INSERT INTO report_daily (tenant_id, day, dimension, dimension_id, metric, count)
		VALUES ($1, current_date, 'all', '00000000-0000-0000-0000-000000000000', 'conversation_created', 1)
		ON CONFLICT DO NOTHING`, c.ID)
	// The worker's periodic rollup would otherwise take the seeded facts at any moment and
	// change the company while a test compares its rows before and after a job. Marked as
	// rolled, they leave the rollup nothing to do.
	e.Exec(`UPDATE report_events SET rolled = true WHERE tenant_id = $1`, c.ID)
}
