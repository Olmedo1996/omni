package isolation

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	cjobs "github.com/Olmedo1996/omni/internal/modules/campaigns/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// campaignsModule registers the operations, jobs and tables of spec 0059 (campaigns and
// marketing consent). A foreign inbox in a draft reads as one that does not exist: 422.
func campaignsModule() Module {
	campaign := Ref(func(c Company) uuid.UUID { return c.CampaignID })
	draft := Ref(func(c Company) uuid.UUID { return c.CampaignDraftID })
	inbox := Ref(func(c Company) uuid.UUID { return c.CampaignInboxID })
	badInbox := map[string]Rejection{"inbox_id": {Status: http.StatusUnprocessableEntity, Code: "validation_failed"}}
	body := func(c Company) map[string]any {
		return map[string]any{"name": c.Mark + " campaña", "inbox_id": c.CampaignInboxID.String(), "template_name": "order_ready",
			"template_language": "es", "variables": map[string]any{"1": map[string]any{"field": "first_name"}},
			"consent_mode": "not_revoked", "rate_per_minute": 30}
	}
	return Module{
		Name: "campaigns",
		Seed: seedCampaigns,
		Operations: []Operation{
			{ID: "listCampaigns", Class: Tenant, Plain: map[string]string{"cursor": "", "limit": "10"}},
			{ID: "createCampaign", Class: Tenant, Body: body, BodyIDs: map[string]Ref{"inbox_id": inbox}, Rejections: badInbox},
			{ID: "getCampaign", Class: Tenant, PathIDs: map[string]Ref{"id": campaign}},
			{ID: "updateCampaign", Class: Tenant, PathIDs: map[string]Ref{"id": draft}, BodyIDs: map[string]Ref{"inbox_id": inbox},
				Rejections: badInbox, Body: func(c Company) map[string]any {
					b := body(c)
					b["version"] = 1
					return b
				}},
			{ID: "deleteCampaign", Class: Tenant, PathIDs: map[string]Ref{"id": draft}, Plain: map[string]string{"version": "1"}},
			{ID: "changeCampaignStatus", Class: Tenant, PathIDs: map[string]Ref{"id": draft}, Body: func(Company) map[string]any {
				return map[string]any{"action": "schedule", "version": 1, "scheduled_at": time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)}
			}},
			// Nothing is stored: a filter is only a filter of the company's own contacts.
			{ID: "previewCampaignAudience", Class: Tenant, ReadOnly: "it only counts", Body: func(Company) map[string]any {
				return map[string]any{"audience_filter": `{"conditions":[]}`, "consent_mode": "granted"}
			}},
			{ID: "getCampaignReport", Class: Tenant, PathIDs: map[string]Ref{"id": campaign}},
			{ID: "listCampaignRecipients", Class: Tenant, PathIDs: map[string]Ref{"id": campaign},
				Plain: map[string]string{"state": "sent", "cursor": "", "limit": "10"}},
			{ID: "getMarketingSettings", Class: Tenant},
			{ID: "saveMarketingSettings", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"opt_out_words": []string{"BAJA"}, "opt_out_reply": c.Mark + " listo", "opt_in_words": []string{"ALTA"},
					"opt_in_reply": "", "version": 1}
			}},
		},
		Jobs: []Job{
			{Kind: "campaigns.advance", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.AdvanceArgs{Tenant: argsTenant, Campaign: object.CampaignID}
			}},
			{Kind: "campaigns.send", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.SendArgs{Tenant: argsTenant, Campaign: object.CampaignID, Recipient: object.CampaignRecipientID}
			}},
			{Kind: "campaigns.reply", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.ReplyArgs{Tenant: argsTenant, Conversation: object.ConversationID, Message: id.New(), Consent: "revoked"}
			}},
			// Global: it lists the due campaigns, then queues each one's advance in its company.
			{Kind: "campaigns.tick", Class: SystemJob},
		},
	}
}

// seedCampaigns gives the company a WhatsApp inbox (disconnected), a completed campaign sent to its contact,
// a draft, its marketing words and a consent change of the contact.
func seedCampaigns(e *testkit.Env, c *Company) {
	conn := id.New()
	c.CampaignInboxID, c.CampaignID, c.CampaignRecipientID, c.CampaignDraftID = id.New(), id.New(), id.New(), id.New()
	// Disconnected: nothing is sent from it, and a campaign only needs its provider.
	e.Exec(`INSERT INTO channel_connections (id, tenant_id, provider, external_id, status, connected_at, disconnected_at)
		VALUES ($1, $2, 'whatsapp', $3, 'disconnected', now() - interval '1 day', now())`, conn, c.ID, "iso-wa-"+conn.String())
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.CampaignInboxID, c.ID, conn, c.Mark+" whatsapp "+c.CampaignInboxID.String(), c.AdminID)
	e.Exec(`UPDATE contacts SET marketing_consent = 'granted', marketing_consent_at = now() WHERE id = $1`, c.ContactID)
	e.Exec(`INSERT INTO contact_consent_events (id, tenant_id, contact_id, status, source, actor_id, note, created_at)
		VALUES ($1, $2, $3, 'granted', 'agent', $4, $5, now())`, id.New(), c.ID, c.ContactID, c.AdminID, c.Mark+" aceptó")
	e.Exec(`INSERT INTO tenant_marketing_settings (tenant_id, opt_out_words, opt_out_reply, opt_in_words, opt_in_reply, updated_at)
		VALUES ($1, '{BAJA}', $2, '{ALTA}', '', now())`, c.ID, c.Mark+" baja")
	e.Exec(`INSERT INTO campaigns (id, tenant_id, name, inbox_id, template_name, template_lang, consent_mode, status,
		started_at, finished_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'order_ready', 'es', 'granted', 'completed', now() - interval '1 hour', now(), $5, now(), now())`,
		c.CampaignID, c.ID, c.Mark+" campaña", c.CampaignInboxID, c.AdminID)
	e.Exec(`INSERT INTO campaign_recipients (id, tenant_id, campaign_id, contact_id, status, conversation_id, sent_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'sent', $5, now() - interval '1 hour', now(), now())`,
		c.CampaignRecipientID, c.ID, c.CampaignID, c.ContactID, c.ConversationID)
	e.Exec(`INSERT INTO campaigns (id, tenant_id, name, inbox_id, template_name, template_lang, consent_mode, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'order_ready', 'es', 'not_revoked', $5, now(), now())`,
		c.CampaignDraftID, c.ID, c.Mark+" borrador", c.CampaignInboxID, c.AdminID)
}
