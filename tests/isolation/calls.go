package isolation

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	cjobs "github.com/Olmedo1996/omni/internal/modules/calls/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// callToken is the access token of every seeded calls connection; the fake Meta takes it.
var callToken = "EAAiso" + strings.Repeat("7", 26)

var (
	callMetaOnce sync.Once
	callMetaURL  string
	callMeta     = whatsapptest.New([]string{callToken})
)

// configureCalls points WhatsApp at a fake Meta that takes the seeded token, so answering,
// rejecting and hanging up a call reach a provider (spec 0069).
func configureCalls(c *config.Config) {
	callMetaOnce.Do(func() { callMetaURL = httptest.NewServer(callMeta).URL })
	c.WhatsApp = config.WhatsApp{Enabled: true, GraphBaseURL: callMetaURL}
}

const isoOffer = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\n"

// callsModule registers the operations, jobs and tables of spec 0069. A foreign id in
// a filter of the list reads as an empty list.
func callsModule() Module {
	call := Ref(func(c Company) uuid.UUID { return c.CallID })
	ringing := Ref(func(c Company) uuid.UUID { return c.RingingCallID })
	live := Ref(func(c Company) uuid.UUID { return c.LiveCallID })
	inbox := Ref(func(c Company) uuid.UUID { return c.CallInboxID })
	conversation := Ref(func(c Company) uuid.UUID { return c.CallConversationID })
	recorded := Ref(func(c Company) uuid.UUID { return c.RecordedCallID })
	empty := Rejection{Status: http.StatusOK}
	settings := func(Company) map[string]any {
		return map[string]any{"enabled": true, "missed_message": "Te llamamos enseguida", "use_inbox_hours": false,
			"callback_permission": false, "permission_text": "", "record": false, "transcribe": false, "version": 1}
	}
	return Module{
		Name: "calls",
		Seed: seedCalls,
		Operations: []Operation{
			{ID: "listCalls", Class: Tenant,
				PathIDs: map[string]Ref{
					"inbox_id":        inbox,
					"agent_id":        Ref(func(c Company) uuid.UUID { return c.AdminID }),
					"conversation_id": Ref(func(c Company) uuid.UUID { return c.ConversationID }),
				},
				Plain:      map[string]string{"direction": "inbound", "status": "", "cursor": "", "limit": "10"},
				Rejections: map[string]Rejection{"inbox_id": empty, "agent_id": empty, "conversation_id": empty}},
			{ID: "listLiveCalls", Class: Tenant},
			{ID: "getCall", Class: Tenant, PathIDs: map[string]Ref{"id": call}},
			{ID: "acceptCall", Class: Tenant, PathIDs: map[string]Ref{"id": ringing}, Body: func(Company) map[string]any {
				return map[string]any{"sdp_answer": isoOffer}
			}},
			{ID: "rejectCall", Class: Tenant, PathIDs: map[string]Ref{"id": ringing}},
			{ID: "endCall", Class: Tenant, PathIDs: map[string]Ref{"id": live}},
			{ID: "getInboxCallSettings", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}},
			{ID: "putInboxCallSettings", Class: Tenant, PathIDs: map[string]Ref{"id": inbox}, Body: settings},
			{ID: "startCall", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}, Body: func(Company) map[string]any {
				return map[string]any{"sdp_offer": isoOffer}
			}},
			{ID: "getCallPermission", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "requestCallPermission", Class: Tenant, PathIDs: map[string]Ref{"id": conversation}},
			{ID: "saveCallRecordingPart", Class: Tenant, PathIDs: map[string]Ref{"id": recorded},
				Plain: map[string]string{"n": "1", "type": "audio/webm"},
				Raw:   func(c Company) []byte { return []byte("\x1a\x45\xdf\xa3 " + c.Mark) }},
			{ID: "finishCallRecording", Class: Tenant, PathIDs: map[string]Ref{"id": recorded}},
			{ID: "getCallAvailability", Class: Tenant},
			{ID: "putCallAvailability", Class: Tenant, Body: func(Company) map[string]any {
				return map[string]any{"accepts_calls": false}
			}},
		},
		Jobs: []Job{
			{Kind: "calls.provider_action", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.ProviderActionArgs{Tenant: argsTenant, Call: object.LiveCallID, Action: "terminate"}
			}},
			{Kind: "calls.missed_message", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.MissedMessageArgs{Tenant: argsTenant, Call: object.CallID}
			}},
			{Kind: "calls.recording", Class: TenantJob, NoEmail: true, Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
				return cjobs.RecordingArgs{Tenant: argsTenant, Call: object.RecordedCallID}
			}},
			// Global: it lists the companies, then ends each one's stale calls in its company.
			{Kind: "calls.sweep", Class: SystemJob},
		},
	}
}

// seedCalls gives the company a WhatsApp inbox that takes calls, the admin taking calls, an
// answered call, one ringing for the admin and one in progress with the second admin.
func seedCalls(e *testkit.Env, c *Company) {
	c.CallConnectionID, c.CallInboxID = id.New(), id.New()
	c.CallID, c.RingingCallID, c.LiveCallID = id.New(), id.New(), id.New()
	seal := func(what string, v []byte) ([]byte, int16) {
		blob, kid, err := e.Cfg.Keyring.Seal(v, credcrypt.AAD(c.ID, c.CallConnectionID, what))
		if err != nil {
			panic(err)
		}
		return blob, kid
	}
	creds, kid := seal("credentials", []byte(`{"access_token":"`+callToken+`","app_secret":"isoappsecret00000000"}`))
	token := "iso-call-webhook-" + c.CallConnectionID.String()
	hook, _ := seal("webhook_token", []byte(token))
	sum := sha256.Sum256([]byte(token))
	phone := "3" + strings.ReplaceAll(c.CallConnectionID.String(), "-", "")[:14]
	e.Exec(`INSERT INTO channel_connections
		(id, tenant_id, provider, external_id, status, config, credentials_enc, webhook_token_enc, webhook_token_hash, key_id, connected_at)
		VALUES ($1, $2, 'whatsapp', $3, 'active', jsonb_build_object('phone_number_id', $3::text, 'business_account_id', '1'), $4, $5, $6, $7, now())`,
		c.CallConnectionID, c.ID, phone, creds, hook, sum[:], kid)
	e.Exec(`INSERT INTO inboxes (id, tenant_id, connection_id, name, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.CallInboxID, c.ID, c.CallConnectionID, c.Mark+" llamadas "+c.CallInboxID.String(), c.AdminID)
	e.Exec(`INSERT INTO inbox_call_settings (tenant_id, inbox_id, enabled, missed_message, updated_by) VALUES ($1, $2, true, $3, $4)`,
		c.ID, c.CallInboxID, c.Mark+" no pudimos atender", c.AdminID)
	callMeta.AddNumber(whatsapptest.Number{PhoneNumberID: phone, BusinessAccountID: "1", DisplayPhoneNumber: phone})
	// The customer the agents call: their WhatsApp number in the inbox, permission at the
	// fake Meta, and a request omni sent two days ago.
	c.CallContactID, c.CallConversationID = id.New(), id.New()
	waID := "59" + strings.ReplaceAll(c.CallContactID.String(), "-", "")[:11]
	e.Exec(`INSERT INTO contacts (id, tenant_id, name, created_by) VALUES ($1, $2, $3, $4)`, c.CallContactID, c.ID, c.Mark+" calls back", c.AdminID)
	e.Exec(`INSERT INTO contact_identities (id, tenant_id, contact_id, connection_id, external_id) VALUES ($1, $2, $3, $4, $5)`,
		id.New(), c.ID, c.CallContactID, c.CallConnectionID, waID)
	e.Exec(`INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status) VALUES ($1, $2, 69, $3, $4, 'open')`,
		c.CallConversationID, c.ID, c.CallInboxID, c.CallContactID)
	e.Exec(`INSERT INTO contact_call_permissions (tenant_id, inbox_id, contact_id, status, requested_at, requested_by)
		VALUES ($1, $2, $3, 'requested', now() - interval '2 days', $4)`, c.ID, c.CallInboxID, c.CallContactID, c.AdminID)
	callMeta.SetCallPermission(waID, whatsapptest.Permission{Status: "permanent"})
	e.Exec(`INSERT INTO agent_call_settings (tenant_id, user_id, accepts_calls) VALUES ($1, $2, true)`, c.ID, c.AdminID)
	e.Exec(`INSERT INTO calls (tenant_id, id, inbox_id, conversation_id, provider, provider_call_id, direction, status, accepted_by,
		ringing_at, answered_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, 'whatsapp', $5, 'inbound', 'completed', $6,
		now() - interval '1 hour', now() - interval '59 minutes', now() - interval '55 minutes', 240)`,
		c.ID, c.CallID, c.CallInboxID, c.ConversationID, c.Mark+"-call-1", c.AdminID)
	e.Exec(`INSERT INTO calls (tenant_id, id, inbox_id, conversation_id, provider, provider_call_id, direction, status, ringing_at, sdp_offer)
		VALUES ($1, $2, $3, $4, 'whatsapp', $5, 'inbound', 'ringing', now() + interval '1 day', $6)`,
		c.ID, c.RingingCallID, c.CallInboxID, c.ConversationID, c.Mark+"-call-2", isoOffer)
	e.Exec(`INSERT INTO call_rings (tenant_id, call_id, user_id, rang_at) VALUES ($1, $2, $3, now())`, c.ID, c.RingingCallID, c.AdminID)
	e.Exec(`INSERT INTO calls (tenant_id, id, inbox_id, conversation_id, provider, provider_call_id, direction, status, accepted_by,
		ringing_at, answered_at) VALUES ($1, $2, $3, $4, 'whatsapp', $5, 'inbound', 'in_progress', $6, now() - interval '2 minutes', now() - interval '1 minute')`,
		c.ID, c.LiveCallID, c.CallInboxID, c.ConversationID, c.Mark+"-call-3", c.SecondAdmin)
	// A recorded call the admin answered, which ends tomorrow, with its first part: the
	// sweep leaves its recording open.
	c.RecordedCallID = id.New()
	e.Exec(`INSERT INTO calls (tenant_id, id, inbox_id, conversation_id, provider, provider_call_id, direction, status, accepted_by,
		ringing_at, answered_at, ended_at, duration_seconds, record, recording_state, recording_type, recording_bytes)
		VALUES ($1, $2, $3, $4, 'whatsapp', $5, 'inbound', 'completed', $6, now() - interval '3 minutes', now() - interval '2 minutes',
		now() + interval '1 day', 60, true, 'recording', 'audio/webm', 4)`,
		c.ID, c.RecordedCallID, c.CallInboxID, c.CallConversationID, c.Mark+"-call-4", c.AdminID)
	e.Exec(`INSERT INTO call_recording_parts (tenant_id, call_id, n, data) VALUES ($1, $2, 0, $3)`,
		c.ID, c.RecordedCallID, []byte("\x1a\x45\xdf\xa3"))
	// The periodic sweep runs during the job tests, which last longer than a ring: the ringing
	// call rings from tomorrow and the second admin stays present, so the sweep leaves both
	// calls as seeded and the snapshots compare.
	e.Exec(`INSERT INTO agent_availability (tenant_id, user_id, status, last_seen_at) VALUES ($1, $2, 'online', now() + interval '1 day')`,
		c.ID, c.SecondAdmin)
}
