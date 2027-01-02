package http

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// MaxBodyBytes is the largest request body: a message body is 20000 characters at most.
const MaxBodyBytes = 64 << 10

// UseCases are the conversation use cases as the handler needs them (*app.Service). Each
// one checks its own permission.
type UseCases interface {
	// Spec 0083: scheduled messages.
	ListScheduled(ctx context.Context, conversation uuid.UUID) ([]domain.Scheduled, error)
	Schedule(ctx context.Context, conversation uuid.UUID, in domain.ScheduleInput, clientID string) (domain.Scheduled, bool, error)
	UpdateScheduled(ctx context.Context, conversation, id uuid.UUID, in domain.ScheduleInput, version int32) (domain.Scheduled, error)
	CancelScheduled(ctx context.Context, conversation, id uuid.UUID) error
	List(ctx context.Context, f app.ListFilter) (app.Page, error)
	Counts(ctx context.Context) (app.Counts, error)
	ContactChannels(ctx context.Context, contact uuid.UUID) ([]app.ChannelCount, error)
	Get(ctx context.Context, id uuid.UUID) (app.View, error)
	Events(ctx context.Context, id uuid.UUID) ([]domain.Event, error)
	Start(ctx context.Context, inbox, contact uuid.UUID) (app.View, bool, error)
	Resolve(ctx context.Context, id uuid.UUID, version int32) (app.View, error)
	ResolveWith(ctx context.Context, id uuid.UUID, version int32, r customattrs.Request) (app.View, error)
	Reopen(ctx context.Context, id uuid.UUID, version int32) (app.View, error)
	SnoozeAs(ctx context.Context, id uuid.UUID, until *time.Time) (app.View, error)
	MarkRead(ctx context.Context, id uuid.UUID, seq int64) error
	SetTyping(ctx context.Context, id uuid.UUID, on bool) error
	Claim(ctx context.Context, id uuid.UUID) (app.View, error)
	StopAssistant(ctx context.Context, id uuid.UUID) (app.View, error)
	StopFlow(ctx context.Context, id uuid.UUID) (app.View, error)
	Assign(ctx context.Context, id, assignee uuid.UUID, version int32) (app.View, error)
	Send(ctx context.Context, conversation uuid.UUID, in app.SendInput) (domain.Message, bool, error)
	EmailHTML(ctx context.Context, conversation, message uuid.UUID) (string, bool, error)
	React(ctx context.Context, conversation, message uuid.UUID, emoji string) ([]domain.Reaction, error)
	ReplyComment(ctx context.Context, conversation, comment uuid.UUID, in app.CommentReplyInput) (domain.Message, bool, error)
	SetCommentHidden(ctx context.Context, conversation, comment uuid.UUID, hidden bool) (domain.Message, error)
	EditMessage(ctx context.Context, conversation, message uuid.UUID, in app.EditInput) (domain.Message, error)
	RedactMessage(ctx context.Context, conversation, message uuid.UUID, in app.RedactInput) (domain.Message, error)
	DeleteMessage(ctx context.Context, conversation, message uuid.UUID) error
	Versions(ctx context.Context, conversation, message uuid.UUID) ([]domain.Version, error)
	Messages(ctx context.Context, conversation uuid.UUID, before int64, limit int) ([]domain.Message, bool, error)
	SetPriority(ctx context.Context, id uuid.UUID, p domain.Priority, version int32) (app.View, error)
	SetTags(ctx context.Context, id uuid.UUID, tags []string) (app.View, error)
	SetAttributes(ctx context.Context, id uuid.UUID, r customattrs.Request) (app.View, error)
	SetTeam(ctx context.Context, id, team uuid.UUID, version int32) (app.View, error)
	TagSuggestions(ctx context.Context) ([]app.TagUse, error)
	Bulk(ctx context.Context, r app.BulkRequest) (app.BulkResult, error)
}

// Server implements the generated StrictServerInterface for the conversations tag.
type Server struct{ uc UseCases }

// NewServer returns the conversations HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
func ToHTTP(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he
	}
	if e, ok := customattrs.HTTPError(err); ok {
		return e
	}
	if e, ok := listfilter.HTTPError(err); ok {
		return e
	}
	var rejected *app.ChangeRejectedError
	if errors.As(err, &rejected) {
		e := httpx.NewError(http.StatusUnprocessableEntity, "change_rejected", "The channel did not accept the change, so nothing changed.")
		e.Meta = map[string]string{"code": rejected.Code}
		return e
	}
	var ov *domain.OptionsValidationError
	if errors.As(err, &ov) {
		fields := make([]httpx.FieldError, len(ov.Fields))
		for i, f := range ov.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	}
	var unavailable *domain.ReactionUnavailableError
	if errors.As(err, &unavailable) {
		e := httpx.NewError(http.StatusUnprocessableEntity, "reaction_unavailable", "This message cannot take a reaction now.")
		e.Meta = map[string]string{"reason": unavailable.Reason}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrInvalidSchedule, http.StatusUnprocessableEntity, "invalid_schedule", "Write the message and pick a time from 1 minute to 180 days ahead."},
		{domain.ErrTooManyScheduled, http.StatusConflict, "too_many_scheduled", "This conversation already has 10 scheduled messages."},
		{domain.ErrScheduleDone, http.StatusConflict, "schedule_done", "The scheduled message already went or was cancelled."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone changed this conversation. Reload."},
		{domain.ErrInvalidTransition, http.StatusConflict, "invalid_transition", "The conversation is not in a state that allows this."},
		{domain.ErrActiveExists, http.StatusConflict, "active_conversation_exists", "The contact already has an active conversation in this inbox."},
		{domain.ErrContactBlocked, http.StatusConflict, "contact_not_writable", "The contact is blocked, deleted or erased."},
		{domain.ErrConversationResolved, http.StatusConflict, "conversation_resolved", "The conversation is resolved. Reopen it to answer."},
		{domain.ErrInvalidMessage, http.StatusUnprocessableEntity, "invalid_message", "The message is empty, too long or has no valid client_message_id."},
		{domain.ErrAlreadyClaimed, http.StatusConflict, "already_claimed", "Someone took this conversation first."},
		{domain.ErrNotAttended, http.StatusConflict, "not_attended", "The AI assistant does not attend this conversation."},
		{domain.ErrFlowNotAttended, http.StatusConflict, "flow_not_attended", "No flow attends this conversation."},
		{domain.ErrNotAssignable, http.StatusUnprocessableEntity, "not_assignable", "Only members of the inbox can own its conversations."},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Only the owner, a supervisor or an administrator can do this."},
		{domain.ErrNotAssignee, http.StatusForbidden, "not_assignee", "This inbox only lets the assignee answer. Take the conversation first."},
		{domain.ErrNewMessages, http.StatusConflict, "new_messages", "The contact wrote while you were typing. Read the new messages first."},
		{domain.ErrInvalidCursor, http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not valid."},
		{domain.ErrInvalidPriority, http.StatusUnprocessableEntity, "invalid_priority", "The priority is not valid."},
		{domain.ErrUnknownTeam, http.StatusUnprocessableEntity, "unknown_team", "The team does not exist."},
		{domain.ErrInvalidTags, http.StatusUnprocessableEntity, "invalid_tags", "At most 10 tags of 32 characters, without control characters."},
		{domain.ErrReplyWindowClosed, http.StatusUnprocessableEntity, "reply_window_closed", "The contact has not written in the last 24 hours. Send an approved template."},
		{domain.ErrTemplateNotFound, http.StatusUnprocessableEntity, "template_not_found", "The account has no approved template with that name and language."},
		{domain.ErrTemplateVariables, http.StatusUnprocessableEntity, "template_variables", "Fill in every variable of the template, and only those."},
		{domain.ErrCapabilityUnsupported, http.StatusUnprocessableEntity, "capability_unsupported", "This channel does not support it."},
		{domain.ErrNotConnected, http.StatusConflict, "not_connected", "The inbox is disconnected. An administrator must reconnect it."},
		{domain.ErrCredentialsInvalid, http.StatusConflict, "credentials_invalid", "The channel rejected the credentials. An administrator must update them."},
		{domain.ErrProviderUnavailable, http.StatusServiceUnavailable, "provider_unavailable", "The channel could not be reached. Try again."},
		{domain.ErrAttachmentNotAvailable, http.StatusConflict, "attachment_not_available", "A file is not one of your uploads here, or was already sent. Upload it again."},
		{domain.ErrAttachmentNotSupported, http.StatusUnprocessableEntity, "attachment_not_supported_by_channel", "This channel cannot send one of the files (too large or of a type it does not take)."},
		{domain.ErrInvalidMention, http.StatusUnprocessableEntity, "invalid_mention", "A note may mention at most 10 people who can see the conversation; other messages mention nobody."},
		{domain.ErrInvalidReaction, http.StatusUnprocessableEntity, "invalid_reaction", "A reaction is one emoji."},
		{domain.ErrEmailFieldsNotAllowed, http.StatusUnprocessableEntity, "email_fields_not_allowed", "CC, BCC and subject are only for replies in an email inbox."},
		{domain.ErrReplyToNotFound, http.StatusUnprocessableEntity, "reply_to_not_found", "The quoted message is not in this conversation."},
		{domain.ErrOptionsWithFiles, http.StatusUnprocessableEntity, "options_with_files", "Options go with text alone, without files or a quote."},
		{domain.ErrOptionsNotAllowed, http.StatusUnprocessableEntity, "options_not_allowed", "Only a message to the contact can carry options."},
		{domain.ErrInvalidRange, http.StatusUnprocessableEntity, "invalid_range", "Choose a part of the text, the whole text or a file to hide."},
		{domain.ErrFileNotInMessage, http.StatusUnprocessableEntity, "file_not_in_message", "One of the files is not in this message."},
		{domain.ErrRedactNotAllowed, http.StatusForbidden, httpx.CodeForbidden, "Hiding data in a message needs the permission to do it."},
		{domain.ErrNotAuthor, http.StatusForbidden, "not_author", "Only who wrote the message can edit it; its author or an administrator can delete it."},
		{domain.ErrEditUnsupported, http.StatusUnprocessableEntity, "edit_unsupported", "This message cannot be edited here."},
		{domain.ErrEditExpired, http.StatusUnprocessableEntity, "edit_expired", "The channel no longer lets you edit this message."},
		{domain.ErrDeleteUnsupported, http.StatusUnprocessableEntity, "delete_unsupported", "This message cannot be deleted here."},
		{domain.ErrDeleteExpired, http.StatusUnprocessableEntity, "delete_expired", "The channel no longer lets you delete this message."},
		{domain.ErrMessagePending, http.StatusUnprocessableEntity, "message_pending", "The message is still being sent. Try again in a moment."},
		{domain.ErrNotAComment, http.StatusUnprocessableEntity, "not_a_comment", "This message is not a comment of a post."},
		{domain.ErrPrivateReplyUsed, http.StatusConflict, "private_reply_used", "This comment already got its private reply."},
		{domain.ErrPrivateReplyExpired, http.StatusConflict, "private_reply_expired", "More than 7 days passed since the comment: Meta no longer allows a private reply."},
		{app.ErrCommentRejected, http.StatusConflict, "comment_rejected", "The network refused the change. The comment may have been deleted."},
	} {
		if errors.Is(err, m.err) {
			e := httpx.NewError(m.status, m.code, m.detail)
			var unsupported *domain.AttachmentNotSupportedError
			if errors.As(err, &unsupported) {
				e.Meta = map[string]string{"attachment_id": unsupported.ID.String()}
			}
			return e
		}
	}
	return httpx.ServiceUnavailable(err)
}

// ifMatchVersion reads the version of If-Match. One that does not fit an int32 cannot be a
// version we handed out (and must not wrap around into one that is).
func ifMatchVersion(header *string) (int32, error) {
	v, herr := httpx.ParseIfMatchValue(deref(header))
	if herr != nil {
		return 0, herr
	}
	if v > math.MaxInt32 {
		return 0, httpx.BadRequest("The If-Match version is not valid.")
	}
	return int32(v), nil //nolint:gosec // checked above; ParseIfMatchValue rejects negatives
}

func etag(version int32) *string {
	s := `"` + strconv.Itoa(int(version)) + `"`
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toConversation(v app.View) Conversation {
	out := Conversation{
		Id: v.ID, Number: v.Number, InboxId: v.InboxID, ContactId: v.ContactID, Status: ConversationStatus(v.Status),
		AssigneeId: v.AssigneeID, LastSeq: v.LastSeq, Unread: v.Unread, Version: int(v.Version), LastActivityAt: v.LastActivityAt,
		ResolvedAt: v.ResolvedAt, CreatedAt: v.CreatedAt,
		Priority: ConversationPriority(v.Priority), Tags: v.Tags, LastMessagePreview: v.LastMessagePreview,
		FirstReplyAt: v.FirstReplyAt, TeamId: v.TeamID, SnoozedUntil: v.SnoozedUntil,
		CustomAttributes: v.CustomAttributes, UnreadCount: v.UnreadCount, AwaitingReplySince: v.AwaitingReplySince,
		Assistant: func() *bool { b := v.AssistantSince != nil; return &b }(),
	}
	if v.FlowRunID != nil && v.FlowSince != nil {
		out.Flow = &ConversationFlow{RunId: *v.FlowRunID, Name: v.FlowName, Since: *v.FlowSince}
	}
	if out.CustomAttributes == nil {
		out.CustomAttributes = AttributeValues{}
	}
	if v.Subject != "" {
		out.Subject = &v.Subject
	}
	if v.ToneAt != nil && v.Tone != "" && v.Tone != "none" {
		out.Tone = &ConversationTone{Value: ConversationToneValue(v.Tone), Urgent: v.ToneUrgent, Reason: v.ToneReason, At: *v.ToneAt}
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if v.Status == domain.StatusOpen && v.AssigneeID == nil {
		out.WaitingSince = v.WaitingSince
		if v.WaitingReason != "" {
			r := WaitingReason(v.WaitingReason)
			out.WaitingReason = &r
		}
	}
	if v.LastMessageDirection != "" {
		d := ConversationLastMessageDirection(v.LastMessageDirection)
		out.LastMessageDirection = &d
	}
	if w := v.ReplyWindow; w != nil {
		out.ReplyWindow = &ReplyWindow{State: ReplyWindowState(w.State), ClosesAt: w.ClosesAt, HumanAgentClosesAt: w.HumanAgentClosesAt}
	}
	if c := v.Channel; c != nil {
		out.Channel = &ChannelFeatures{Templates: c.Templates}
		if c.MaxTextLength > 0 {
			n := c.MaxTextLength
			out.Channel.MaxTextLength = &n
		}
		if c.Typing {
			typing := true
			out.Channel.Typing = &typing
		}
		if c.Email {
			email := true
			out.Channel.Email = &email
		}
		if c.Quote {
			quote := true
			out.Channel.Quote = &quote
		}
		if c.Options {
			options := true
			out.Channel.Options = &options
		}
		if c.Change.Edit {
			edit := true
			out.Channel.Edit = &edit
		}
		if c.Change.Delete {
			del := true
			out.Channel.Delete = &del
		}
		if hours := int(c.Change.Window.Hours()); hours > 0 && (c.Change.Edit || c.Change.Delete) {
			out.Channel.EditWindowHours = &hours
		}
		if c.Reactions {
			reactions := true
			out.Channel.Reactions = &reactions
			if days := int(c.ReactionMaxAge.Hours() / 24); days > 0 {
				out.Channel.ReactionMaxAgeDays = &days
			}
		}
	}
	if w := v.Visitor; w != nil {
		out.Visitor = &WidgetVisitor{Online: w.Online, PageUrl: nonEmpty(w.PageURL), Browser: nonEmpty(w.Browser)}
	}
	if x := v.SLA; x != nil {
		out.Sla = &ConversationSla{PolicyId: x.PolicyID, PolicyName: x.PolicyName, StartedAt: x.StartedAt,
			FirstResponse: slaTarget(x.FirstResponse), NextResponse: slaTarget(x.NextResponse), Resolution: slaTarget(x.Resolution)}
	}
	return out
}

// slaTarget maps a target of the running SLA; an empty status (no such target, or not
// started) is null.
func slaTarget(t app.SLATarget) SlaTargetStatus {
	out := SlaTargetStatus{DueAt: t.DueAt}
	if t.Status != "" {
		st := SlaTargetStatusStatus(t.Status)
		out.Status = &st
	}
	return out
}

// nonEmpty is nil for "", so an unknown value is left out of the JSON.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ListConversations implements GET /api/v1/conversations.
func (s *Server) ListConversations(ctx context.Context, req ListConversationsRequestObject) (ListConversationsResponseObject, error) {
	p := req.Params
	f := app.ListFilter{Cursor: deref(p.Cursor)}
	if p.Status != nil {
		f.Status = domain.Status(*p.Status)
	}
	if p.InboxId != nil {
		f.InboxID = *p.InboxId
	}
	if p.ContactId != nil {
		f.ContactID = *p.ContactId
	}
	if p.Channel != nil {
		f.Channel = *p.Channel
	}
	if p.Assignee != nil {
		f.Mine = *p.Assignee == ListConversationsParamsAssigneeMe
		f.Unassigned = *p.Assignee == ListConversationsParamsAssigneeUnassigned
	}
	switch {
	case p.TeamId != nil:
		f.Teams = []uuid.UUID{*p.TeamId}
	case p.Team != nil && *p.Team == ListConversationsParamsTeamMine:
		f.MyTeams = true
	case p.Team != nil && *p.Team == ListConversationsParamsTeamNone:
		f.NoTeam = true
	}
	if p.Sla != nil && *p.Sla == AtRisk {
		f.SLAAtRisk = true
	}
	f.Assistant = p.Assistant != nil && *p.Assistant
	f.Upset = p.Tone != nil && *p.Tone == Upset
	if p.Filter != nil {
		filter, err := listfilter.Parse(*p.Filter)
		if err != nil {
			return nil, ToHTTP(err)
		}
		f.Filter = filter
	}
	if p.Limit != nil {
		f.Limit = *p.Limit
	}
	page, err := s.uc.List(ctx, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListConversations200JSONResponse{Items: make([]Conversation, len(page.Items))}
	for i, v := range page.Items {
		out.Items[i] = toConversation(v)
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

// CountConversations implements GET /api/v1/conversations/counts.
func (s *Server) CountConversations(ctx context.Context, _ CountConversationsRequestObject) (CountConversationsResponseObject, error) {
	c, err := s.uc.Counts(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CountConversations200JSONResponse{
		Mine: int(c.Mine), Unassigned: int(c.Unassigned), Open: int(c.Open), Resolved: int(c.Resolved),
	}, nil
}

// StartConversation implements POST /api/v1/conversations.
func (s *Server) StartConversation(ctx context.Context, req StartConversationRequestObject) (StartConversationResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	v, created, err := s.uc.Start(ctx, req.Body.InboxId, req.Body.ContactId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	if created {
		return StartConversation201JSONResponse{Body: toConversation(v), Headers: StartConversation201ResponseHeaders{ETag: etag(v.Version)}}, nil
	}
	return StartConversation200JSONResponse{Body: toConversation(v), Headers: StartConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// GetConversation implements GET /api/v1/conversations/{id}.
func (s *Server) GetConversation(ctx context.Context, req GetConversationRequestObject) (GetConversationResponseObject, error) {
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetConversation200JSONResponse{Body: toConversation(v), Headers: GetConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// ResolveConversation implements POST /api/v1/conversations/{id}/resolve.
func (s *Server) ResolveConversation(ctx context.Context, req ResolveConversationRequestObject) (ResolveConversationResponseObject, error) {
	version, herr := ifMatchVersion(req.Params.IfMatch)
	if herr != nil {
		return nil, herr
	}
	var v app.View
	var err error
	if req.Body != nil && req.Body.Attributes != nil && len(*req.Body.Attributes) > 0 {
		// Spec 0053: the values the person filled in to be able to resolve.
		r, rerr := customattrs.RequestFrom(*req.Body.Attributes, nil)
		if rerr != nil {
			return nil, ToHTTP(rerr)
		}
		v, err = s.uc.ResolveWith(ctx, req.Id, version, r)
	} else {
		v, err = s.uc.Resolve(ctx, req.Id, version)
	}
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ResolveConversation200JSONResponse{Body: toConversation(v), Headers: ResolveConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// ReopenConversation implements POST /api/v1/conversations/{id}/reopen.
func (s *Server) ReopenConversation(ctx context.Context, req ReopenConversationRequestObject) (ReopenConversationResponseObject, error) {
	version, herr := ifMatchVersion(req.Params.IfMatch)
	if herr != nil {
		return nil, herr
	}
	v, err := s.uc.Reopen(ctx, req.Id, version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ReopenConversation200JSONResponse{Body: toConversation(v), Headers: ReopenConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SnoozeConversation implements POST /api/v1/conversations/{id}/snooze (spec 0052).
func (s *Server) SnoozeConversation(ctx context.Context, req SnoozeConversationRequestObject) (SnoozeConversationResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	v, err := s.uc.SnoozeAs(ctx, req.Id, req.Body.Until)
	if errors.Is(err, domain.ErrInvalidSnooze) {
		return nil, httpx.Validation(httpx.FieldError{Field: "until", Code: "invalid"})
	}
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SnoozeConversation200JSONResponse{Body: toConversation(v), Headers: SnoozeConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// MarkConversationRead implements PUT /api/v1/conversations/{id}/read.
func (s *Server) MarkConversationRead(ctx context.Context, req MarkConversationReadRequestObject) (MarkConversationReadResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	if req.Body.Seq < 0 {
		return nil, httpx.Validation(httpx.FieldError{Field: "seq", Code: "invalid"})
	}
	if err := s.uc.MarkRead(ctx, req.Id, req.Body.Seq); err != nil {
		return nil, ToHTTP(err)
	}
	return MarkConversationRead204Response{}, nil
}

// SetConversationTyping implements POST /api/v1/conversations/{id}/typing (spec 0028).
func (s *Server) SetConversationTyping(ctx context.Context, req SetConversationTypingRequestObject) (SetConversationTypingResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	if err := s.uc.SetTyping(ctx, req.Id, req.Body.Typing); err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationTyping204Response{}, nil
}

// ListConversationEvents implements GET /api/v1/conversations/{id}/events.
func (s *Server) ListConversationEvents(ctx context.Context, req ListConversationEventsRequestObject) (ListConversationEventsResponseObject, error) {
	evs, err := s.uc.Events(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListConversationEvents200JSONResponse{Items: make([]ConversationEvent, len(evs))}
	for i, e := range evs {
		out.Items[i] = ConversationEvent{
			Id: e.ID, Kind: ConversationEventKind(e.Kind), ActorType: ConversationEventActorType(e.ActorType),
			ActorId: e.ActorID, TargetId: e.TargetID, CreatedAt: e.CreatedAt, ActiveCount: e.ActiveCount,
			ActorLabel: e.ActorLabel,
		}
		if len(e.Fields) > 0 {
			fields := e.Fields
			out.Items[i].Fields = &fields
		}
		if e.Reason != "" {
			r := ConversationEventReason(e.Reason)
			out.Items[i].Reason = &r
		}
	}
	return out, nil
}

func toMessage(m domain.Message) Message {
	content := m.ContentType
	if content == "" {
		content = domain.ContentText
	}
	return Message{
		Id: m.ID, ConversationId: m.ConversationID, Seq: m.Seq, Direction: MessageDirection(m.Direction),
		Kind: MessageKind(m.Kind), Body: m.Body, Format: BodyFormat(m.Format.OrText()), SenderType: MessageSenderType(m.SenderType), SenderId: m.SenderID,
		ClientMessageId: m.ClientMessageID, DeliveryStatus: MessageDeliveryStatus(m.Delivery), FailureCode: m.FailureCode,
		CreatedAt: m.CreatedAt, ContentType: MessageContentType(content), TemplateName: m.TemplateName,
		TemplateLanguage: m.TemplateLanguage, Attachments: toAttachments(m.Attachments), Location: toLocation(m.Location),
		MentionIds: toMentions(m.MentionIDs), SenderLabel: m.SenderLabel, Email: toMessageEmail(m.Email),
		Reactions: toReactions(m.Reactions), ReplyTo: toQuote(m.Quote),
		EditVersion: max(m.EditVersion, 1), EditedAt: m.EditedAt, DeletedAt: m.DeletedAt, DeletedBy: m.DeletedBy,
		DeletedByContact: trueOrNil(m.DeletedByContact), Comment: toComment(m), CommentReply: toCommentReply(m.CommentReply),
		Options: toOptions(m.Options), ChosenOption: toChosenOption(m.ChosenOption), Redactions: toRedactions(m.Redactions),
	}
}

// toRedactions is nil when nothing was hidden (spec 0066), so the field stays out.
func toRedactions(r []string) *[]string {
	if len(r) == 0 {
		return nil
	}
	return &r
}

// toOptions is what a message with options offers (spec 0062), nil for any other message.
func toOptions(o *domain.Options) *MessageOptions {
	if o == nil {
		return nil
	}
	out := &MessageOptions{Items: make([]MessageOption, len(o.Items)), ChosenKey: o.ChosenKey, ChosenAt: o.ChosenAt}
	for i, it := range o.Items {
		out.Items[i] = MessageOption{Key: it.Key, Title: it.Title}
		if it.Description != "" {
			d := it.Description
			out.Items[i].Description = &d
		}
	}
	if o.ListButton != "" {
		b := o.ListButton
		out.ListButton = &b
	}
	return out
}

func toChosenOption(c *domain.ChosenOption) *ChosenOption {
	if c == nil {
		return nil
	}
	return &ChosenOption{Key: c.Key, Title: c.Title}
}

// fromOptions reads the options of a message to send.
func fromOptions(o *OptionsToSend) *domain.OptionsInput {
	if o == nil {
		return nil
	}
	in := &domain.OptionsInput{ListButton: deref(o.ListButton), Items: make([]domain.OptionInput, len(o.Items))}
	for i, it := range o.Items {
		in.Items[i] = domain.OptionInput{Title: it.Title, Description: deref(it.Description)}
	}
	return in
}

// toComment is the post side of a comment (spec 0061), nil for any other message.
func toComment(m domain.Message) *MessageComment {
	c := m.Comment
	if c == nil {
		return nil
	}
	out := &MessageComment{PostRef: c.PostRef, Hidden: c.Hidden, PrivateReplyId: c.PrivateReplyID,
		PrivateReplyUntil: domain.PrivateReplyUntil(m.CreatedAt)}
	if c.PostURL != "" {
		u := c.PostURL
		out.PostUrl = &u
	}
	if c.ParentRef != "" {
		p := c.ParentRef
		out.ParentRef = &p
	}
	return out
}

func toCommentReply(k *string) *MessageCommentReply {
	if k == nil {
		return nil
	}
	v := MessageCommentReply(*k)
	return &v
}

func trueOrNil(b bool) *bool {
	if !b {
		return nil
	}
	return &b
}

// toQuote is nil when the message quotes nothing (spec 0055).
func toQuote(q *domain.Quote) *MessageQuote {
	if q == nil {
		return nil
	}
	out := &MessageQuote{Available: q.Available}
	if !q.Available {
		return out
	}
	st, dir, ct, ex := MessageQuoteSenderType(q.SenderType), MessageQuoteDirection(q.Direction), q.ContentType, q.Excerpt
	out.MessageId, out.SenderType, out.SenderId, out.SenderLabel = q.ID, &st, q.SenderID, q.SenderLabel
	out.Direction, out.ContentType, out.Excerpt = &dir, &ct, &ex
	return out
}

// toReactions is nil for none, so a message without reactions leaves the field out.
func toReactions(rs []domain.Reaction) *[]MessageReaction {
	if len(rs) == 0 {
		return nil
	}
	out := ReactionsOut(rs)
	return &out
}

// ReactionsOut is the reactions of a message as the API shows them (spec 0045).
func ReactionsOut(rs []domain.Reaction) []MessageReaction {
	out := make([]MessageReaction, 0, len(rs))
	for _, r := range rs {
		mr := MessageReaction{Emoji: r.Emoji, Actor: MessageReactionActor(r.Actor), ReactedAt: r.ReactedAt, UserId: r.UserID}
		if r.Delivery != "" {
			d := MessageReactionDelivery(r.Delivery)
			mr.Delivery = &d
		}
		if r.FailureCode != "" {
			c := r.FailureCode
			mr.FailureCode = &c
		}
		out = append(out, mr)
	}
	return out
}

func toMessageEmail(e *domain.MessageEmail) *MessageEmail {
	if e == nil {
		return nil
	}
	list := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	out := &MessageEmail{
		Subject: e.Subject, From: e.FromAddress, To: list(e.To), Cc: list(e.Cc), SentAt: e.SentAt,
		AutoReply: e.AutoReply, Bounce: e.Bounce, HasHtml: e.HasHTML, HasRemoteImages: e.HasRemoteImages, QuotePrevious: e.QuotePrevious,
	}
	if e.FromName != "" {
		out.FromName = &e.FromName
	}
	if len(e.Bcc) > 0 {
		out.Bcc = &e.Bcc
	}
	return out
}

func toMentions(ids []uuid.UUID) *[]uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	return &ids
}

func toAttachments(list []domain.Attachment) *[]MessageAttachment {
	if len(list) == 0 {
		return nil
	}
	out := make([]MessageAttachment, len(list))
	for i, a := range list {
		out[i] = MessageAttachment{
			Id: a.ID, Kind: AttachmentKind(a.Kind), Filename: a.Filename, ContentType: a.ContentType, Size: a.Size,
			Status: MessageAttachmentStatus(a.Status),
		}
		if a.FailureReason != "" {
			r := MessageAttachmentFailureReason(a.FailureReason)
			out[i].FailureReason = &r
		}
	}
	return &out
}

func toLocation(l *domain.Location) *MessageLocation {
	if l == nil {
		return nil
	}
	return &MessageLocation{Latitude: l.Latitude, Longitude: l.Longitude, Name: nonEmpty(l.Name), Address: nonEmpty(l.Address)}
}

// ListConversationMessages implements GET /api/v1/conversations/{id}/messages.
func (s *Server) ListConversationMessages(ctx context.Context, req ListConversationMessagesRequestObject) (ListConversationMessagesResponseObject, error) {
	var before int64
	if req.Params.BeforeSeq != nil {
		before = *req.Params.BeforeSeq
	}
	limit := 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	list, more, err := s.uc.Messages(ctx, req.Id, before, limit)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListConversationMessages200JSONResponse{Items: make([]Message, len(list)), HasMore: more}
	for i, m := range list {
		out.Items[i] = toMessage(m)
	}
	return out, nil
}

// SendConversationMessage implements POST /api/v1/conversations/{id}/messages.
func (s *Server) SendConversationMessage(ctx context.Context, req SendConversationMessageRequestObject) (SendConversationMessageResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	in := app.SendInput{
		Kind: domain.MessageKind(req.Body.Kind), Body: deref(req.Body.Body), ClientMessageID: req.Body.ClientMessageId,
		LastSeenSeq: req.Body.LastSeenSeq, ReplyTo: req.Body.ReplyToMessageId, Options: fromOptions(req.Body.Options),
	}
	if req.Body.Format != nil {
		in.Format = domain.BodyFormat(*req.Body.Format)
	}
	if req.Body.AttachmentIds != nil {
		in.AttachmentIDs = *req.Body.AttachmentIds
	}
	if req.Body.MentionIds != nil {
		in.MentionIDs = *req.Body.MentionIds
	}
	if e := req.Body.Email; e != nil {
		in.Email = &app.EmailInput{Subject: e.Subject, QuotePrevious: e.QuotePrevious}
		if e.Cc != nil {
			in.Email.Cc = append([]string{}, *e.Cc...)
		}
		if e.Bcc != nil {
			in.Email.Bcc = append([]string{}, *e.Bcc...)
		}
	}
	if req.Body.Kind == SendMessageRequestKindTemplate {
		// A template is a message whose text comes from the provider.
		t := req.Body.Template
		if t == nil {
			return nil, ToHTTP(domain.ErrInvalidMessage)
		}
		in.Kind, in.Body = domain.KindMessage, ""
		in.Template = &domain.TemplateRequest{Name: t.Name, Language: t.Language}
		if t.Variables != nil {
			in.Template.Variables = *t.Variables
		}
	}
	m, created, err := s.uc.Send(ctx, req.Id, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	if created {
		return SendConversationMessage201JSONResponse(toMessage(m)), nil
	}
	return SendConversationMessage200JSONResponse(toMessage(m)), nil
}

// GetConversationMessageEmail implements GET /api/v1/conversations/{id}/messages/{message_id}/email.
func (s *Server) GetConversationMessageEmail(ctx context.Context, req GetConversationMessageEmailRequestObject) (GetConversationMessageEmailResponseObject, error) {
	html, remote, err := s.uc.EmailHTML(ctx, req.Id, req.MessageId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetConversationMessageEmail200JSONResponse{Html: html, HasRemoteImages: remote}, nil
}

// SetConversationMessageReaction implements PUT /api/v1/conversations/{id}/messages/{message_id}/reaction.
func (s *Server) SetConversationMessageReaction(ctx context.Context, req SetConversationMessageReactionRequestObject) (SetConversationMessageReactionResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	rs, err := s.uc.React(ctx, req.Id, req.MessageId, req.Body.Emoji)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationMessageReaction200JSONResponse{Reactions: ReactionsOut(rs)}, nil
}

// ReplyCommentPublicly implements POST .../messages/{message_id}/public-reply (spec 0061).
func (s *Server) ReplyCommentPublicly(ctx context.Context, req ReplyCommentPubliclyRequestObject) (ReplyCommentPubliclyResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	m, created, err := s.uc.ReplyComment(ctx, req.Id, req.MessageId, app.CommentReplyInput{
		Kind: domain.CommentReplyPublic, Body: req.Body.Body, ClientMessageID: req.Body.ClientMessageId})
	if err != nil {
		return nil, ToHTTP(err)
	}
	if created {
		return ReplyCommentPublicly201JSONResponse(toMessage(m)), nil
	}
	return ReplyCommentPublicly200JSONResponse(toMessage(m)), nil
}

// ReplyCommentPrivately implements POST .../messages/{message_id}/private-reply (spec 0061).
func (s *Server) ReplyCommentPrivately(ctx context.Context, req ReplyCommentPrivatelyRequestObject) (ReplyCommentPrivatelyResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	m, created, err := s.uc.ReplyComment(ctx, req.Id, req.MessageId, app.CommentReplyInput{
		Kind: domain.CommentReplyPrivate, Body: req.Body.Body, ClientMessageID: req.Body.ClientMessageId})
	if err != nil {
		return nil, ToHTTP(err)
	}
	if created {
		return ReplyCommentPrivately201JSONResponse(toMessage(m)), nil
	}
	return ReplyCommentPrivately200JSONResponse(toMessage(m)), nil
}

// SetCommentHidden implements PUT .../messages/{message_id}/hidden (spec 0061).
func (s *Server) SetCommentHidden(ctx context.Context, req SetCommentHiddenRequestObject) (SetCommentHiddenResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	m, err := s.uc.SetCommentHidden(ctx, req.Id, req.MessageId, req.Body.Hidden)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetCommentHidden200JSONResponse(toMessage(m)), nil
}

// EditConversationMessage implements PATCH /api/v1/conversations/{id}/messages/{message_id} (spec 0055).
func (s *Server) EditConversationMessage(ctx context.Context, req EditConversationMessageRequestObject) (EditConversationMessageResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	in := app.EditInput{Body: req.Body.Body, Version: req.Body.EditVersion}
	if req.Body.Format != nil {
		in.Format = domain.BodyFormat(*req.Body.Format)
	}
	m, err := s.uc.EditMessage(ctx, req.Id, req.MessageId, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return EditConversationMessage200JSONResponse(toMessage(m)), nil
}

// DeleteConversationMessage implements DELETE /api/v1/conversations/{id}/messages/{message_id} (spec 0055).
func (s *Server) DeleteConversationMessage(ctx context.Context, req DeleteConversationMessageRequestObject) (DeleteConversationMessageResponseObject, error) {
	if err := s.uc.DeleteMessage(ctx, req.Id, req.MessageId); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteConversationMessage204Response{}, nil
}

// RedactConversationMessage implements POST .../messages/{message_id}/redact (spec 0066 §4.5).
func (s *Server) RedactConversationMessage(ctx context.Context, req RedactConversationMessageRequestObject) (RedactConversationMessageResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	var in app.RedactInput
	if req.Body.AllText != nil {
		in.All = *req.Body.AllText
	}
	if req.Body.Ranges != nil {
		for _, r := range *req.Body.Ranges {
			in.Ranges = append(in.Ranges, domain.TextRange{Start: r.Start, End: r.End})
		}
	}
	if req.Body.AttachmentIds != nil {
		in.Files = *req.Body.AttachmentIds
	}
	m, err := s.uc.RedactMessage(ctx, req.Id, req.MessageId, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RedactConversationMessage200JSONResponse(toMessage(m)), nil
}

// ListConversationMessageVersions implements GET .../messages/{message_id}/versions (spec 0055).
func (s *Server) ListConversationMessageVersions(ctx context.Context, req ListConversationMessageVersionsRequestObject) (ListConversationMessageVersionsResponseObject, error) {
	list, err := s.uc.Versions(ctx, req.Id, req.MessageId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListConversationMessageVersions200JSONResponse{Items: make([]MessageVersion, len(list))}
	for i, v := range list {
		out.Items[i] = MessageVersion{Id: v.ID, Body: v.Body, Format: BodyFormat(v.Format.OrText()), Retracted: v.Retracted, CreatedAt: v.CreatedAt}
	}
	return out, nil
}

// ClaimConversation implements POST /api/v1/conversations/{id}/claim.
func (s *Server) ClaimConversation(ctx context.Context, req ClaimConversationRequestObject) (ClaimConversationResponseObject, error) {
	v, err := s.uc.Claim(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ClaimConversation200JSONResponse{Body: toConversation(v), Headers: ClaimConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// StopConversationAssistant implements POST /api/v1/conversations/{id}/assistant/stop (spec 0048).
func (s *Server) StopConversationAssistant(ctx context.Context, req StopConversationAssistantRequestObject) (StopConversationAssistantResponseObject, error) {
	v, err := s.uc.StopAssistant(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StopConversationAssistant200JSONResponse{Body: toConversation(v), Headers: StopConversationAssistant200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// StopConversationFlow implements POST /api/v1/conversations/{id}/flow/stop (spec 0063).
func (s *Server) StopConversationFlow(ctx context.Context, req StopConversationFlowRequestObject) (StopConversationFlowResponseObject, error) {
	v, err := s.uc.StopFlow(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StopConversationFlow200JSONResponse{Body: toConversation(v), Headers: StopConversationFlow200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// AssignConversation implements PUT /api/v1/conversations/{id}/assignee.
func (s *Server) AssignConversation(ctx context.Context, req AssignConversationRequestObject) (AssignConversationResponseObject, error) {
	version, herr := ifMatchVersion(req.Params.IfMatch)
	if herr != nil {
		return nil, herr
	}
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	target := uuid.Nil
	if req.Body.UserId != nil {
		target = *req.Body.UserId
	}
	v, err := s.uc.Assign(ctx, req.Id, target, version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AssignConversation200JSONResponse{Body: toConversation(v), Headers: AssignConversation200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SetConversationTeam implements PUT /api/v1/conversations/{id}/team (spec 0019). A null
// team_id takes the conversation out of its team.
func (s *Server) SetConversationTeam(ctx context.Context, req SetConversationTeamRequestObject) (SetConversationTeamResponseObject, error) {
	version, herr := ifMatchVersion(req.Params.IfMatch)
	if herr != nil {
		return nil, herr
	}
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	team := uuid.Nil
	if req.Body.TeamId != nil {
		team = *req.Body.TeamId
	}
	v, err := s.uc.SetTeam(ctx, req.Id, team, version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationTeam200JSONResponse{Body: toConversation(v), Headers: SetConversationTeam200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SetConversationPriority implements PUT /api/v1/conversations/{id}/priority.
func (s *Server) SetConversationPriority(ctx context.Context, req SetConversationPriorityRequestObject) (SetConversationPriorityResponseObject, error) {
	version, herr := ifMatchVersion(req.Params.IfMatch)
	if herr != nil {
		return nil, herr
	}
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	v, err := s.uc.SetPriority(ctx, req.Id, domain.Priority(req.Body.Priority), version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationPriority200JSONResponse{Body: toConversation(v), Headers: SetConversationPriority200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SetConversationTags implements PUT /api/v1/conversations/{id}/tags.
func (s *Server) SetConversationTags(ctx context.Context, req SetConversationTagsRequestObject) (SetConversationTagsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	v, err := s.uc.SetTags(ctx, req.Id, req.Body.Tags)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationTags200JSONResponse(toConversation(v)), nil
}

// SetConversationAttributes implements PATCH /api/v1/conversations/{id}/attributes.
func (s *Server) SetConversationAttributes(ctx context.Context, req SetConversationAttributesRequestObject) (SetConversationAttributesResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.BadRequest("A JSON body is required.")
	}
	var set map[string]any
	var unset []string
	if req.Body.Set != nil {
		set = *req.Body.Set
	}
	if req.Body.Unset != nil {
		unset = *req.Body.Unset
	}
	r, err := customattrs.RequestFrom(set, unset)
	if err != nil {
		return nil, ToHTTP(err)
	}
	v, err := s.uc.SetAttributes(ctx, req.Id, r)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetConversationAttributes200JSONResponse(toConversation(v)), nil
}

// ListConversationTags implements GET /api/v1/conversations/tags.
func (s *Server) ListConversationTags(ctx context.Context, _ ListConversationTagsRequestObject) (ListConversationTagsResponseObject, error) {
	uses, err := s.uc.TagSuggestions(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := TagList{Items: make([]TagUse, len(uses))}
	for i, u := range uses {
		out.Items[i] = TagUse{Tag: u.Tag, Uses: u.Uses}
	}
	return ListConversationTags200JSONResponse(out), nil
}

// ListContactChannels implements GET /api/v1/conversations/channels (spec 0065).
func (s *Server) ListContactChannels(ctx context.Context, req ListContactChannelsRequestObject) (ListContactChannelsResponseObject, error) {
	cs, err := s.uc.ContactChannels(ctx, req.Params.ContactId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactChannels200JSONResponse{}
	for _, c := range cs {
		out.Items = append(out.Items, struct {
			Channel string `json:"channel"`
			Count   int64  `json:"count"`
		}{Channel: c.Channel, Count: c.Count})
	}
	if out.Items == nil {
		out.Items = []struct {
			Channel string `json:"channel"`
			Count   int64  `json:"count"`
		}{}
	}
	return out, nil
}
