package isolation

import (
	"github.com/google/uuid"
	"github.com/riverqueue/river"

	asgjobs "github.com/Olmedo1996/omni/internal/modules/assignments/adapters/jobs"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// assignmentsModule registers the operations, jobs and table of spec 0027 (automatic
// assignment). The availability is of the person in the active company, so it is Tenant.
func assignmentsModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	return Module{
		Name: "assignments",
		Seed: seedAssignments,
		Operations: []Operation{
			{ID: "getMyAvailability", Class: Tenant},
			{ID: "setMyAvailability", Class: Tenant,
				Body: func(Company) map[string]any { return map[string]any{"status": "busy"} }},
			{ID: "getAssignmentQueue", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
		},
		Jobs: []Job{
			{Kind: "assignments.assign_inbox", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return asgjobs.AssignInboxArgs{Tenant: argsTenant, Inbox: object.InboxID}
				}},
			// Global: it lists the companies and visits each in its own transaction.
			{Kind: "assignments.sweep", Class: SystemJob},
		},
	}
}

// seedAssignments makes the agent of the company present and online.
func seedAssignments(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO agent_availability (tenant_id, user_id, status, last_seen_at) VALUES ($1, $2, 'online', now())`, c.ID, c.AgentID)
}
