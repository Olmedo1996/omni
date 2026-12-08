package isolation

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

func tenancyModule() Module {
	member := Ref(func(c Company) uuid.UUID { return c.AgentID })
	invitation := Ref(func(c Company) uuid.UUID { return c.InvitationID })
	body := func(m map[string]any) func(Company) map[string]any {
		return func(Company) map[string]any { return m }
	}
	// A token with the right shape that matches nothing.
	token := body(map[string]any{"token": strings.Repeat("A", 64)})

	return Module{
		Name: "tenancy",
		Seed: seedTenancy,
		Operations: []Operation{
			{ID: "getTenant", Class: Tenant},
			{ID: "updateTenant", Class: Tenant, Body: body(map[string]any{"name": "Renamed", "version": 1})},
			{ID: "listMembers", Class: Tenant},
			{ID: "updateMember", Class: Tenant, PathIDs: map[string]Ref{"user_id": member},
				Body: body(map[string]any{"role": "supervisor"})},
			{ID: "removeMember", Class: Tenant, PathIDs: map[string]Ref{"user_id": member}},
			{ID: "leaveTenant", Class: Tenant},
			{ID: "listInvitations", Class: Tenant},
			{ID: "createInvitation", Class: Tenant,
				Body: body(map[string]any{"email": "guest@example.com", "role": "agent"})},
			{ID: "resendInvitation", Class: Tenant, PathIDs: map[string]Ref{"id": invitation}},
			{ID: "revokeInvitation", Class: Tenant, PathIDs: map[string]Ref{"id": invitation}},

			{ID: "createTenant", Class: User, CompanyRef: NoCompanyRef, Body: body(map[string]any{"name": "Another company"})},
			{ID: "listMyTenants", Class: User, CompanyRef: NoCompanyRef},
			{ID: "setActiveTenant", Class: User, CompanyRef: HasCompanyRef, Attack: attackPending,
				Body: func(c Company) map[string]any { return map[string]any{"tenant_id": c.ID} }},
			{ID: "acceptInvitation", Class: User, CompanyRef: HasCompanyRef, Attack: attackPending, Body: token},

			{ID: "previewInvitation", Class: Public, CompanyRef: HasCompanyRef, Attack: attackPending, Body: token},
			{ID: "acceptInvitationNew", Class: Public, CompanyRef: HasCompanyRef, Attack: attackPending,
				Body: body(map[string]any{"token": strings.Repeat("A", 64), "display_name": "Newcomer", "password": testkit.Password})},
			{ID: "getSetupStatus", Class: Public, CompanyRef: NoCompanyRef},
			{ID: "runSetup", Class: Public, CompanyRef: NoCompanyRef, Body: body(map[string]any{
				"code": "AAAA-AAAA-AAAA", "email": "founder@example.com", "display_name": "Founder",
				"password": testkit.Password, "tenant_name": "First company"})},
		},
		Jobs: []Job{
			{Kind: "tenancy.send_invitation", Class: TenantJob,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return tenancy.SendInvitationArgs{Tenant: argsTenant, InvitationID: object.InvitationID}
				}},
		},
	}
}

// seedTenancy adds a pending invitation (memberships come with the company).
func seedTenancy(e *testkit.Env, c *Company) {
	c.InvitationID = id.New()
	e.Exec(`INSERT INTO invitations (id, tenant_id, email, role, invited_by, expires_at)
		VALUES ($1, $2, $3, 'agent', $4, now() + interval '7 days')`,
		c.InvitationID, c.ID, fmt.Sprintf("%s-invitee-%s@example.com", c.Mark, c.InvitationID), c.AdminID)
}

// attackPending stands for an attack still to be written: it fails if it ever runs.
func attackPending(t *testing.T, _ *World) { t.Fatal("attack not written yet (spec 0005, task T6)") }
