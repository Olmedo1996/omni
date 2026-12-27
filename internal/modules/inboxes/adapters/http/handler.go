package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body (spec 0008 §7): credentials are short.
const MaxBodyBytes = 16 << 10

// UseCases are the inbox use cases as the handler needs them (*app.Service). Each one
// checks its own permission: the handler does not.
type UseCases interface {
	Providers(ctx context.Context) ([]integrations.ProviderInfo, error)
	List(ctx context.Context, includeArchived bool) ([]app.InboxView, error)
	Create(ctx context.Context, in app.CreateInput) (app.InboxView, error)
	Get(ctx context.Context, id uuid.UUID) (app.InboxView, error)
	Update(ctx context.Context, id uuid.UUID, version int32, p domain.Patch) (app.InboxView, error)
	ListMembers(ctx context.Context, inbox uuid.UUID) ([]app.MemberView, error)
	AddMembers(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) ([]app.MemberView, error)
	RemoveMember(ctx context.Context, inbox, user uuid.UUID) error
	SetMemberAutoAssign(ctx context.Context, inbox, user uuid.UUID, on bool) ([]app.MemberView, error)
	Disconnect(ctx context.Context, id uuid.UUID) error
	Reconnect(ctx context.Context, id uuid.UUID, in app.ReconnectInput) (app.InboxView, error)
	Archive(ctx context.Context, id uuid.UUID) error
	ReplaceCredentials(ctx context.Context, id uuid.UUID, credentials map[string]string) (app.InboxView, error)
	RegisterWebhook(ctx context.Context, id uuid.UUID) (app.InboxView, error)
	Templates(ctx context.Context, id uuid.UUID, cursor string) (app.TemplatePage, error)
	Health(ctx context.Context, id uuid.UUID) (app.HealthView, error)
	CheckHealth(ctx context.Context, id uuid.UUID) error
	RotateWebhookToken(ctx context.Context, id uuid.UUID) (app.Rotation, error)
	OAuthProviders(ctx context.Context) ([]string, error)
	StartOAuth(ctx context.Context, provider string, inbox *uuid.UUID) (string, error)
	FinishOAuth(ctx context.Context, provider string, in app.OAuthCallback) (app.OAuthOutcome, error)
}

// Server implements the generated StrictServerInterface for the inboxes tag.
//
// Errors are returned as *httpx.Error: httpx.ResponseErrorHandler writes the problem with
// instance, request_id and trace_id. Errors from Authorize already are *httpx.Error.
type Server struct{ uc UseCases }

// NewServer returns the inboxes HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
// Anything else is a 503: the database or a dependency. The text of the provider is never
// here (integrations cuts it down), so nothing about the account can leak.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	var already *domain.AlreadyConnectedError
	var soon *domain.CheckTooSoonError
	switch {
	case errors.As(err, &soon):
		e := httpx.NewError(http.StatusTooManyRequests, "check_too_soon", "The connection was checked less than a minute ago.")
		e.RetryAfter = soon.RetryAfter
		return e
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	case errors.As(err, &already):
		e := httpx.NewError(http.StatusConflict, "already_connected", "This account is already connected to an inbox of your company.")
		e.Meta = map[string]string{"inbox_id": already.InboxID.String()}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrNameTaken, http.StatusConflict, "inbox_name_taken", "Another inbox already has that name."},
		{domain.ErrArchived, http.StatusConflict, "inbox_archived", "The inbox is archived."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone changed this. Reload."},
		{domain.ErrAlreadyActive, http.StatusConflict, "already_active", "The inbox is already connected."},
		// A fixed body: it never says whose the account is.
		{domain.ErrExternalIDInUse, http.StatusConflict, "external_id_in_use", "This account is already in use."},
		{domain.ErrInvalidMember, http.StatusUnprocessableEntity, "invalid_member", "A person is not a member of the company."},
		{domain.ErrLimitReached, http.StatusUnprocessableEntity, "inbox_limit_reached", "The company reached the limit of inboxes."},
		{domain.ErrCredentialsRejected, http.StatusUnprocessableEntity, "credentials_rejected", "The provider rejected the credentials."},
		{domain.ErrPhoneNotInAccount, http.StatusUnprocessableEntity, "phone_not_in_business_account", "The phone number is not in that business account."},
		{domain.ErrMissingPermission, http.StatusUnprocessableEntity, "credentials_missing_permission", "The token is missing a permission the channel needs."},
		{domain.ErrEmailIMAPLogin, http.StatusUnprocessableEntity, "email_imap_login_failed", "The incoming mail server (IMAP) refused the user or password."},
		{domain.ErrEmailSMTPLogin, http.StatusUnprocessableEntity, "email_smtp_login_failed", "The outgoing mail server (SMTP) refused the user or password."},
		{domain.ErrEmailUnreachable, http.StatusUnprocessableEntity, "email_server_unreachable", "The mail server could not be reached. Check the host and port."},
		{domain.ErrEmailPrivateNetwork, http.StatusUnprocessableEntity, "email_private_network", "The mail server is in a private network."},
		{domain.ErrEmailInsecure, http.StatusUnprocessableEntity, "email_insecure_connection", "The mail server needs SSL/TLS or STARTTLS."},
		{domain.ErrExternalIDMismatch, http.StatusUnprocessableEntity, "external_id_mismatch", "That is not the account of this inbox."},
		{domain.ErrUnknownProvider, http.StatusUnprocessableEntity, "unknown_provider", "That channel is not available."},
		{domain.ErrProviderUnavailable, http.StatusServiceUnavailable, "provider_unavailable", "The channel could not be reached. Try again."},
		{domain.ErrNotConnected, http.StatusConflict, "not_connected", "The inbox is disconnected. Reconnect it first."},
		{domain.ErrCapabilityUnsupported, http.StatusConflict, "capability_unsupported", "This channel does not support it."},
		{domain.ErrCredentialsInvalid, http.StatusConflict, "credentials_invalid", "The channel rejected the credentials. Update them in the inbox settings."},
		{domain.ErrStaleConnection, http.StatusConflict, "stale_connection", "The connection changed meanwhile. Reload."},
		{domain.ErrNotOAuthInbox, http.StatusUnprocessableEntity, "not_oauth_inbox", "This inbox is not a mailbox connected with that provider."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

// ---- conversions ----

func toConnection(c app.ConnectionView) Connection {
	out := Connection{Provider: c.Provider, Status: ConnectionStatus(c.Status)}
	if c.CredentialsState != "" {
		st := ConnectionCredentialsState(c.CredentialsState)
		out.CredentialsState = &st
	}
	if a := c.Admin; a != nil {
		cfg := a.Config
		if cfg == nil {
			cfg = map[string]string{}
		}
		out.ExternalId, out.Config, out.CredentialsSet = &a.ExternalID, &cfg, &a.CredentialsSet
		out.ConnectedAt, out.DisconnectedAt, out.WebhookUrl = a.ConnectedAt, a.DisconnectedAt, a.WebhookURL
		out.VerifyToken = a.VerifyToken
		if w := a.Webhook; w != nil {
			out.WebhookRegistration = toRegistration(*w)
		}
	}
	return out
}

func toRegistration(w integrations.WebhookRegistration) *WebhookRegistration {
	reg := WebhookRegistration{State: Pending, At: w.At}
	if w.State != "" {
		reg.State = WebhookRegistrationState(w.State)
	}
	if w.Code != "" {
		code := WebhookRegistrationCode(w.Code)
		reg.Code = &code
	}
	return &reg
}

func toInbox(v app.InboxView) Inbox {
	var hs *HealthState
	if v.HealthState != "" {
		st := HealthState(v.HealthState)
		hs = &st
	}
	return Inbox{
		HealthState: hs, SilenceAlertHours: v.SilenceAlertHours,
		Id: v.ID, Name: v.Name, ReplyPolicy: ReplyPolicy(v.ReplyPolicy), ReopenWindowDays: v.ReopenWindowDays,
		SenderNameStyle: SenderNameStyle(v.SenderNameStyle), BusinessName: v.BusinessName, Version: int(v.Version),
		Archived: v.Archived(), MemberCount: v.MemberCount, MyAccess: InboxMyAccess(v.MyAccess),
		Connection: toConnection(v.Connection), CreatedAt: v.CreatedAt,
		AutoAssign: v.AutoAssign, AutoAssignMaxPerAgent: v.AutoAssignMax,
		IncomingFileKinds: fileKinds(v.IncomingFileKinds), HumanAgentTag: &v.HumanAgentTag, CommentsEnabled: &v.CommentsEnabled,
	}
}

func fileKinds(in []string) []FileKind {
	out := make([]FileKind, len(in))
	for i, k := range in {
		out[i] = FileKind(k)
	}
	return out
}

func toMembers(ms []app.MemberView) InboxMemberList {
	out := InboxMemberList{Items: make([]InboxMember, len(ms))}
	for i, m := range ms {
		out.Items[i] = InboxMember{UserId: m.UserID, DisplayName: m.DisplayName, Email: m.Email, Role: Role(m.Role), JoinedAt: m.JoinedAt, AutoAssign: m.AutoAssign}
	}
	return out
}

func policyPtr(p *ReplyPolicy) *domain.ReplyPolicy {
	if p == nil {
		return nil
	}
	v := domain.ReplyPolicy(*p)
	return &v
}

func stylePtr(s *SenderNameStyle) *domain.SenderNameStyle {
	if s == nil {
		return nil
	}
	v := domain.SenderNameStyle(*s)
	return &v
}

func stringMap(m *StringMap) map[string]string {
	if m == nil {
		return nil
	}
	return map[string]string(*m)
}

// ---- routes ----

// ListProviders implements GET /api/v1/providers.
func (s *Server) ListProviders(ctx context.Context, _ ListProvidersRequestObject) (ListProvidersResponseObject, error) {
	ps, err := s.uc.Providers(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListProviders200JSONResponse{Items: make([]Provider, len(ps))}
	for i, p := range ps {
		fs := make([]ProviderField, len(p.Fields))
		for j, f := range p.Fields {
			fs[j] = ProviderField{Key: f.Key, Kind: ProviderFieldKind(f.Kind), Required: f.Required}
			if f.Generated {
				generated := true
				fs[j].Generated = &generated
			}
		}
		c := p.Capabilities
		out.Items[i] = Provider{Key: p.Key, Fields: fs, Capabilities: ProviderCapabilities{
			ReplyWindowHours: int(c.ReplyWindow.Hours()), Templates: c.Templates,
			WebhookVerification: c.WebhookVerification, WebhookRegistration: c.WebhookRegistration, MaxTextLength: c.MaxTextLength,
		}}
		if c.Email {
			out.Items[i].Capabilities.Email = &c.Email
		}
		if h := int(c.HumanAgentWindow.Hours()); h > 0 {
			out.Items[i].Capabilities.HumanAgentWindowHours = &h
		}
		if c.Options {
			out.Items[i].Capabilities.Options = &c.Options
		}
		if c.Comments {
			out.Items[i].Capabilities.Comments = &c.Comments
		}
	}
	return out, nil
}

// ListInboxes implements GET /api/v1/inboxes.
func (s *Server) ListInboxes(ctx context.Context, req ListInboxesRequestObject) (ListInboxesResponseObject, error) {
	include := req.Params.IncludeArchived != nil && *req.Params.IncludeArchived
	vs, err := s.uc.List(ctx, include)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListInboxes200JSONResponse{Items: make([]Inbox, len(vs))}
	for i, v := range vs {
		out.Items[i] = toInbox(v)
	}
	return out, nil
}

// CreateInbox implements POST /api/v1/inboxes.
func (s *Server) CreateInbox(ctx context.Context, req CreateInboxRequestObject) (CreateInboxResponseObject, error) {
	b := req.Body
	if b == nil {
		return nil, badBody()
	}
	in := app.CreateInput{
		Provider: b.Provider, Config: stringMap(b.Config), Credentials: map[string]string(b.Credentials), Name: b.Name,
		ReplyPolicy: policyPtr(b.ReplyPolicy), ReopenWindowDays: b.ReopenWindowDays,
		SenderNameStyle: stylePtr(b.SenderNameStyle), BusinessName: b.BusinessName,
	}
	if b.MemberIds != nil {
		in.MemberIDs = *b.MemberIds
	}
	v, err := s.uc.Create(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateInbox201JSONResponse(toInbox(v)), nil
}

// GetInbox implements GET /api/v1/inboxes/{id}.
func (s *Server) GetInbox(ctx context.Context, req GetInboxRequestObject) (GetInboxResponseObject, error) {
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetInbox200JSONResponse(toInbox(v)), nil
}

// UpdateInbox implements PATCH /api/v1/inboxes/{id}.
func (s *Server) UpdateInbox(ctx context.Context, req UpdateInboxRequestObject) (UpdateInboxResponseObject, error) {
	b := req.Body
	if b == nil {
		return nil, badBody()
	}
	if b.Version < 1 || b.Version > 1<<31-1 {
		return nil, ToHTTP(domain.ErrVersionConflict)
	}
	v, err := s.uc.Update(ctx, req.Id, int32(b.Version), domain.Patch{ //nolint:gosec // range checked above
		Name: b.Name, ReplyPolicy: policyPtr(b.ReplyPolicy), ReopenWindowDays: b.ReopenWindowDays,
		SenderNameStyle: stylePtr(b.SenderNameStyle), BusinessName: b.BusinessName,
		SilenceAlertHours: b.SilenceAlertHours,
		AutoAssign:        b.AutoAssign, AutoAssignMax: b.AutoAssignMaxPerAgent,
		IncomingFileKinds: b.IncomingFileKinds, HumanAgentTag: b.HumanAgentTag, CommentsEnabled: b.CommentsEnabled,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateInbox200JSONResponse(toInbox(v)), nil
}

// ListInboxMembers implements GET /api/v1/inboxes/{id}/members.
func (s *Server) ListInboxMembers(ctx context.Context, req ListInboxMembersRequestObject) (ListInboxMembersResponseObject, error) {
	ms, err := s.uc.ListMembers(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListInboxMembers200JSONResponse(toMembers(ms)), nil
}

// AddInboxMembers implements POST /api/v1/inboxes/{id}/members.
func (s *Server) AddInboxMembers(ctx context.Context, req AddInboxMembersRequestObject) (AddInboxMembersResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	ms, err := s.uc.AddMembers(ctx, req.Id, req.Body.UserIds)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AddInboxMembers200JSONResponse(toMembers(ms)), nil
}

// RemoveInboxMember implements DELETE /api/v1/inboxes/{id}/members/{user_id}.
func (s *Server) RemoveInboxMember(ctx context.Context, req RemoveInboxMemberRequestObject) (RemoveInboxMemberResponseObject, error) {
	if err := s.uc.RemoveMember(ctx, req.Id, req.UserId); err != nil {
		return nil, ToHTTP(err)
	}
	return RemoveInboxMember204Response{}, nil
}

// UpdateInboxMember implements PATCH /api/v1/inboxes/{id}/members/{user_id} (spec 0027).
func (s *Server) UpdateInboxMember(ctx context.Context, req UpdateInboxMemberRequestObject) (UpdateInboxMemberResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	ms, err := s.uc.SetMemberAutoAssign(ctx, req.Id, req.UserId, req.Body.AutoAssign)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateInboxMember200JSONResponse(toMembers(ms)), nil
}

// DisconnectInbox implements POST /api/v1/inboxes/{id}/disconnect.
func (s *Server) DisconnectInbox(ctx context.Context, req DisconnectInboxRequestObject) (DisconnectInboxResponseObject, error) {
	if err := s.uc.Disconnect(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DisconnectInbox204Response{}, nil
}

// ReconnectInbox implements POST /api/v1/inboxes/{id}/reconnect.
func (s *Server) ReconnectInbox(ctx context.Context, req ReconnectInboxRequestObject) (ReconnectInboxResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	v, err := s.uc.Reconnect(ctx, req.Id, app.ReconnectInput{Config: stringMap(req.Body.Config), Credentials: map[string]string(req.Body.Credentials)})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ReconnectInbox200JSONResponse(toInbox(v)), nil
}

// ArchiveInbox implements POST /api/v1/inboxes/{id}/archive.
func (s *Server) ArchiveInbox(ctx context.Context, req ArchiveInboxRequestObject) (ArchiveInboxResponseObject, error) {
	if err := s.uc.Archive(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return ArchiveInbox204Response{}, nil
}

// ReplaceInboxCredentials implements PUT /api/v1/inboxes/{id}/credentials (spec 0020).
func (s *Server) ReplaceInboxCredentials(ctx context.Context, req ReplaceInboxCredentialsRequestObject) (ReplaceInboxCredentialsResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	v, err := s.uc.ReplaceCredentials(ctx, req.Id, map[string]string(req.Body.Credentials))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ReplaceInboxCredentials200JSONResponse(toInbox(v)), nil
}

// RegisterInboxWebhook implements POST /api/v1/inboxes/{id}/webhook-registration (spec 0021).
func (s *Server) RegisterInboxWebhook(ctx context.Context, req RegisterInboxWebhookRequestObject) (RegisterInboxWebhookResponseObject, error) {
	v, err := s.uc.RegisterWebhook(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RegisterInboxWebhook200JSONResponse(toInbox(v)), nil
}

// ListInboxTemplates implements GET /api/v1/inboxes/{id}/templates (spec 0020).
func (s *Server) ListInboxTemplates(ctx context.Context, req ListInboxTemplatesRequestObject) (ListInboxTemplatesResponseObject, error) {
	cursor := ""
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	p, err := s.uc.Templates(ctx, req.Id, cursor)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListInboxTemplates200JSONResponse{Items: make([]MessageTemplate, len(p.Templates))}
	for i, t := range p.Templates {
		vars := t.Variables
		if vars == nil {
			vars = []string{}
		}
		out.Items[i] = MessageTemplate{Name: t.Name, Language: t.Language, Category: t.Category, Body: t.Body, Variables: vars}
	}
	if p.Next != "" {
		out.NextCursor = &p.Next
	}
	return out, nil
}

// GetInboxHealth implements GET /api/v1/inboxes/{id}/health (spec 0023).
func (s *Server) GetInboxHealth(ctx context.Context, req GetInboxHealthRequestObject) (GetInboxHealthResponseObject, error) {
	h, err := s.uc.Health(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := InboxHealth{
		State: InboxHealthState(h.State), Active: h.Active, Checking: h.Checking,
		CheckedAt: h.CheckedAt, NextCheckAt: h.NextCheckAt, SilenceAlertHours: h.SilenceAlertHours,
		PreviousTokenValidUntil: h.PreviousTokenUntil,
		Reasons:                 make([]HealthReason, len(h.Reasons)),
		Provider:                map[string]string{},
		Receipts: HealthReceipts{Failed: h.Receipts.Failed, StalePending: h.Receipts.StalePending,
			LastReceivedAt: h.Receipts.LastReceivedAt},
	}
	if out.State == "" {
		out.State = InboxHealthState(integrations.HealthUnknown)
	}
	for i, r := range h.Reasons {
		out.Reasons[i] = HealthReason{Code: HealthReasonCode(r.Code), Since: r.Since}
	}
	for k, v := range h.Details {
		out.Provider[k] = v
	}
	return GetInboxHealth200JSONResponse(out), nil
}

// CheckInboxHealth implements POST /api/v1/inboxes/{id}/health/check (spec 0023).
func (s *Server) CheckInboxHealth(ctx context.Context, req CheckInboxHealthRequestObject) (CheckInboxHealthResponseObject, error) {
	if err := s.uc.CheckHealth(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return CheckInboxHealth202Response{}, nil
}

// RotateInboxWebhookToken implements POST /api/v1/inboxes/{id}/connection/webhook-token/rotate
// (spec 0023).
func (s *Server) RotateInboxWebhookToken(ctx context.Context, req RotateInboxWebhookTokenRequestObject) (RotateInboxWebhookTokenResponseObject, error) {
	r, err := s.uc.RotateWebhookToken(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := RotateInboxWebhookToken200JSONResponse{WebhookUrl: r.WebhookURL, VerifyToken: r.VerifyToken,
		PreviousValidUntil: r.PreviousValidUntil}
	if r.Webhook != nil {
		out.WebhookRegistration = toRegistration(*r.Webhook)
	}
	return out, nil
}

// ---- spec 0044: mailboxes connected with Google and Microsoft ----

// ListEmailOAuthProviders implements GET /api/v1/email-oauth/providers.
func (s *Server) ListEmailOAuthProviders(ctx context.Context, _ ListEmailOAuthProvidersRequestObject) (ListEmailOAuthProvidersResponseObject, error) {
	ps, err := s.uc.OAuthProviders(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListEmailOAuthProviders200JSONResponse{Providers: make([]EmailOAuthProvider, len(ps))}
	for i, p := range ps {
		out.Providers[i] = EmailOAuthProvider(p)
	}
	return out, nil
}

// StartEmailOAuth implements POST /api/v1/email-oauth/{provider}/start.
func (s *Server) StartEmailOAuth(ctx context.Context, req StartEmailOAuthRequestObject) (StartEmailOAuthResponseObject, error) {
	var inbox *uuid.UUID
	if req.Body != nil {
		inbox = req.Body.InboxId
	}
	u, err := s.uc.StartOAuth(ctx, string(req.Provider), inbox)
	if errors.Is(err, domain.ErrUnknownProvider) {
		return nil, httpx.NewError(http.StatusNotFound, "not_found", "That provider is not configured.")
	}
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StartEmailOAuth200JSONResponse{Url: u}, nil
}

// FinishEmailOAuth implements GET /api/v1/email-oauth/{provider}/callback: the browser
// always goes somewhere in the app.
func (s *Server) FinishEmailOAuth(ctx context.Context, req FinishEmailOAuthRequestObject) (FinishEmailOAuthResponseObject, error) {
	in := app.OAuthCallback{State: deref(req.Params.State), Code: deref(req.Params.Code), Error: deref(req.Params.Error)}
	o, err := s.uc.FinishOAuth(ctx, string(req.Provider), in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	loc := OAuthLocation(o)
	return FinishEmailOAuth302Response{Headers: FinishEmailOAuth302ResponseHeaders{Location: &loc}}, nil
}

// OAuthLocation is where the browser goes after a callback: the inbox, or the screen it
// started from, with the outcome in the query.
func OAuthLocation(o app.OAuthOutcome) string {
	switch {
	case o.Code == "" && o.Reconnected:
		return "/settings/inboxes/" + o.InboxID.String() + "?reconnected=1"
	case o.Code == "":
		return "/settings/inboxes/" + o.InboxID.String() + "?connected=1"
	case o.ReconnectInbox != nil:
		return "/settings/inboxes/" + o.ReconnectInbox.String() + "?oauth_error=" + o.Code
	case o.Code == "already_connected" && o.InboxID != uuid.Nil:
		return "/settings/inboxes/" + o.InboxID.String() + "?oauth_error=" + o.Code
	}
	return "/settings/inboxes/new?channel=email&oauth_error=" + o.Code
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
