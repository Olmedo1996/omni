package isolation

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	wjobs "github.com/Olmedo1996/omni/internal/modules/webchat/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// webchatModule registers the operations, jobs and tables of spec 0028 (web widget). The
// public widget API (/widget/v1) is outside the contract: its attacks are in the module's
// integration tests, where a visitor token of one company is used against another.
func webchatModule() Module {
	inbox := Ref(func(c Company) uuid.UUID { return c.WebchatInboxID })
	return Module{
		Name: "webchat",
		Seed: seedWebchat,
		Operations: []Operation{
			{ID: "getWebchatSettings", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "updateWebchatSettings", Class: Tenant, PathIDs: map[string]Ref{"id": inbox},
				Body: func(c Company) map[string]any {
					return map[string]any{
						"version": 1, "color": "#112233", "welcome_title": c.Mark + " changed", "welcome_tagline": "",
						"reply_time": "few_hours", "position": "left", "locale": "en", "prechat_enabled": true,
						"prechat_message": "", "prechat_name": "required", "prechat_email": "required", "prechat_phone": "off",
						"email_collect": false, "end_conversation": false, "allowed_domains": []string{"shop.example.com"},
						"hmac_required": true, "allow_attachments": false,
					}
				}},
			{ID: "getWebchatInstall", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "rotateWebchatSecret", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
		},
		Jobs: []Job{
			{Kind: "webchat.notice", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return wjobs.NoticeArgs{Tenant: argsTenant, Connection: object.WebchatConnectionID, Contact: object.ContactID}
				}},
			// Global: it deletes the expired visitors of every company, each in its own transaction.
			{Kind: "webchat.purge_visitors", Class: SystemJob},
		},
	}
}

// seedWebchat adds a web widget with its inbox and changed settings, a visitor that is
// the company's contact, and the widget's state of the company's conversation. The
// identity secret is sealed with the keyring of the suite, so reading and rotating it work.
func seedWebchat(e *testkit.Env, c *Company) {
	c.WebchatConnectionID, c.WebchatInboxID, c.VisitorID = id.New(), id.New(), id.New()
	secret, err := domain.NewSecret(rand.Reader)
	if err != nil {
		panic(err)
	}
	plain, err := json.Marshal(map[string]string{domain.CredSecret: secret})
	if err != nil {
		panic(err)
	}
	creds, keyID, err := e.Cfg.Keyring.Seal(plain, credcrypt.AAD(c.ID, c.WebchatConnectionID, "credentials"))
	if err != nil {
		panic(err)
	}
	// The webhook token is the widget's public key; its hash is random, so no session of
	// the suite resolves to it by chance.
	token := "iso-widget-" + c.WebchatConnectionID.String()
	sum := sha256.Sum256([]byte(token))
	webhook, _, err := e.Cfg.Keyring.Seal([]byte(token), credcrypt.AAD(c.ID, c.WebchatConnectionID, "webhook_token"))
	if err != nil {
		panic(err)
	}
	widgetID := strings.ReplaceAll(c.WebchatConnectionID.String(), "-", "")[:22]
	e.Exec(`INSERT INTO channel_connections
		(id, tenant_id, provider, external_id, status, config, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
		VALUES ($1, $2, 'webchat', $3, 'active', jsonb_build_object('website_url', 'https://shop.example.com', 'widget_id', $4::text),
		        $5, $6, $7, $8, now())`,
		c.WebchatConnectionID, c.ID, "wc_"+widgetID, widgetID, creds, webhook, sum[:], keyID)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.WebchatInboxID, c.ID, c.WebchatConnectionID, fmt.Sprintf("%s widget %s", c.Mark, c.WebchatInboxID), c.AdminID)
	e.Exec(`INSERT INTO webchat_widgets (tenant_id, connection_id, welcome_title, allowed_domains)
		VALUES ($1, $2, $3, '{shop.example.com}')`, c.ID, c.WebchatConnectionID, c.Mark+" welcome")
	hash := sha256.Sum256([]byte("iso-visitor-" + c.VisitorID.String()))
	e.Exec(`INSERT INTO widget_visitors (id, tenant_id, connection_id, contact_id, token_hash, origin, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'https://shop.example.com', now() + interval '180 days')`,
		c.VisitorID, c.ID, c.WebchatConnectionID, c.ContactID, hash[:])
	e.Exec(`INSERT INTO webchat_conversations (tenant_id, conversation_id, seen_seq) VALUES ($1, $2, 0)`, c.ID, c.ConversationID)
}
