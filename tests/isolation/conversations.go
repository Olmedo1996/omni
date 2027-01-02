package isolation

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	cvjobs "github.com/Olmedo1996/omni/internal/modules/conversations/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

// conversationsModule registers the operations and tables of spec 0011.
func conversationsModule() Module {
	conv := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	resolved := Ref(func(c Company) uuid.UUID { return c.ResolvedConversationID })
	inbox := Ref(func(c Company) uuid.UUID { return c.InboxID })
	contact := Ref(func(c Company) uuid.UUID { return c.ContactID })
	team := Ref(func(c Company) uuid.UUID { return c.TeamID })
	upload := Ref(func(c Company) uuid.UUID { return c.AttachmentID })
	ifMatch := func(Company) map[string]string { return map[string]string{"If-Match": `"1"`} }
	// A filter by an inbox or contact of another company matches nothing: an empty 200,
	// the same as for an id that does not exist.
	emptyList := Rejection{Status: http.StatusOK}
	return Module{
		Name: "conversations",
		Seed: seedConversations,
		Operations: []Operation{
			{ID: "listConversations", Class: Tenant,
				PathIDs: map[string]Ref{"inbox_id": inbox, "contact_id": contact, "team_id": team},
				Plain: map[string]string{"channel": "simulator", "status": "open", "assignee": "me", "team": "mine", "sla": "at_risk", "assistant": "true", "tone": "upset", "cursor": "", "limit": "10",
					// Spec 0038: ids in a filter only narrow the person's own list, which is bounded
					// by the inboxes they see; another company's ids match nothing.
					"filter": `{"conditions":[{"field":"priority","op":"is","values":["none","high"]}]}`},
				Rejections: map[string]Rejection{"inbox_id": emptyList, "contact_id": emptyList, "team_id": emptyList}},
			{ID: "countConversations", Class: Tenant},
			// Spec 0065: another company's contact has no conversations the person can see.
			{ID: "listContactChannels", Class: Tenant, PathIDs: map[string]Ref{"contact_id": contact},
				Rejections: map[string]Rejection{"contact_id": emptyList}},
			{ID: "stopConversationAssistant", Class: Tenant, PathIDs: map[string]Ref{"id": Ref(func(c Company) uuid.UUID { return c.AssistantConversationID })}},
			{ID: "listConversationTags", Class: Tenant},
			{ID: "setConversationPriority", Class: Tenant, PathIDs: map[string]Ref{"id": conv}, Headers: ifMatch,
				Body: func(Company) map[string]any { return map[string]any{"priority": "high"} }},
			{ID: "setConversationTags", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body: func(Company) map[string]any { return map[string]any{"tags": []any{"billing", "vip"}} }},
			{ID: "startConversation", Class: Tenant,
				Body: func(c Company) map[string]any {
					return map[string]any{"inbox_id": c.InboxID.String(), "contact_id": c.ContactID.String()}
				},
				BodyIDs: map[string]Ref{"inbox_id": inbox, "contact_id": contact}},
			{ID: "getConversation", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			// Spec 0083: scheduled messages.
			{ID: "listScheduledMessages", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "scheduleMessage", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body: func(c Company) map[string]any {
					return map[string]any{"body": c.Mark + " later", "send_at": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339), "client_id": id.New().String()}
				}},
			{ID: "updateScheduledMessage", Class: Tenant, PathIDs: map[string]Ref{"id": conv, "scheduled_id": Ref(func(c Company) uuid.UUID { return c.ScheduledID })},
				Body: func(c Company) map[string]any {
					return map[string]any{"body": c.Mark + " changed", "send_at": time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339), "cancel_on_reply": true, "version": 1}
				}},
			{ID: "cancelScheduledMessage", Class: Tenant, PathIDs: map[string]Ref{"id": conv, "scheduled_id": Ref(func(c Company) uuid.UUID { return c.CancelScheduledID })}},
			// Spec 0035: the HTML of a mail of another company is a 404, like a missing one.
			{ID: "getConversationMessageEmail", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.MessageID })}},
			// Spec 0045: a reaction to a message of another company is a 404.
			{ID: "setConversationMessageReaction", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.ReactedNoteID })},
				Body: func(Company) map[string]any { return map[string]any{"emoji": "🎉"} }},
			// Spec 0055: editing, deleting and reading the earlier texts of a message of another
			// company is a 404.
			{ID: "editConversationMessage", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.ReactedNoteID })},
				Body: func(Company) map[string]any { return map[string]any{"body": "for the whole team", "edit_version": 1} }},
			{ID: "deleteConversationMessage", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.ReactedNoteID })}},
			{ID: "listConversationMessageVersions", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.ReactedNoteID })}},
			// Spec 0061: answering or hiding a comment of another company is a 404. Hiding
			// it in the state it already has calls no network, so the control stays local.
			{ID: "replyCommentPublicly", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.CommentID })},
				Body: func(Company) map[string]any {
					return map[string]any{"body": "gracias", "client_message_id": "iso-public"}
				}},
			{ID: "replyCommentPrivately", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.CommentID })},
				Body: func(Company) map[string]any {
					return map[string]any{"body": "te escribo", "client_message_id": "iso-private"}
				}},
			{ID: "setCommentHidden", Class: Tenant, PathIDs: map[string]Ref{
				"id": conv, "message_id": Ref(func(c Company) uuid.UUID { return c.CommentID })},
				Body:     func(Company) map[string]any { return map[string]any{"hidden": false} },
				ReadOnly: "the control asks for the state the comment already has, which changes nothing and calls no network (spec 0061 §6)"},
			{ID: "resolveConversation", Class: Tenant, PathIDs: map[string]Ref{"id": conv}, Headers: ifMatch,
				Body: func(c Company) map[string]any {
					return map[string]any{"attributes": map[string]any{"seed_order": c.Mark}}
				}},
			{ID: "reopenConversation", Class: Tenant, PathIDs: map[string]Ref{"id": resolved}, Headers: ifMatch},
			{ID: "snoozeConversation", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body: func(Company) map[string]any { return map[string]any{"until": nil} }},
			{ID: "markConversationRead", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body: func(Company) map[string]any { return map[string]any{"seq": 0} }},
			{ID: "setConversationTyping", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Body:     func(Company) map[string]any { return map[string]any{"typing": true} },
				ReadOnly: "typing is never stored: it only publishes an event to the contact's widget (spec 0028)"},
			{ID: "listConversationEvents", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "claimConversation", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "assignConversation", Class: Tenant, PathIDs: map[string]Ref{"id": conv}, Headers: ifMatch,
				Body:    func(c Company) map[string]any { return map[string]any{"user_id": c.AgentID.String()} },
				BodyIDs: map[string]Ref{"user_id": Ref(func(c Company) uuid.UUID { return c.AgentID })},
				// A person of another company is, for this inbox, just not a member.
				Rejections: map[string]Rejection{"user_id": {Status: http.StatusUnprocessableEntity, Code: "not_assignable"}}},
			{ID: "setConversationTeam", Class: Tenant, PathIDs: map[string]Ref{"id": conv}, Headers: ifMatch,
				Body:    func(c Company) map[string]any { return map[string]any{"team_id": c.TeamID.String()} },
				BodyIDs: map[string]Ref{"team_id": team},
				// A team of another company does not exist for this one.
				Rejections: map[string]Rejection{"team_id": {Status: http.StatusUnprocessableEntity, Code: "unknown_team"}}},
			{ID: "listConversationMessages", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				Plain: map[string]string{"before_seq": "10", "limit": "10"}},
			bulkOperation(conv, team),
			{ID: "sendConversationMessage", Class: Tenant, PathIDs: map[string]Ref{"id": conv},
				BodyIDs: map[string]Ref{"attachment_ids[]": upload, "mention_ids[]": Ref(func(c Company) uuid.UUID { return c.AgentID }),
					"reply_to_message_id": Ref(func(c Company) uuid.UUID { return c.MessageID })},
				Body: func(Company) map[string]any {
					return map[string]any{"kind": "note", "body": "internal", "client_message_id": "iso-note"}
				},
				// A file of another company is answered like one that does not exist (spec 0029).
				// A person of another company cannot be mentioned (spec 0030), nor a message quoted.
				Rejections: map[string]Rejection{
					"attachment_ids[]": {Status: http.StatusConflict, Code: "attachment_not_available"},
					"mention_ids[]":    {Status: http.StatusUnprocessableEntity, Code: "invalid_mention"},
					// A message of another company is not in the conversation (spec 0055).
					"reply_to_message_id": {Status: http.StatusUnprocessableEntity, Code: "reply_to_not_found"},
				}},
		},
		Jobs: []Job{
			{Kind: "conversations.deliver_message", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return cvjobs.DeliverArgs{Tenant: argsTenant, Message: object.MessageID}
				}},
			{Kind: "conversations.send_reaction", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return cvjobs.ReactArgs{Tenant: argsTenant, Message: object.MessageID}
				}},
			{Kind: "conversations.purge_bulk_operations", Class: SystemJob},
			// Global: it lists the companies with snoozed conversations due, then wakes them
			// inside each one (spec 0031).
			{Kind: "conversations.wake_snoozed", Class: SystemJob},
			// Spec 0083: global; it lists the companies, then sends the due messages of each as
			// their authors.
			{Kind: "conversations.send_scheduled", Class: SystemJob},
		},
	}
}

// seedConversations gives the company an open conversation (with a timeline entry and a
// read position) and a resolved one, and the counter of numbers they use.
func seedConversations(e *testkit.Env, c *Company) {
	c.ConversationID, c.ResolvedConversationID = id.New(), id.New()
	e.Exec(`INSERT INTO conversation_counters (tenant_id, last) VALUES ($1, 2)`, c.ID)
	e.Exec(`INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status) VALUES ($1, $2, 1, $3, $4, 'open')`,
		c.ConversationID, c.ID, c.InboxID, c.ContactID)
	e.Exec(`INSERT INTO conversations (id, tenant_id, number, inbox_id, contact_id, status, resolved_at) VALUES ($1, $2, 2, $3, $4, 'resolved', now())`,
		c.ResolvedConversationID, c.ID, c.InboxID, c.DeletedContactID)
	// The administrator that the suite acts as is also a member of the inbox, so that
	// "Tomar" (only members can own conversations) has a successful control.
	e.Exec(`INSERT INTO inbox_members (tenant_id, inbox_id, user_id) VALUES ($1, $2, $3)`, c.ID, c.InboxID, c.AdminID)
	c.MessageID = id.New()
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, client_message_id, delivery_status)
		VALUES ($1, $2, $3, 1, 'outgoing', 'message', 'hello', 'user', 'iso-seed', 'pending')`, c.MessageID, c.ID, c.ConversationID)
	e.Exec(`INSERT INTO message_emails (message_id, tenant_id, subject, to_addresses, html)
		VALUES ($1, $2, $3, '{}', '<p>hello</p>')`, c.MessageID, c.ID, c.Mark+" subject")
	// The seed message offers options (spec 0062): its items show in the message lists.
	e.Exec(`INSERT INTO message_options (message_id, tenant_id, items) VALUES ($1, $2, jsonb_build_array(jsonb_build_object('key', '1', 'title', $3::text)))`,
		c.MessageID, c.ID, c.Mark)
	c.ReactedNoteID = id.New()
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, sender_id, client_message_id, delivery_status)
		VALUES ($1, $2, $3, 2, 'outgoing', 'note', 'for the team', 'user', $4, 'iso-note-seed', 'none')`, c.ReactedNoteID, c.ID, c.ConversationID, c.AdminID)
	e.Exec(`INSERT INTO message_reactions (id, tenant_id, message_id, conversation_id, actor, user_id, owner_id, emoji, reacted_at, updated_at)
		VALUES ($1, $2, $3, $4, 'user', $5, $5, '👍', now(), now())`, id.New(), c.ID, c.ReactedNoteID, c.ConversationID, c.AdminID)
	// An earlier text of the note (spec 0055): what listConversationMessageVersions returns.
	e.Exec(`INSERT INTO message_versions (id, tenant_id, message_id, body, format, created_at) VALUES ($1, $2, $3, $4, 'text', now())`,
		id.New(), c.ID, c.ReactedNoteID, c.Mark+" earlier note")
	// Spec 0083: two messages the admin scheduled for tomorrow.
	c.ScheduledID, c.CancelScheduledID = id.New(), id.New()
	for i, sid := range []uuid.UUID{c.ScheduledID, c.CancelScheduledID} {
		e.Exec(`INSERT INTO scheduled_messages (tenant_id, id, conversation_id, author_id, body, send_at, client_id)
			VALUES ($1, $2, $3, $4, $5, now() + interval '1 day', $6)`, c.ID, sid, c.ConversationID, c.AdminID, c.Mark+" scheduled", "iso-sched-"+strconv.Itoa(i))
	}
	c.CommentID = id.New()
	e.Exec(`INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, sender_id, connection_id,
		provider_message_id, delivery_status, content_type)
		VALUES ($1, $2, $3, 3, 'incoming', 'message', 'precio?', 'contact', $4, $5, $6, 'none', 'comment')`,
		c.CommentID, c.ID, c.ConversationID, c.ContactID, c.ConnectionID, "cmt-"+c.Mark)
	e.Exec(`INSERT INTO message_comments (message_id, tenant_id, post_ref, post_url) VALUES ($1, $2, $3, 'https://example.com/p')`,
		c.CommentID, c.ID, c.Mark+" post")
	e.Exec(`UPDATE conversations SET last_seq = 3 WHERE id = $1`, c.ConversationID)
	e.Exec(`INSERT INTO conversation_events (id, tenant_id, conversation_id, kind, actor_type) VALUES ($1, $2, $3, 'created', 'contact')`,
		id.New(), c.ID, c.ConversationID)
	e.Exec(`INSERT INTO conversation_tags (tenant_id, conversation_id, tag) VALUES ($1, $2, 'seed')`, c.ID, c.ConversationID)
	e.Exec(`INSERT INTO conversation_reads (tenant_id, conversation_id, user_id, last_seen_seq) VALUES ($1, $2, $3, 0)`,
		c.ID, c.ConversationID, c.AdminID)
	op := id.New()
	e.Exec(`INSERT INTO bulk_operations (id, tenant_id, idempotency_key, actor_user_id, action, request_hash, total)
		VALUES ($1, $2, $3, $4, 'resolve', 'seed', 1)`, op, c.ID, "seed-"+c.Mark, c.AdminID)
	e.Exec(`INSERT INTO bulk_operation_items (tenant_id, operation_id, conversation_id, outcome) VALUES ($1, $2, $3, 'changed')`,
		c.ID, op, c.ResolvedConversationID)
}

// bulkOperation declares POST /conversations/bulk (spec 0026). A conversation of another
// company fails as not_found, the same as one that does not exist, inside a 200 that
// stores nothing (no conversation changed) and never repeats the ids it was sent.
func bulkOperation(conv, team Ref) Operation {
	body := func(action map[string]any) func(Company) map[string]any {
		return func(c Company) map[string]any {
			return map[string]any{"idempotency_key": id.New().String(), "conversation_ids": []any{c.ConversationID.String()}, "action": action}
		}
	}
	notFoundItem := Rejection{Status: http.StatusOK, Volatile: []string{"operation_id"}}
	return Operation{ID: "bulkConversations", Class: Tenant,
		Body: body(map[string]any{"type": "set_priority", "priority": "high"}),
		BodyFor: map[string]func(Company) map[string]any{
			"action.user_id":  body(map[string]any{"type": "assign"}),
			"action.team_id":  body(map[string]any{"type": "set_team"}),
			"action.macro_id": body(map[string]any{"type": "apply_macro", "macro_version": 1}),
		},
		BodyIDs: map[string]Ref{
			"conversation_ids[]": conv,
			"action.user_id":     Ref(func(c Company) uuid.UUID { return c.AgentID }),
			"action.team_id":     team,
			"action.macro_id":    Ref(func(c Company) uuid.UUID { return c.MacroID }),
		},
		Rejections: map[string]Rejection{
			"conversation_ids[]": notFoundItem,
			// A person of another company is, for this inbox, just not a member.
			"action.user_id": notFoundItem,
			"action.team_id": {Status: http.StatusUnprocessableEntity, Code: "unknown_team"},
		},
	}
}
