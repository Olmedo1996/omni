//go:build integration

package bootstrap_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/audit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
	"github.com/Olmedo1996/omni/tests/testkit"
)

type auditChange struct {
	Old     any  `json:"old"`
	New     any  `json:"new"`
	Changed bool `json:"changed"`
}

type auditEntry struct {
	ID          string                 `json:"id"`
	ActorType   string                 `json:"actor_type"`
	ActorID     *string                `json:"actor_id"`
	ActorLabel  string                 `json:"actor_label"`
	Action      string                 `json:"action"`
	TargetType  string                 `json:"target_type"`
	TargetID    *string                `json:"target_id"`
	TargetLabel string                 `json:"target_label"`
	Changes     map[string]auditChange `json:"changes"`
	IP          *string                `json:"ip"`
	RequestID   string                 `json:"request_id"`
}

type auditPage struct {
	Items      []auditEntry `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

// Spec 0050 §12: a change writes its entry, with actor, target, changes, time and address, in
// its own transaction; only admins read the log; the database keeps it append-only and the
// retention purge is the only delete.
func TestAuditLog_RecordsReadsAndKeeps(t *testing.T) {
	e := testkit.New(t)
	tenant := e.Company("Acme", nil)
	admin := e.Login(mustUser(e, "bruno@example.com", tenant, "admin"))
	ana := e.Login(mustUser(e, "ana@example.com", tenant, "agent"))
	admin.Activate(tenant)
	ana.Activate(tenant)

	list := func(query string) auditPage {
		t.Helper()
		return testkit.Decode[auditPage](t, admin.Do(http.MethodGet, "/api/v1/audit-log"+query, ""), http.StatusOK)
	}
	require.Empty(t, list("").Items)

	// An agent never reads it.
	assert.Equal(t, http.StatusForbidden, ana.Do(http.MethodGet, "/api/v1/audit-log", "").Code)
	assert.Equal(t, http.StatusForbidden, ana.Do(http.MethodGet, "/api/v1/audit-log/export", "").Code)

	// Changing a role writes one entry.
	rec := admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+ana.UserID.String(), `{"role":"supervisor"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	page := list("")
	require.Len(t, page.Items, 1)
	got := page.Items[0]
	assert.Equal(t, "member.role_changed", got.Action)
	assert.Equal(t, "user", got.ActorType)
	assert.Equal(t, admin.UserID.String(), *got.ActorID)
	assert.Equal(t, "bruno", got.ActorLabel)
	assert.Equal(t, "member", got.TargetType)
	assert.Equal(t, ana.UserID.String(), *got.TargetID)
	assert.Equal(t, "ana", got.TargetLabel)
	assert.Equal(t, auditChange{Old: "agent", New: "supervisor"}, got.Changes["role"])
	require.NotNil(t, got.IP)
	assert.Equal(t, "192.0.2.0", *got.IP, "httptest's address, masked to /24")
	assert.NotEmpty(t, got.RequestID)

	// A supervisor does not read it either.
	assert.Equal(t, http.StatusForbidden, ana.Do(http.MethodGet, "/api/v1/audit-log", "").Code)

	// A change that fails writes nothing: the last admin cannot step down.
	assert.Equal(t, http.StatusConflict, admin.Do(http.MethodPatch, "/api/v1/tenant/members/"+admin.UserID.String(), `{"role":"agent"}`).Code)
	require.Len(t, list("").Items, 1)

	// An API key: created and revoked, the secret never in the log.
	key := testkit.Decode[createdKey](t, admin.Do(http.MethodPost, "/api/v1/api-keys", `{"name":"Mi CRM","read_only":true,"expires_in_days":0}`), http.StatusCreated)
	require.Equal(t, http.StatusNoContent, admin.Do(http.MethodDelete, "/api/v1/api-keys/"+key.Key.ID, "").Code)
	page = list("")
	require.Len(t, page.Items, 3)
	assert.Equal(t, []string{"apikey.revoked", "apikey.created", "member.role_changed"},
		[]string{page.Items[0].Action, page.Items[1].Action, page.Items[2].Action}, "newest first")
	assert.Equal(t, "Mi CRM", page.Items[1].TargetLabel)
	assert.Equal(t, true, page.Items[1].Changes["read_only"].New)
	all := admin.Do(http.MethodGet, "/api/v1/audit-log", "").Body.String()
	assert.NotContains(t, all, key.Secret)

	// Filters and pages.
	byAction := list("?action=member.role_changed")
	require.Len(t, byAction.Items, 1)
	byTarget := list("?target_type=member&target_id=" + ana.UserID.String())
	require.Len(t, byTarget.Items, 1)
	first := list("?limit=2")
	require.Len(t, first.Items, 2)
	require.NotNil(t, first.NextCursor)
	rest := list("?limit=2&cursor=" + *first.NextCursor)
	require.Len(t, rest.Items, 1)
	assert.Equal(t, "member.role_changed", rest.Items[0].Action)
	assert.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodGet, "/api/v1/audit-log?action=member.flew", ""), http.StatusUnprocessableEntity))
	assert.Equal(t, "validation_failed", testkit.Code(t, admin.Do(http.MethodGet, "/api/v1/audit-log?cursor=nope", ""), http.StatusUnprocessableEntity))

	actions := testkit.Decode[struct {
		Items []struct {
			Action string `json:"action"`
		} `json:"items"`
	}](t, admin.Do(http.MethodGet, "/api/v1/audit-log/actions", ""), http.StatusOK)
	assert.NotEmpty(t, actions.Items)

	// The export is CSV of the same entries.
	csv := admin.Do(http.MethodGet, "/api/v1/audit-log/export?action=member.role_changed", "")
	require.Equal(t, http.StatusOK, csv.Code, csv.Body.String())
	assert.True(t, strings.HasPrefix(csv.Header().Get("Content-Type"), "text/csv"))
	lines := strings.Split(strings.TrimSpace(csv.Body.String()), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[1], "role: agent → supervisor")

	// The database refuses to change or delete an entry, even for the owner.
	ctx := context.Background()
	_, err := e.DB.Pool.Exec(ctx, `UPDATE audit_events SET action = 'member.removed'`)
	require.ErrorContains(t, err, "append-only")
	_, err = e.DB.Pool.Exec(ctx, `DELETE FROM audit_events`)
	require.ErrorContains(t, err, "append-only")
	_, err = e.DB.Pool.Exec(ctx, `TRUNCATE audit_events`)
	require.ErrorContains(t, err, "append-only")
	appErr := tx.NewRunner(e.DB.AppPool, testkit.Discard).WithTenant(ptenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
		q, err := tx.From(ctx)
		if err != nil {
			return err
		}
		_, err = q.Exec(ctx, `DELETE FROM audit_events`)
		return err
	})
	require.ErrorContains(t, appErr, "append-only")
	require.Len(t, list("").Items, 3)

	// The retention purge deletes only what is older than the retention.
	old := uuid.Must(uuid.NewV7())
	e.Exec(`INSERT INTO audit_events (id, tenant_id, at, actor_type, actor_label, action, target_type, target_label)
		VALUES ($1, $2, now() - interval '400 days', 'system', 'Omni', 'company.settings_changed', 'company', 'Acme')`, old, tenant)
	mod := audit.New(audit.Deps{Pool: e.DB.AppPool, Logger: testkit.Discard, RetentionDays: 365})
	n, err := mod.Purge(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.Equal(t, 0, e.Count(`SELECT count(*) FROM audit_events WHERE id = $1`, old))
	assert.Equal(t, 3, e.Count(`SELECT count(*) FROM audit_events WHERE tenant_id = $1`, tenant))
	n, err = mod.Purge(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)
}
