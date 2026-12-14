package isolation

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// teamsModule registers the operations and tables of spec 0019 (teams and their members).
func teamsModule() Module {
	team := Ref(func(c Company) uuid.UUID { return c.TeamID })
	member := Ref(func(c Company) uuid.UUID { return c.AgentID })
	// A person of the company who is not in the seeded team, so adding changes something.
	notYetMember := Ref(func(c Company) uuid.UUID { return c.SecondAdmin })
	// A person who is not a member of the company is invalid_member, the same for a person
	// of B and for one that does not exist; removing someone who is not in the team is an
	// idempotent no-op that says nothing.
	invalidMember := Rejection{Status: http.StatusUnprocessableEntity, Code: "invalid_member"}

	return Module{
		Name: "teams",
		Seed: seedTeams,
		Operations: []Operation{
			{ID: "listTeams", Class: Tenant},
			{ID: "createTeam", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"name": c.Mark + " new team " + id.New().String()[:8]}
				}},
			{ID: "getTeam", Class: Tenant, PathIDs: map[string]Ref{"id": team}},
			{ID: "updateTeam", Class: Tenant, PathIDs: map[string]Ref{"id": team},
				Body: func(c Company) map[string]any { return map[string]any{"description": c.Mark + " changed"} }},
			{ID: "deleteTeam", Class: Tenant, PathIDs: map[string]Ref{"id": team}},
			{ID: "listTeamMembers", Class: Tenant, PathIDs: map[string]Ref{"id": team}},
			{ID: "addTeamMembers", Class: Tenant, PathIDs: map[string]Ref{"id": team},
				Body:       func(Company) map[string]any { return map[string]any{"user_ids": []any{}} },
				BodyIDs:    map[string]Ref{"user_ids[]": notYetMember},
				Rejections: map[string]Rejection{"user_ids[]": invalidMember}},
			{ID: "removeTeamMember", Class: Tenant, PathIDs: map[string]Ref{"id": team, "user_id": member},
				Rejections: map[string]Rejection{"user_id": {Status: http.StatusNoContent}}},
		},
	}
}

// seedTeams adds to a company a team with AgentID as its member.
func seedTeams(e *testkit.Env, c *Company) {
	c.TeamID = id.New()
	e.Exec(`INSERT INTO teams (id, tenant_id, name) VALUES ($1, $2, $3)`, c.TeamID, c.ID, fmt.Sprintf("%s team %s", c.Mark, c.TeamID))
	e.Exec(`INSERT INTO team_members (tenant_id, team_id, user_id) VALUES ($1, $2, $3)`, c.ID, c.TeamID, c.AgentID)
}
