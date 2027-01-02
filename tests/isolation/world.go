package isolation

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// Marks written in every text of a company, to recognise its data in a response. They
// cannot appear by chance in an id (hex) and are long enough not to appear by chance in a
// random token either: an SSO redirect carries base64url values, where three letters like
// "zzb" can show up by chance.
const (
	markA = "zzamark"
	markB = "zzbmark"
)

// Company is one company of the test world, with the objects the attacks point to.
type Company struct {
	ID   uuid.UUID
	Mark string
	Name string
	// AdminEmail is the admin that acts for the company. A second admin lets it leave.
	AdminEmail           string
	AdminID, SecondAdmin uuid.UUID
	// AgentID is a member that is not an admin.
	AgentID uuid.UUID
	// InvitationID is a pending invitation, sent to InvitationEmail.
	InvitationID    uuid.UUID
	InvitationEmail string
	// ConnectionID is an active channel connection and InboxID the inbox it feeds, with
	// AgentID as a member (spec 0008).
	ConnectionID, InboxID uuid.UUID
	// OffConnectionID and OffInboxID are a disconnected connection and its inbox, with
	// OffAccount the account to reconnect it with.
	OffConnectionID, OffInboxID uuid.UUID
	OffAccount                  string
	// OAuthInboxID is a mailbox connected with Google (spec 0044).
	OAuthInboxID uuid.UUID
	// ContactID is a contact with a note and a history entry (spec 0007).
	ContactID, NoteID uuid.UUID
	// MemoryID is what the AI remembers of the contact (spec 0064).
	MemoryID uuid.UUID
	// AIActionID is an external action of the assistant (spec 0064 §4.3).
	AIActionID uuid.UUID
	// BlockedContactID and DeletedContactID are contacts in those states, so unblocking and
	// restoring change something.
	BlockedContactID, DeletedContactID uuid.UUID
	// MergeableContactID can be merged into ContactID; MergedContactID was merged into
	// ContactID by MergeID, which can still be undone (spec 0037).
	MergeableContactID, MergedContactID, MergeID uuid.UUID
	// DuplicateID is an open possible duplicate between two contacts of their own (spec 0065).
	DuplicateID uuid.UUID
	// ReceiptID is a pending webhook receipt of ConnectionID (spec 0010).
	ReceiptID uuid.UUID
	// FailedReceiptID is a failed receipt of ConnectionID, the one an administrator may replay (spec 0017).
	FailedReceiptID uuid.UUID
	// MessageID is a pending outgoing message of ConversationID (spec 0012).
	MessageID uuid.UUID
	// ReactedNoteID is a note of the open conversation with a reaction of the team (spec 0045).
	ReactedNoteID uuid.UUID
	// ScheduledID and CancelScheduledID are messages of the admin scheduled in the open
	// conversation (spec 0083): one to change, one to cancel.
	ScheduledID, CancelScheduledID uuid.UUID
	// CommentID is a public comment of the contact in the open conversation (spec 0061).
	CommentID uuid.UUID
	// ConversationID is an open conversation of ContactID in InboxID; ResolvedConversationID
	// a resolved one (spec 0011).
	ConversationID, ResolvedConversationID uuid.UUID
	// TeamID is a team with AgentID as its member (spec 0019).
	TeamID uuid.UUID
	// CustomRoleID is a custom role nobody has and SpareRoleID another one, where the members
	// of a deleted role can go (spec 0056).
	CustomRoleID, SpareRoleID uuid.UUID
	// ReplyID is a shared canned reply and MacroID a shared macro that tags a conversation
	// (spec 0024).
	ReplyID, MacroID uuid.UUID
	// AttributeID is a list attribute of contacts (key "seed_plan") whose value ContactID and
	// ConversationID's contact hold; ViewID a shared saved view of conversations (spec 0038).
	AttributeID, ViewID uuid.UUID
	// OrderAttributeID is the text attribute of conversations (key "seed_order") that
	// ConversationID holds; spec 0053 makes it required to resolve.
	OrderAttributeID uuid.UUID
	// AIProviderID is a provider pointed at the fake AI provider with its key sealed, and
	// AIModelID its chat model, which the rewrite, summary and reply features use, and
	// AIEmbeddingModelID its embedding model (spec 0040).
	AIProviderID, AIModelID, AIEmbeddingModelID uuid.UUID
	// AIAudioModelID its transcription model, AudioID a customer audio of ConversationID nobody
	// transcribed yet and ReadingID the waiting reading of another of its audios (spec 0054).
	AIAudioModelID, AudioID, ReadingID uuid.UUID
	// AIVisionModelID its chat model that reads images (spec 0054).
	AIVisionModelID uuid.UUID
	// SSOProviderID is an active, tested sign-in provider and SSODraftProviderID a draft
	// one; SSODomainID a verified email domain and SSOPendingDomainID one not yet verified
	// (spec 0022).
	SSOProviderID, SSODraftProviderID, SSODomainID, SSOPendingDomainID uuid.UUID
	// WebchatConnectionID and WebchatInboxID are a web widget and its inbox, with changed
	// settings; VisitorID a visitor of it that is ContactID (spec 0028).
	WebchatConnectionID, WebchatInboxID, VisitorID uuid.UUID
	// AttachmentID is a stored file the admin uploaded to ConversationID and has not sent
	// yet (spec 0029).
	AttachmentID uuid.UUID
	// RedactMessageID is a message of the contact in ConversationID with the file
	// RedactFileID, to hide by hand (spec 0066).
	RedactMessageID, RedactFileID uuid.UUID
	// PrivacyReviewID is a finished review of the history (spec 0066 §4.6).
	PrivacyReviewID uuid.UUID
	// NotificationID is an unread notice of the admin about ConversationID, unread since
	// NotificationSince (spec 0030).
	NotificationID    uuid.UUID
	NotificationSince time.Time
	// ReminderID is a pending reminder of the admin about ConversationID (spec 0052).
	ReminderID uuid.UUID
	// AutomationID is an active rule that tags every message of a contact, with one run on
	// ConversationID; InboxID has business hours and a greeting (spec 0031).
	AutomationID uuid.UUID
	// SLAPolicyID is a policy applied to ConversationID as ConversationSLAID, with a wait, a
	// pause and a missed first response (spec 0034).
	SLAPolicyID       uuid.UUID
	ConversationSLAID uuid.UUID
	// KnowledgeSourceID is a published article and KnowledgePageID a fetched page, each with
	// one piece (spec 0041).
	KnowledgeSourceID, KnowledgePageID uuid.UUID
	// KnowledgePDFID is a PDF kept as a draft (spec 0041 part 3).
	KnowledgePDFID uuid.UUID
	// KnowledgeCategoryID is a category of the help center, which holds KnowledgeSourceID,
	// public at HelpSlug (spec 0049).
	KnowledgeCategoryID uuid.UUID
	HelpSlug            string
	// APIKeyID is an active company API key (spec 0043).
	APIKeyID uuid.UUID
	// WebhookID is a paused outgoing webhook with a delivered delivery (WebhookDeliveryID)
	// and a pending one (WebhookPendingID) (spec 0043).
	WebhookID, WebhookDeliveryID, WebhookPendingID uuid.UUID
	// AssistantConversationID is a pending conversation the AI assistant attends, with one
	// unanswered message of ContactID (spec 0048).
	AssistantConversationID uuid.UUID
	// CampaignInboxID is a WhatsApp inbox that sends campaigns, CampaignID a completed
	// campaign with one recipient (CampaignRecipientID) and CampaignDraftID a draft (spec 0059).
	CampaignInboxID, CampaignID, CampaignRecipientID, CampaignDraftID uuid.UUID
	// PipelineID is the default pipeline with an open stage (StageID) and its closing ones
	// (WonStageID, LostStageID); DealID is a deal of ContactID from ConversationID in StageID,
	// with its history, and SpareDealID another one to delete (spec 0060).
	PipelineID, StageID, WonStageID, LostStageID, DealID, SpareDealID uuid.UUID
	// ProductID is a product with a code in an order's lines and SpareProductID one to delete;
	// DraftOrderID and SentOrderID are orders of ConversationID (spec 0067).
	ProductID, SpareProductID, DraftOrderID, SentOrderID uuid.UUID
	// FlowID is a published flow (its version FlowVersionID) whose run FlowRunID attends
	// FlowConversationID; SpareFlowID is a draft that never ran, to delete (spec 0063).
	FlowID, FlowVersionID, FlowRunID, FlowConversationID, SpareFlowID uuid.UUID
	// ArchivedFlowID is an archived draft, to restore.
	ArchivedFlowID uuid.UUID
	// CallInboxID is a WhatsApp inbox that takes calls (its connection CallConnectionID, with
	// keys the fake Meta takes); CallID is an answered call of ConversationID, RingingCallID one
	// that rings for the admin and LiveCallID one in progress with the second admin (spec 0069).
	CallConnectionID, CallInboxID, CallID, RingingCallID, LiveCallID uuid.UUID
	// RecordedCallID is a recorded call the admin answered, whose browser may still send parts
	// of its recording (spec 0069 part 3).
	RecordedCallID uuid.UUID
	// CallConversationID is a conversation of CallInboxID whose contact, CallContactID, has a
	// WhatsApp number there and allowed calls; it was asked for permission two days ago.
	CallContactID, CallConversationID uuid.UUID
}

// IDs are the ids that belong to the company only.
func (c Company) IDs() []uuid.UUID {
	return []uuid.UUID{c.ID, c.AdminID, c.SecondAdmin, c.AgentID, c.InvitationID, c.ConnectionID, c.InboxID, c.OffConnectionID, c.OffInboxID, c.OAuthInboxID, c.ContactID, c.NoteID, c.MemoryID, c.AIActionID, c.BlockedContactID, c.DeletedContactID, c.ReceiptID, c.FailedReceiptID, c.MessageID, c.ReactedNoteID, c.ScheduledID, c.CancelScheduledID, c.CommentID, c.ConversationID, c.ResolvedConversationID, c.TeamID, c.CustomRoleID, c.SpareRoleID, c.ReplyID, c.MacroID, c.SSOProviderID, c.SSODraftProviderID, c.SSODomainID, c.SSOPendingDomainID, c.WebchatConnectionID, c.WebchatInboxID, c.VisitorID, c.AttachmentID, c.NotificationID, c.ReminderID, c.AutomationID, c.SLAPolicyID, c.ConversationSLAID, c.KnowledgeSourceID, c.KnowledgePageID, c.KnowledgePDFID, c.KnowledgeCategoryID, c.APIKeyID, c.WebhookID, c.WebhookDeliveryID, c.WebhookPendingID, c.AssistantConversationID, c.CampaignInboxID, c.CampaignID, c.CampaignRecipientID, c.CampaignDraftID, c.AIAudioModelID, c.AudioID, c.ReadingID, c.AIVisionModelID, c.PipelineID, c.StageID, c.WonStageID, c.LostStageID, c.DealID, c.SpareDealID, c.ProductID, c.SpareProductID, c.DraftOrderID, c.SentOrderID, c.FlowID, c.FlowVersionID, c.FlowRunID, c.FlowConversationID, c.SpareFlowID, c.ArchivedFlowID, c.RedactMessageID, c.RedactFileID, c.PrivacyReviewID, c.CallConnectionID, c.CallInboxID, c.CallID, c.RingingCallID, c.LiveCallID, c.CallContactID, c.CallConversationID, c.RecordedCallID}
}

// World is the environment of the attacks: A attacks, B is attacked. B is seeded once and
// never acts; each destructive case uses a new A (NewA).
type World struct {
	Env  *testkit.Env
	A, B Company

	modules []Module
	n       int
}

// NewWorld seeds one attacker and the attacked company. They share no person.
func NewWorld(e *testkit.Env) *World {
	w := &World{Env: e, modules: Modules()}
	w.B = w.newCompany(markB)
	w.A = w.NewA()
	return w
}

// On makes the world's helpers report to a subtest, until the returned function is
// called: otherwise a failure inside them would be attributed to the parent test.
func (w *World) On(t *testing.T) (restore func()) {
	previous := w.Env.T
	w.Env.T = t
	return func() { w.Env.T = previous }
}

// NewA creates a new attacker company with its own people and data.
func (w *World) NewA() Company { return w.newCompany(markA) }

func (w *World) newCompany(mark string) Company {
	e := w.Env
	e.T.Helper()
	w.n++
	email := func(who string) string { return fmt.Sprintf("%s-%s-%d@example.com", mark, who, w.n) }
	c := Company{Mark: mark, Name: fmt.Sprintf("%s company %d", mark, w.n), AdminEmail: email("admin")}
	c.AdminID = e.User(c.AdminEmail)
	c.SecondAdmin = e.Person(email("second"))
	c.AgentID = e.Person(email("agent"))
	c.ID = e.Company(c.Name, map[uuid.UUID]string{c.AdminID: "admin", c.SecondAdmin: "admin", c.AgentID: "agent"})
	for _, m := range w.modules {
		if m.Seed != nil {
			m.Seed(e, &c)
		}
	}
	// The worker's periodic rollup (spec 0033) takes report facts at any moment and would
	// change the company while a test compares its rows before and after a job. A seed of
	// any module can add facts (a message is one), so they are marked rolled after all of
	// them: the rollup then has nothing to do.
	e.Exec(`UPDATE report_events SET rolled = true WHERE tenant_id = $1`, c.ID)
	return c
}

// Admin is a browser of the company's admin with the company active.
func (w *World) Admin(c Company) *testkit.Client {
	w.Env.T.Helper()
	client := w.Env.Login(c.AdminEmail)
	client.Activate(c.ID)
	return client
}

// Outsider is a browser of a new person with a session and no company.
func (w *World) Outsider() *testkit.Client {
	w.Env.T.Helper()
	email := fmt.Sprintf("outsider-%s@example.com", id.New())
	w.Env.User(email)
	return w.Env.Login(email)
}

// TenantTables are the tables of schema public with a tenant_id column, from the catalog.
func (w *World) TenantTables() []string {
	t := w.Env.T
	t.Helper()
	rows, err := w.Env.DB.Pool.Query(context.Background(), `
		SELECT c.relname FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') ORDER BY 1`)
	require.NoError(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.NotEmpty(t, tables)
	return tables
}

// Snapshot is every row of a company, read as the owner: its row of tenants, its rows of
// every table with tenant_id and its jobs (river_job has no tenant_id: without it a job
// enqueued for another company would go unseen).
func (w *World) Snapshot(c Company) []string {
	t := w.Env.T
	t.Helper()
	queries := map[string]string{
		"tenants":   `SELECT to_jsonb(x)::text FROM tenants x WHERE id = $1 ORDER BY 1`,
		"river_job": `SELECT to_jsonb(x)::text FROM river_job x WHERE metadata->>'tenant_id' = $1::uuid::text ORDER BY 1`,
	}
	for _, table := range w.TenantTables() {
		queries[table] = fmt.Sprintf(`SELECT to_jsonb(x)::text FROM %s x WHERE tenant_id = $1 ORDER BY 1`,
			pgx.Identifier{table}.Sanitize())
	}
	var out []string
	for _, table := range slices.Sorted(maps.Keys(queries)) {
		rows, err := w.Env.DB.Pool.Query(context.Background(), queries[table], c.ID)
		require.NoError(t, err, table)
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err, table)
		for _, line := range lines {
			out = append(out, table+" "+line)
		}
	}
	return out
}

// Leaks lists what of the victim a response shows: its mark or one of its ids. The
// per-request fields are ignored, and in errors also "instance", which repeats the URL
// that was asked. In a 2xx nothing is discounted.
func Leaks(rec *httptest.ResponseRecorder, victim Company) []string {
	body := rec.Body.String()
	var obj map[string]any
	if json.Unmarshal(rec.Body.Bytes(), &obj) == nil && obj != nil {
		delete(obj, "request_id")
		delete(obj, "trace_id")
		if rec.Code >= http.StatusBadRequest {
			delete(obj, "instance")
		}
		clean, err := json.Marshal(obj)
		if err == nil {
			body = string(clean)
		}
	}
	body = strings.ToLower(body)
	var out []string
	if strings.Contains(body, victim.Mark) {
		out = append(out, "a text marked "+victim.Mark)
	}
	for _, v := range victim.IDs() {
		if v != uuid.Nil && strings.Contains(body, v.String()) {
			out = append(out, "id "+v.String())
		}
	}
	return out
}
