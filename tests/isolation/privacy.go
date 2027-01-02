package isolation

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	pjobs "github.com/Olmedo1996/omni/internal/modules/privacy/adapters/jobs"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// privacyModule registers the sensitive data rules of spec 0066. The rules are the company's
// own: a rule named with the company's mark must never show in another company.
func privacyModule() Module {
	return Module{
		Name: "privacy",
		Seed: seedPrivacy,
		Operations: []Operation{
			{ID: "getPrivacySettings", Class: Tenant},
			{ID: "putPrivacySettings", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"rules": []string{"card"}, "custom": []map[string]string{{"name": c.Mark + " rule", "pattern": "ISO-[0-9]{4}"}}, "version": 1}
				}},
			// Hiding by hand (spec 0066 §4.5): a message of another company is a 404, and a
			// file of another company is not one of the message.
			{ID: "redactConversationMessage", Class: Tenant, PathIDs: map[string]Ref{
				"id":         Ref(func(c Company) uuid.UUID { return c.ConversationID }),
				"message_id": Ref(func(c Company) uuid.UUID { return c.RedactMessageID })},
				BodyIDs: map[string]Ref{"attachment_ids[]": Ref(func(c Company) uuid.UUID { return c.RedactFileID })},
				Body: func(c Company) map[string]any {
					return map[string]any{"all_text": true, "attachment_ids": []string{c.RedactFileID.String()}}
				},
				Rejections: map[string]Rejection{"attachment_ids[]": {Status: http.StatusUnprocessableEntity, Code: "file_not_in_message"}}},
			// The review of the history (spec 0066 §4.6) reads and hides only in the company of
			// the session.
			{ID: "getPrivacyHistoryReview", Class: Tenant},
			{ID: "startPrivacyHistoryReview", Class: Tenant},
			// Spec 0085: the retention of the company of the session.
			{ID: "getRetention", Class: Tenant},
			{ID: "putRetention", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"conversations_days": 365, "files_days": nil, "keep_tag": c.Mark, "version": 1}
				}},
			{ID: "previewRetention", Class: Tenant, ReadOnly: "counts what a retention would delete and changes nothing",
				Body: func(c Company) map[string]any {
					return map[string]any{"conversations_days": 30, "files_days": 7, "keep_tag": c.Mark, "version": 0}
				}},
			{ID: "testPrivacyRules", Class: Tenant, ReadOnly: "tries rules on a text and stores nothing",
				Body: func(c Company) map[string]any {
					return map[string]any{"text": c.Mark + " 4509 9535 6623 3704", "rules": []string{"card"}, "custom": []map[string]string{}}
				}},
		},
		Jobs: []Job{
			// The seeded review is finished, so a run in the right company stops at once and
			// one that names another company is cancelled.
			// Spec 0085: global; it lists the companies, then each one deletes what its own
			// retention takes, in its own transaction.
			{Kind: "privacy.retention", Class: SystemJob},
			{Kind: "privacy.history_review", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return pjobs.ReviewArgs{Tenant: argsTenant, Review: object.PrivacyReviewID}
				}},
		},
	}
}

func seedPrivacy(e *testkit.Env, c *Company) {
	e.Exec(`INSERT INTO privacy_settings (tenant_id, rules, custom, updated_by) VALUES ($1, '{card}', $2::jsonb, $3)`,
		c.ID, fmt.Sprintf(`[{"id":"r1","name":%q,"pattern":"ISO-[0-9]{4}"}]`, c.Mark+" rule"), c.AdminID)
	// Spec 0085: a retention that deletes nothing yet, so putRetention changes version 1.
	e.Exec(`INSERT INTO retention_settings (tenant_id, keep_tag, updated_by) VALUES ($1, $2, $3)`, c.ID, c.Mark+"-keep", c.AdminID)
	c.PrivacyReviewID = id.New()
	e.Exec(`INSERT INTO privacy_reviews (id, tenant_id, status, stage, scanned, created_at, updated_at, finished_at)
		VALUES ($1, $2, 'done', 'done', 3, now() - interval '1 day', now() - interval '1 day', now() - interval '1 day')`, c.PrivacyReviewID, c.ID)
	// A message of the contact with a file and a text to hide by hand.
	c.RedactMessageID, c.RedactFileID = id.New(), id.New()
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, client_message_id, delivery_status)
		VALUES ($1, $2, $3, (SELECT last_seq + 1 FROM conversations WHERE id = $3), 'incoming', 'message', $4, 'contact', $5, 'none')`,
		c.RedactMessageID, c.ID, c.ConversationID, "mi pin "+c.Mark, "iso-redact-"+c.Mark)
	e.Exec(`UPDATE conversations SET last_seq = last_seq + 1 WHERE id = $1`, c.ConversationID)
	e.Exec(`INSERT INTO attachments (id, tenant_id, conversation_id, message_id, position, uploaded_by_type, kind, filename, content_type, size_bytes, status)
		VALUES ($1, $2, $3, $4, 0, 'provider', 'document', $5, 'application/pdf', 10, 'ready')`,
		c.RedactFileID, c.ID, c.ConversationID, c.RedactMessageID, c.Mark+" dni.pdf")
}
