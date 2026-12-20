package isolation

import (
	"github.com/google/uuid"
	"github.com/riverqueue/river"

	chjobs "github.com/Olmedo1996/omni/internal/modules/channels/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// channelsModule registers the table and the job of spec 0010. The webhook route is not in
// the contract; its attacks are in internal/bootstrap (TestIngestion_SimulatorEndToEnd) and
// TestServedRoutesAreTheContract lists it as the one hand-written route.
func channelsModule() Module {
	return Module{
		Name: "channels",
		Seed: seedChannels,
		Operations: []Operation{
			{ID: "listWebhookReceipts", Class: Tenant, PathIDs: map[string]Ref{"id": Ref(func(c Company) uuid.UUID { return c.InboxID })},
				Plain: map[string]string{"status": "failed", "cursor": "", "limit": "10"}},
			{ID: "replayWebhookReceipt", Class: Tenant, PathIDs: map[string]Ref{
				"id":         Ref(func(c Company) uuid.UUID { return c.InboxID }),
				"receipt_id": Ref(func(c Company) uuid.UUID { return c.FailedReceiptID })}},
		},
		Jobs: []Job{
			{Kind: "channels.process_receipt", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return chjobs.ProcessReceiptArgs{Tenant: argsTenant, ReceiptID: object.ReceiptID}
				}},
			// Retention: global, visits each company in its own transaction.
			{Kind: "channels.purge_receipts", Class: SystemJob},
			// Spec 0035: the pull of a mailbox reads the company's connection only; the poll is
			// global and leases each company's mailboxes in its own transaction.
			{Kind: "channels.pull", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return chjobs.PullArgs{Tenant: argsTenant, Connection: object.ConnectionID}
				}},
			{Kind: "channels.poll", Class: SystemJob},
		},
	}
}

// seedChannels adds a pending receipt of a message on the company's active connection,
// and a reading cursor of it (spec 0035), not due so the poll leaves it alone.
func seedChannels(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO email_mailboxes (connection_id, tenant_id, uid_validity, next_uid, next_poll_at)
		VALUES ($1, $2, 7, 3, now() + interval '1 day')`, c.ConnectionID, c.ID)
	c.ReceiptID = id.New()
	e.Exec(`INSERT INTO webhook_receipts (id, tenant_id, connection_id, provider_event_id, kind, event)
		VALUES ($1, $2, $3, $4, 'message', $5::jsonb)`,
		c.ReceiptID, c.ID, c.ConnectionID, "iso-"+c.ReceiptID.String(),
		`{"event_id":"iso","kind":"message","contact_ref":"iso-contact","message_id":"iso-m","occurred_at":"2026-12-13T10:00:00Z"}`)
	c.FailedReceiptID = id.New()
	e.Exec(`INSERT INTO webhook_receipts (id, tenant_id, connection_id, provider_event_id, kind, event, status, outcome, processed_at)
		VALUES ($1, $2, $3, $4, 'message', $5::jsonb, 'failed', 'retries_exhausted', now())`,
		c.FailedReceiptID, c.ID, c.ConnectionID, "iso-"+c.FailedReceiptID.String(),
		`{"event_id":"iso","kind":"message","contact_ref":"iso-contact","message_id":"iso-m2","occurred_at":"2026-12-13T10:00:00Z"}`)
}
