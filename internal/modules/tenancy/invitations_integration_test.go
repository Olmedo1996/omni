//go:build integration

package tenancy_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type invitationBody struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
	InvitedBy struct {
		UserID      *uuid.UUID `json:"user_id"`
		DisplayName string     `json:"display_name"`
	} `json:"invited_by"`
	LastSentAt *time.Time `json:"last_sent_at"`
}

func (tm team) invite(email, role string) *invitationBody {
	tm.e.t.Helper()
	inv := decode[invitationBody](tm.e.t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"`+email+`","role":"`+role+`"}`), http.StatusCreated)
	return &inv
}

func (tm team) invitations() []invitationBody {
	tm.e.t.Helper()
	return decode[struct {
		Items []invitationBody `json:"items"`
	}](tm.e.t, tm.admin.do(http.MethodGet, "/api/v1/tenant/invitations", ""), http.StatusOK).Items
}

// pendingJobs counts the invitation jobs not finished yet for an invitation.
func (e *env) pendingJobs(invitationID uuid.UUID) int {
	return e.count(`SELECT count(*) FROM river_job WHERE kind = 'tenancy.send_invitation'
		AND args->>'invitation_id' = $1 AND state IN ('available','scheduled','retryable','pending','running')`, invitationID.String())
}

func TestInvite_CreatesAndEnqueues(t *testing.T) {
	tm := newTeam(t)
	inv := tm.invite("  Zoe@Example.com ", "supervisor")
	require.Equal(t, "zoe@example.com", inv.Email)
	require.Equal(t, "supervisor", inv.Role)
	require.Equal(t, "pending", inv.Status)
	require.Equal(t, tm.ana, *inv.InvitedBy.UserID)
	require.Equal(t, "ana", inv.InvitedBy.DisplayName)
	require.Nil(t, inv.LastSentAt, "not sent yet")
	require.WithinDuration(t, time.Now().Add(7*24*time.Hour), inv.ExpiresAt, time.Minute)

	// The job carries ids only, and the company in its metadata (same transaction).
	require.Equal(t, 1, tm.e.pendingJobs(inv.ID))
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM river_job WHERE kind = 'tenancy.send_invitation'
		AND args = jsonb_build_object('tenant_id', $1::text, 'invitation_id', $2::text) AND metadata->>'tenant_id' = $1::text`, tm.id.String(), inv.ID.String()))
	require.Zero(t, tm.e.count(`SELECT count(*) FROM invitations WHERE token_hash IS NOT NULL`))

	require.Equal(t, "invitation_pending", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"zoe@example.com","role":"agent"}`), http.StatusConflict))
	require.Equal(t, "already_member", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"EVA@example.com","role":"agent"}`), http.StatusConflict))
	require.Equal(t, "validation_failed", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"zoe","role":"agent"}`), http.StatusUnprocessableEntity))
	require.Equal(t, "validation_failed", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"x@example.com","role":"owner"}`), http.StatusUnprocessableEntity))

	// Acceptance criterion 5: only admins manage invitations.
	for _, c := range []*client{tm.agnt, tm.super} {
		require.Equal(t, "forbidden", code(t, c.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"y@example.com","role":"agent"}`), http.StatusForbidden))
		require.Equal(t, "forbidden", code(t, c.do(http.MethodGet, "/api/v1/tenant/invitations", ""), http.StatusForbidden))
		require.Equal(t, "forbidden", code(t, c.do(http.MethodPost, "/api/v1/tenant/invitations/"+inv.ID.String()+"/resend", ""), http.StatusForbidden))
		require.Equal(t, "forbidden", code(t, c.do(http.MethodDelete, "/api/v1/tenant/invitations/"+inv.ID.String(), ""), http.StatusForbidden))
	}
	require.NotContains(t, tm.e.logs.String(), "zoe", "the invited email is never logged")
	require.Contains(t, tm.e.logs.String(), `"event":"tenant.invitation_created"`)
}

func TestInvite_ExpiredIsListedResentAndReplaced(t *testing.T) {
	tm := newTeam(t)
	inv := tm.invite("zoe@example.com", "agent")
	tm.e.exec(`UPDATE invitations SET expires_at = now() - interval '1 minute' WHERE id = $1`, inv.ID)
	got := tm.invitations()
	require.Len(t, got, 1)
	require.Equal(t, "expired", got[0].Status)

	// Resend: 7 more days, and one pending job (the first one was never sent).
	require.Equal(t, http.StatusAccepted, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations/"+inv.ID.String()+"/resend", "").Code)
	got = tm.invitations()
	require.Equal(t, "pending", got[0].Status)
	require.WithinDuration(t, time.Now().Add(7*24*time.Hour), got[0].ExpiresAt, time.Minute)
	require.Equal(t, 1, tm.e.pendingJobs(inv.ID), "a pending job is reused: one email")

	// Inviting again an expired email revokes the old invitation.
	tm.e.exec(`UPDATE invitations SET expires_at = now() - interval '1 minute' WHERE id = $1`, inv.ID)
	again := tm.invite("zoe@example.com", "supervisor")
	require.NotEqual(t, inv.ID, again.ID)
	require.Equal(t, 1, tm.e.count(`SELECT count(*) FROM invitations WHERE id = $1 AND revoked_at IS NOT NULL`, inv.ID))
	require.Len(t, tm.invitations(), 1)
}

func TestInvite_RevokeAndNotPending(t *testing.T) {
	tm := newTeam(t)
	inv := tm.invite("zoe@example.com", "agent")
	path := "/api/v1/tenant/invitations/" + inv.ID.String()
	require.Equal(t, http.StatusNoContent, tm.admin.do(http.MethodDelete, path, "").Code)
	require.Equal(t, http.StatusNoContent, tm.admin.do(http.MethodDelete, path, "").Code, "idempotent")
	require.Empty(t, tm.invitations())
	require.Equal(t, "invitation_not_pending", code(t, tm.admin.do(http.MethodPost, path+"/resend", ""), http.StatusConflict))

	acc := tm.invite("acc@example.com", "agent")
	tm.e.exec(`UPDATE invitations SET accepted_at = now() WHERE id = $1`, acc.ID)
	require.Equal(t, "invitation_not_pending", code(t, tm.admin.do(http.MethodDelete, "/api/v1/tenant/invitations/"+acc.ID.String(), ""), http.StatusConflict))
	require.Equal(t, "invitation_not_pending", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations/"+acc.ID.String()+"/resend", ""), http.StatusConflict))

	missing := "/api/v1/tenant/invitations/" + uuid.NewString()
	require.Equal(t, "not_found", code(t, tm.admin.do(http.MethodDelete, missing, ""), http.StatusNotFound))
	require.Equal(t, "not_found", code(t, tm.admin.do(http.MethodPost, missing+"/resend", ""), http.StatusNotFound))
}

func TestInvite_RateLimitPerCompany(t *testing.T) {
	tm := newTeam(t)
	tm.e.withValkey()
	tm.admin = tm.e.login("ana@example.com")
	tm.admin.activate(tm.id)
	for i := range 50 {
		tm.invite(fmt.Sprintf("p%d@example.com", i), "agent")
	}
	require.Equal(t, "rate_limited", code(t, tm.admin.do(http.MethodPost, "/api/v1/tenant/invitations", `{"email":"last@example.com","role":"agent"}`), http.StatusTooManyRequests))
}
