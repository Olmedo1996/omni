package isolation

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	wjobs "github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// webhooksModule registers the operations, jobs and tables of spec 0043 (outgoing webhooks).
func webhooksModule() Module {
	hook := Ref(func(c Company) uuid.UUID { return c.WebhookID })
	inbox := map[string]Ref{"inbox_ids[]": Ref(func(c Company) uuid.UUID { return c.InboxID })}
	unknown := map[string]Rejection{"inbox_ids[]": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}
	input := func(c Company) map[string]any {
		return map[string]any{"name": c.Mark + " hook", "url": "https://hooks.example.com/" + c.Mark, "events": []string{domain.EventCSATReceived}}
	}
	return Module{
		Name: "webhooks",
		Seed: seedWebhooks,
		Operations: []Operation{
			{ID: "listWebhooks", Class: Tenant},
			{ID: "createWebhook", Class: Tenant, Body: input, BodyIDs: inbox, Rejections: unknown},
			{ID: "getWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": hook}},
			{ID: "updateWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": hook}, Body: func(c Company) map[string]any {
				b := input(c)
				b["version"] = 1
				return b
			}, BodyIDs: inbox, Rejections: unknown},
			{ID: "deleteWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": hook}},
			{ID: "rotateWebhookSecret", Class: Tenant, PathIDs: map[string]Ref{"id": hook}, Body: func(Company) map[string]any {
				return map[string]any{"version": 1}
			}},
			{ID: "resumeWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": hook}},
			{ID: "testWebhook", Class: Tenant, PathIDs: map[string]Ref{"id": hook}},
			{ID: "listWebhookDeliveries", Class: Tenant, PathIDs: map[string]Ref{"id": hook}, Plain: map[string]string{"cursor": "", "limit": "10"}},
			{ID: "redeliverWebhookDelivery", Class: Tenant, PathIDs: map[string]Ref{
				"id": hook, "delivery": Ref(func(c Company) uuid.UUID { return c.WebhookDeliveryID }),
			}},
		},
		Jobs: []Job{
			{Kind: "webhooks.deliver", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return wjobs.DeliverArgs{Tenant: argsTenant, DeliveryID: object.WebhookPendingID, Round: 0, Attempt: 1}
			}},
			// Global: it lists the companies, then purges inside each one.
			{Kind: "webhooks.purge", Class: SystemJob},
		},
	}
}

// seedWebhooks adds a paused webhook (it hears ratings only, which no other operation makes)
// to a local address the suite never reaches, with one delivered and one pending delivery.
func seedWebhooks(e *testkit.Env, c *Company) {
	c.WebhookID, c.WebhookDeliveryID, c.WebhookPendingID = id.New(), id.New(), id.New()
	secret, keyID, err := e.Cfg.Keyring.Seal([]byte(domain.SecretPrefix+c.Mark), credcrypt.AAD(c.ID, c.WebhookID, domain.SecretPurpose))
	if err != nil {
		panic(err)
	}
	e.Exec(`INSERT INTO webhooks (id, tenant_id, name, url, events, secret_enc, key_id, status, paused_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, 'http://127.0.0.1:9/hook', '{csat.received}', $4, $5, 'paused', now(), $6, now(), now())`,
		c.WebhookID, c.ID, c.Mark+" hook", secret, keyID, c.AdminID)
	for _, d := range []struct {
		id     uuid.UUID
		status string
	}{{c.WebhookDeliveryID, "delivered"}, {c.WebhookPendingID, "pending"}} {
		e.Exec(`INSERT INTO webhook_deliveries (id, tenant_id, webhook_id, event, body, status, created_at, updated_at)
			VALUES ($1, $2, $3, 'csat.received', $4, $5, now(), now())`,
			d.id, c.ID, c.WebhookID, `{"mark":"`+c.Mark+`"}`, d.status)
	}
}
