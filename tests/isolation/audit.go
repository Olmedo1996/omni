package isolation

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// auditModule registers the operations, the table and the purge of spec 0050 (the audit log).
// A filter by another company's person or object only narrows the company's own log, so it
// finds nothing.
func auditModule() Module {
	emptyList := Rejection{Status: http.StatusOK}
	admin := Ref(func(c Company) uuid.UUID { return c.AdminID })
	filters := map[string]Ref{"actor_id": admin, "target_id": admin}
	since := time.Now().UTC().AddDate(0, 0, -7).Format(time.RFC3339)
	until := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	plain := map[string]string{"action": "member.role_changed", "target_type": "member", "from": since, "to": until}
	return Module{
		Name: "audit",
		Seed: seedAudit,
		Operations: []Operation{
			{ID: "listAuditEvents", Class: Tenant, PathIDs: filters,
				Plain:      map[string]string{"action": "member.role_changed", "target_type": "member", "from": since, "to": until, "cursor": "", "limit": "10"},
				Rejections: map[string]Rejection{"actor_id": emptyList, "target_id": emptyList}},
			{ID: "listAuditActions", Class: Tenant},
			{ID: "exportAuditEvents", Class: Tenant, PathIDs: filters, Plain: plain,
				Rejections: map[string]Rejection{"actor_id": emptyList, "target_id": emptyList}},
		},
		Jobs: []Job{
			// Global: it lists the companies, then purges inside each one.
			{Kind: "audit.purge", Class: SystemJob},
		},
	}
}

// seedAudit records a role change of the company's admin, with its mark in the labels.
func seedAudit(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO audit_events (id, tenant_id, at, actor_type, actor_id, actor_label, action, target_type, target_id, target_label, changes, ip)
		VALUES ($1, $2, now(), 'user', $3, $4, 'member.role_changed', 'member', $3, $4, '{"role":{"old":"agent","new":"admin"}}', '192.0.2.0')`,
		id.New(), c.ID, c.AdminID, c.Mark+" admin")
}
