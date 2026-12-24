package isolation

import (
	"crypto/sha256"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	cjobs "github.com/Olmedo1996/omni/internal/modules/csat/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// csatModule registers the operations, jobs and tables of spec 0042 (satisfaction surveys).
// A foreign inbox, team or agent in a report filter reads as one without surveys: zeros.
func csatModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	conv := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	zeros := Rejection{Status: http.StatusOK}
	today := time.Now().UTC().Format(time.DateOnly)
	week := time.Now().UTC().AddDate(0, 0, -6).Format(time.DateOnly)
	filters := map[string]Ref{
		"inbox_id": inbox, "team_id": Ref(func(c Company) uuid.UUID { return c.TeamID }),
		"agent_id": Ref(func(c Company) uuid.UUID { return c.AgentID }),
	}
	return Module{
		Name: "csat",
		Seed: seedCSAT,
		Operations: []Operation{
			{ID: "getInboxCsat", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "saveInboxCsat", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}, Body: func(c Company) map[string]any {
				return map[string]any{"enabled": true, "message": c.Mark + " encuesta", "window_days": 7, "tag_rule": "none", "tags": []string{}, "version": 1}
			}},
			{ID: "getConversationCsat", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "getReportsCsat", Class: Tenant, Plain: map[string]string{"from": week, "to": today}, PathIDs: filters,
				Rejections: map[string]Rejection{"inbox_id": zeros, "team_id": zeros, "agent_id": zeros}},
			{ID: "getMyCsat", Class: Tenant, Plain: map[string]string{"from": week, "to": today}},
			{ID: "listCsatResponses", Class: Tenant, Plain: map[string]string{"from": week, "to": today, "cursor": "", "rating": "5", "limit": "10"},
				PathIDs: filters, Rejections: map[string]Rejection{"inbox_id": zeros, "team_id": zeros, "agent_id": zeros}},
		},
		Jobs: []Job{
			{Kind: "csat.send", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.SendArgs{Tenant: argsTenant, ConversationID: object.ConversationID, EventID: id.New()}
			}},
			// Global: it lists the companies with surveys, then purges inside each one.
			{Kind: "csat.purge", Class: SystemJob},
		},
	}
}

// seedCSAT turns the survey of the inbox on and answers one survey of the open conversation.
func seedCSAT(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO inbox_csat_settings (tenant_id, inbox_id, enabled, message, updated_at) VALUES ($1, $2, true, $3, now())`,
		c.ID, c.InboxID, c.Mark+" encuesta")
	survey := id.New()
	h := sha256.Sum256([]byte(c.Mark + survey.String()))
	e.Exec(`INSERT INTO csat_surveys (id, tenant_id, conversation_id, cycle_started_at, inbox_id, assignee_id, token_hash, sent_at, expires_at)
		VALUES ($1, $2, $3, now() - interval '1 day', $4, $5, $6, now() - interval '1 hour', now() + interval '6 days')`,
		survey, c.ID, c.ConversationID, c.InboxID, c.AgentID, h[:])
	e.Exec(`INSERT INTO csat_responses (survey_id, tenant_id, rating, comment, created_at, updated_at) VALUES ($1, $2, 4, $3, now(), now())`,
		survey, c.ID, c.Mark+" comentario")
}
