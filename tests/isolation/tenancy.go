package isolation

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

func tenancyModule() Module {
	member := Ref(func(c Company) uuid.UUID { return c.AgentID })
	invitation := Ref(func(c Company) uuid.UUID { return c.InvitationID })
	role := Ref(func(c Company) uuid.UUID { return c.CustomRoleID })
	spare := Ref(func(c Company) uuid.UUID { return c.SpareRoleID })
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
			// The company's look (spec 0057): a column of the company's own row.
			{ID: "getTenantAppearance", Class: Tenant},
			{ID: "updateTenantAppearance", Class: Tenant,
				Body: body(map[string]any{"primary_color": "#0f8a7e", "radius": "round", "font_size": "large", "version": 1})},
			// The images live in the company's own row too; the path names a kind, not an id.
			{ID: "getTenantAppearanceImage", Class: Tenant, Plain: map[string]string{"kind": "favicon", "v": "1"}},
			{ID: "uploadTenantAppearanceImage", Class: Tenant, Plain: map[string]string{"kind": "favicon"},
				Upload: func(c Company) (string, []byte) { return c.Mark + ".png", []byte("\x89PNG\r\n\x1a\n" + c.Mark) }},
			{ID: "deleteTenantAppearanceImage", Class: Tenant, Plain: map[string]string{"kind": "favicon"}},
			{ID: "listMembers", Class: Tenant},
			{ID: "updateMember", Class: Tenant, PathIDs: map[string]Ref{"user_id": member},
				// Gives the member a custom role; one of B is invalid for A, like one that does not
				// exist (spec 0056). Changing to a fixed role sends role instead, with no id.
				Body:       body(map[string]any{}),
				BodyIDs:    map[string]Ref{"custom_role_id": role},
				Rejections: map[string]Rejection{"custom_role_id": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}},
			{ID: "removeMember", Class: Tenant, PathIDs: map[string]Ref{"user_id": member}},
			{ID: "resetMemberMFA", Class: Tenant, PathIDs: map[string]Ref{"user_id": member},
				ReadOnly: "it changes only the person's own global rows (two-step sign-in, sessions), never a company's (spec 0036)"},
			{ID: "leaveTenant", Class: Tenant},
			{ID: "listCustomRoles", Class: Tenant},
			{ID: "createCustomRole", Class: Tenant,
				Body: func(Company) map[string]any {
					return map[string]any{"name": "Rol " + id.New().String()[:8], "permissions": []any{"reports.read"}}
				}},
			{ID: "updateCustomRole", Class: Tenant, PathIDs: map[string]Ref{"role_id": role},
				Body: func(c Company) map[string]any {
					return map[string]any{"name": c.Mark + " changed", "permissions": []any{}, "version": 1}
				}},
			// move_to holds another role of the company: one of B is invalid, like one that does not exist.
			{ID: "deleteCustomRole", Class: Tenant, PathIDs: map[string]Ref{"role_id": role, "move_to": spare},
				Plain:      map[string]string{"version": "1"},
				Rejections: map[string]Rejection{"move_to": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}},
			{ID: "listInvitations", Class: Tenant},
			{ID: "createInvitation", Class: Tenant,
				Body: body(map[string]any{"email": "guest@example.com", "role": "agent"})},
			{ID: "resendInvitation", Class: Tenant, PathIDs: map[string]Ref{"id": invitation}},
			{ID: "revokeInvitation", Class: Tenant, PathIDs: map[string]Ref{"id": invitation}},

			{ID: "createTenant", Class: User, CompanyRef: NoCompanyRef, Body: body(map[string]any{"name": "Another company"})},
			{ID: "listMyTenants", Class: User, CompanyRef: NoCompanyRef},
			{ID: "setActiveTenant", Class: User, CompanyRef: HasCompanyRef, Attack: attackSetActiveTenant,
				Body: func(c Company) map[string]any { return map[string]any{"tenant_id": c.ID} }},
			{ID: "acceptInvitation", Class: User, CompanyRef: HasCompanyRef, Attack: attackAcceptInvitation, Body: token},

			{ID: "previewInvitation", Class: Public, CompanyRef: HasCompanyRef, Attack: attackPreviewInvitation, Body: token},
			{ID: "acceptInvitationNew", Class: Public, CompanyRef: HasCompanyRef, Attack: attackAcceptInvitationNew,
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
			// Spec 0023: the email to an administrator about an inbox's health.
			{Kind: "tenancy.send_health_alert", Class: TenantJob,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return tenancy.SendHealthAlertArgs{Tenant: argsTenant, UserID: object.AdminID, InboxID: object.InboxID,
						InboxName: "Ventas", Alert: "problem", Reasons: []string{"credentials_invalid"}}
				}},
		},
	}
}

// seedTenancy adds a pending invitation and two custom roles nobody has (memberships come
// with the company).
func seedTenancy(e *testkit.Env, c *Company) {
	c.CustomRoleID, c.SpareRoleID = id.New(), id.New()
	e.Exec(`INSERT INTO custom_roles (id, tenant_id, name, description, permissions) VALUES
		($1, $3, $4, $5, '{reports.read}'), ($2, $3, $6, '', '{}')`,
		c.CustomRoleID, c.SpareRoleID, c.ID, c.Mark+" role", c.Mark+" sees the reports", c.Mark+" spare role")
	c.InvitationID = id.New()
	c.InvitationEmail = fmt.Sprintf("%s-invitee-%s@example.com", c.Mark, c.InvitationID)
	e.Exec(`INSERT INTO invitations (id, tenant_id, email, role, invited_by, expires_at)
		VALUES ($1, $2, $3, 'agent', $4, now() + interval '7 days')`,
		c.InvitationID, c.ID, c.InvitationEmail, c.AdminID)
	// A favicon of the company's look (spec 0057), so that reading it answers.
	e.Exec(`UPDATE tenants SET favicon = $2, favicon_type = 'image/png' WHERE id = $1`, c.ID, []byte("\x89PNG\r\n\x1a\n"+c.Mark))
}

// A company id of B is answered like an id that does not exist, and the session stays in
// its company.
func attackSetActiveTenant(t *testing.T, w *World) {
	a := w.NewA()
	admin := w.Admin(a)
	choose := func(tenant uuid.UUID) *httptest.ResponseRecorder {
		return admin.Do(http.MethodPost, "/api/v1/me/active-tenant", fmt.Sprintf(`{"tenant_id":%q}`, tenant))
	}
	before := w.Snapshot(w.B)

	foreign, missing := choose(w.B.ID), choose(id.New())
	require.Equal(t, "not_found", testkit.Code(t, foreign, http.StatusNotFound))
	require.Equal(t, "not_found", testkit.Code(t, missing, http.StatusNotFound))
	require.Equal(t, testkit.ProblemDetail(t, missing), testkit.ProblemDetail(t, foreign))
	require.Empty(t, Leaks(foreign, w.B))
	active := testkit.Decode[struct {
		ID uuid.UUID `json:"id"`
	}](t, admin.Do(http.MethodGet, "/api/v1/tenant", ""), http.StatusOK)
	require.Equal(t, a.ID, active.ID, "A stays active")
	require.Equal(t, before, w.Snapshot(w.B))

	require.Equal(t, http.StatusOK, choose(a.ID).Code, "control: its own company can be chosen")
}

// linkToken gives an invitation the link token that names company tenant, as the worker
// does (without email): base64url(tenant + secret), stored as its SHA-256. With another
// company than the invitation's it is a forgery whose hash does match a row, so only
// isolation can reject it: changing the prefix of an existing token would fail anyway,
// because the hash covers the whole token.
func (w *World) linkToken(tenant, invitationID uuid.UUID) string {
	secret := make([]byte, 32)
	_, err := rand.Read(secret)
	require.NoError(w.Env.T, err)
	token := base64.RawURLEncoding.EncodeToString(append(tenant[:], secret...))
	hash := sha256.Sum256([]byte(token))
	w.Env.Exec(`UPDATE invitations SET token_hash = $1, last_sent_at = now() WHERE id = $2`, hash[:], invitationID)
	return token
}

func tokenJSON(token string) string { return fmt.Sprintf(`{"token":%q}`, token) }

func acceptNewJSON(token string) string {
	return fmt.Sprintf(`{"token":%q,"display_name":"Newcomer","password":%q}`, token, testkit.Password)
}

// rejectsForgery sends, with a token that names A and matches the invitation of B, the
// request of one operation: invalid_token, nothing of B shown or changed.
func (w *World) rejectsForgery(c *testkit.Client, path string, body func(token string) string) {
	t := w.Env.T
	t.Helper()
	forged := w.linkToken(w.A.ID, w.B.InvitationID)
	before := w.Snapshot(w.B)
	rec := c.Do(http.MethodPost, path, body(forged))
	require.Equal(t, "invalid_token", testkit.Code(t, rec, http.StatusBadRequest))
	require.Empty(t, Leaks(rec, w.B))
	require.Equal(t, before, w.Snapshot(w.B))
}

func attackPreviewInvitation(t *testing.T, w *World) {
	const path = "/api/v1/invitations/preview"
	w.rejectsForgery(w.Env.Anon(), path, tokenJSON)

	// Control: the real token of B shows B (it is the link of its email).
	rec := w.Env.Anon().Do(http.MethodPost, path, tokenJSON(w.linkToken(w.B.ID, w.B.InvitationID)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotEmpty(t, Leaks(rec, w.B))
}

func attackAcceptInvitation(t *testing.T, w *World) {
	const path = "/api/v1/invitations/accept"
	admin := w.Admin(w.A)
	w.rejectsForgery(admin, path, tokenJSON)

	// The real token of B in the hands of a person of A: it is for another email.
	token := w.linkToken(w.B.ID, w.B.InvitationID)
	before := w.Snapshot(w.B)
	rec := admin.Do(http.MethodPost, path, tokenJSON(token))
	require.Equal(t, "invitation_email_mismatch", testkit.Code(t, rec, http.StatusForbidden))
	require.Empty(t, Leaks(rec, w.B))
	require.Equal(t, before, w.Snapshot(w.B))

	// Control: the invited person accepts (a disposable company: it consumes the token).
	c := w.NewA()
	w.Env.User(c.InvitationEmail)
	rec = w.Env.Login(c.InvitationEmail).Do(http.MethodPost, path, tokenJSON(w.linkToken(c.ID, c.InvitationID)))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func attackAcceptInvitationNew(t *testing.T, w *World) {
	const path = "/api/v1/invitations/accept-new"
	w.rejectsForgery(w.Env.Anon(), path, acceptNewJSON)

	// Control on a disposable company: it consumes the invitation.
	c := w.NewA()
	rec := w.Env.Anon().Do(http.MethodPost, path, acceptNewJSON(w.linkToken(c.ID, c.InvitationID)))
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
}
