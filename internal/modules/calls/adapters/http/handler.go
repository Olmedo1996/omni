package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/calls/app"
	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Server implements the routes of the contract with the use cases.
type Server struct{ uc *app.Service }

// NewServer builds the server.
func NewServer(uc *app.Service) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

var errCursor = errors.New("calls: invalid cursor")

// ToHTTP maps the module's errors to problems.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, 0, len(ve.Fields))
		for _, f := range ve.Fields {
			fields = append(fields, httpx.FieldError{Field: f.Field, Code: f.Code})
		}
		return httpx.Validation(fields...)
	case errors.Is(err, errCursor):
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not of this list.")
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, ""},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "It changed since you read it."},
		{domain.ErrTaken, http.StatusConflict, "call_taken", "Another agent answered the call."},
		{domain.ErrEnded, http.StatusConflict, "call_ended", "The call already ended."},
		{domain.ErrAgentBusy, http.StatusConflict, "agent_busy", "You are in another call."},
		{domain.ErrNotYours, http.StatusConflict, "not_your_call", "Another agent is in this call."},
		{domain.ErrInvalidSDP, http.StatusUnprocessableEntity, "invalid_sdp", "The browser's answer is not a session description."},
		{domain.ErrProviderFailed, http.StatusBadGateway, "provider_failed", "WhatsApp did not connect the call."},
		{domain.ErrProviderRejected, http.StatusUnprocessableEntity, "provider_rejected", "WhatsApp refused it."},
		{domain.ErrNotWhatsApp, http.StatusUnprocessableEntity, "not_whatsapp", "Only WhatsApp inboxes take calls."},
		{domain.ErrCallsOff, http.StatusUnprocessableEntity, "calls_off", "The inbox does not take calls."},
		{domain.ErrNoAddress, http.StatusUnprocessableEntity, "no_whatsapp_number", "The contact has no WhatsApp number in this inbox."},
		{domain.ErrPermissionNeeded, http.StatusConflict, "call_permission_needed", "The customer has not allowed calls."},
		{domain.ErrRecentlyAsked, http.StatusConflict, "permission_recently_requested", "The customer was asked less than a day ago."},
		{domain.ErrNotRecorded, http.StatusConflict, "not_recorded", "This call is not being recorded."},
		{domain.ErrRecordingType, http.StatusUnprocessableEntity, "recording_type", "omni does not keep recordings in this format."},
		{domain.ErrRecordingTooLarge, http.StatusUnprocessableEntity, "recording_too_large", "The recording is too large."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func callOut(v app.View) Call {
	c := Call{
		Id: v.ID, InboxId: v.InboxID, InboxName: v.InboxName, ConversationId: v.ConversationID,
		ConversationNumber: v.ConversationNumber, ContactId: v.ContactID, ContactName: v.ContactName,
		Direction: CallDirection(v.Direction), Status: CallStatus(v.Status), AcceptedBy: v.AcceptedBy,
		RingsForMe: v.RingsForMe, RingingAt: v.RingingAt, AnsweredAt: v.AnsweredAt, EndedAt: v.EndedAt,
		DurationSeconds: v.Duration, StartedBy: v.StartedBy, Record: &v.Record,
	}
	if v.Recording != "" {
		r := CallRecording(v.Recording)
		c.Recording = &r
	}
	if v.Reason != "" {
		r := CallReason(v.Reason)
		c.Reason = &r
	}
	if v.SDPOffer != "" {
		o := v.SDPOffer
		c.SdpOffer = &o
	}
	if v.SDPAnswer != "" {
		a := v.SDPAnswer
		c.SdpAnswer = &a
	}
	return c
}

func permissionOut(v app.PermissionView) CallPermission {
	return CallPermission{Enabled: v.Enabled, Status: CallPermissionStatus(v.Status), ExpiresAt: v.ExpiresAt,
		RequestedAt: v.RequestedAt, RequestedBy: v.RequestedBy, CanRequest: v.CanRequest, CanCall: v.CanCall}
}

// SaveCallRecordingPart implements StrictServerInterface.
func (s *Server) SaveCallRecordingPart(ctx context.Context, req SaveCallRecordingPartRequestObject) (SaveCallRecordingPartResponseObject, error) {
	data, err := io.ReadAll(io.LimitReader(req.Body, domain.MaxPartBytes+1))
	if err != nil {
		return nil, httpx.Validation(httpx.FieldError{Field: "body", Code: "invalid"})
	}
	if err := s.uc.SaveRecordingPart(ctx, req.Id, req.N, string(req.Params.Type), data); err != nil {
		return nil, ToHTTP(err)
	}
	return SaveCallRecordingPart204Response{}, nil
}

// FinishCallRecording implements StrictServerInterface.
func (s *Server) FinishCallRecording(ctx context.Context, req FinishCallRecordingRequestObject) (FinishCallRecordingResponseObject, error) {
	if err := s.uc.FinishRecording(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return FinishCallRecording202Response{}, nil
}

// StartCall implements StrictServerInterface.
func (s *Server) StartCall(ctx context.Context, req StartCallRequestObject) (StartCallResponseObject, error) {
	v, err := s.uc.Start(ctx, req.Id, req.Body.SdpOffer)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StartCall201JSONResponse(callOut(v)), nil
}

// GetCallPermission implements StrictServerInterface.
func (s *Server) GetCallPermission(ctx context.Context, req GetCallPermissionRequestObject) (GetCallPermissionResponseObject, error) {
	v, err := s.uc.Permission(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetCallPermission200JSONResponse(permissionOut(v)), nil
}

// RequestCallPermission implements StrictServerInterface.
func (s *Server) RequestCallPermission(ctx context.Context, req RequestCallPermissionRequestObject) (RequestCallPermissionResponseObject, error) {
	v, err := s.uc.RequestPermission(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RequestCallPermission202JSONResponse(permissionOut(v)), nil
}

func callsOut(vs []app.View) []Call {
	out := make([]Call, 0, len(vs))
	for _, v := range vs {
		out = append(out, callOut(v))
	}
	return out
}

type cursor struct {
	At time.Time `json:"a"`
	ID uuid.UUID `json:"i"`
}

func cursorOut(c app.Cursor) string {
	b, _ := json.Marshal(cursor{At: c.At, ID: c.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func cursorIn(s string) (app.Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return app.Cursor{}, errCursor
	}
	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == uuid.Nil || c.At.IsZero() {
		return app.Cursor{}, errCursor
	}
	return app.Cursor{At: c.At, ID: c.ID}, nil
}

var listStatuses = map[string]domain.Status{}

func init() {
	for _, s := range []domain.Status{domain.StatusRinging, domain.StatusInProgress, domain.StatusCompleted,
		domain.StatusMissed, domain.StatusRejected, domain.StatusFailed, domain.StatusNoAnswer} {
		listStatuses[string(s)] = s
	}
}

// ListCalls implements StrictServerInterface.
func (s *Server) ListCalls(ctx context.Context, req ListCallsRequestObject) (ListCallsResponseObject, error) {
	p := req.Params
	f := app.Filter{Inbox: p.InboxId, Agent: p.AgentId, Conversation: p.ConversationId, Limit: 50}
	if p.Limit != nil {
		f.Limit = *p.Limit
	}
	if p.Direction != nil {
		f.Direction = string(*p.Direction)
	}
	if p.Status != nil && *p.Status != "" {
		for _, raw := range strings.Split(*p.Status, ",") {
			st, ok := listStatuses[strings.TrimSpace(raw)]
			if !ok {
				return nil, httpx.Validation(httpx.FieldError{Field: "status", Code: "invalid"})
			}
			f.Statuses = append(f.Statuses, st)
		}
	}
	if p.Cursor != nil && *p.Cursor != "" {
		c, err := cursorIn(*p.Cursor)
		if err != nil {
			return nil, ToHTTP(err)
		}
		f.AfterAt, f.AfterID = &c.At, &c.ID
	}
	page, err := s.uc.List(ctx, f)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := CallList{Items: callsOut(page.Items)}
	if page.Next != nil {
		c := cursorOut(*page.Next)
		out.NextCursor = &c
	}
	return ListCalls200JSONResponse(out), nil
}

// ListLiveCalls implements StrictServerInterface.
func (s *Server) ListLiveCalls(ctx context.Context, _ ListLiveCallsRequestObject) (ListLiveCallsResponseObject, error) {
	vs, err := s.uc.Live(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListLiveCalls200JSONResponse(CallLiveList{Items: callsOut(vs)}), nil
}

// GetCall implements StrictServerInterface.
func (s *Server) GetCall(ctx context.Context, req GetCallRequestObject) (GetCallResponseObject, error) {
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetCall200JSONResponse(callOut(v)), nil
}

// AcceptCall implements StrictServerInterface.
func (s *Server) AcceptCall(ctx context.Context, req AcceptCallRequestObject) (AcceptCallResponseObject, error) {
	v, err := s.uc.Accept(ctx, req.Id, req.Body.SdpAnswer)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AcceptCall200JSONResponse(callOut(v)), nil
}

// RejectCall implements StrictServerInterface.
func (s *Server) RejectCall(ctx context.Context, req RejectCallRequestObject) (RejectCallResponseObject, error) {
	if err := s.uc.Reject(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return RejectCall204Response{}, nil
}

// EndCall implements StrictServerInterface.
func (s *Server) EndCall(ctx context.Context, req EndCallRequestObject) (EndCallResponseObject, error) {
	if err := s.uc.End(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return EndCall204Response{}, nil
}

func settingsOut(st domain.Settings) InboxCallSettings {
	return InboxCallSettings{Enabled: st.Enabled, MissedMessage: st.MissedMessage, UseInboxHours: st.UseInboxHours,
		CallbackPermission: st.CallbackPermission, PermissionText: st.PermissionText, Record: st.Record,
		Transcribe: st.Transcribe, Version: st.Version}
}

// GetInboxCallSettings implements StrictServerInterface.
func (s *Server) GetInboxCallSettings(ctx context.Context, req GetInboxCallSettingsRequestObject) (GetInboxCallSettingsResponseObject, error) {
	st, err := s.uc.Settings(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetInboxCallSettings200JSONResponse(settingsOut(st)), nil
}

// PutInboxCallSettings implements StrictServerInterface.
func (s *Server) PutInboxCallSettings(ctx context.Context, req PutInboxCallSettingsRequestObject) (PutInboxCallSettingsResponseObject, error) {
	b := req.Body
	next := domain.Settings{InboxID: req.Id, Enabled: b.Enabled, MissedMessage: b.MissedMessage, UseInboxHours: b.UseInboxHours,
		CallbackPermission: b.CallbackPermission, PermissionText: b.PermissionText, Record: b.Record, Transcribe: b.Transcribe}
	st, err := s.uc.SaveSettings(ctx, req.Id, next, b.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutInboxCallSettings200JSONResponse(settingsOut(st)), nil
}

// GetCallAvailability implements StrictServerInterface.
func (s *Server) GetCallAvailability(ctx context.Context, _ GetCallAvailabilityRequestObject) (GetCallAvailabilityResponseObject, error) {
	on, err := s.uc.Availability(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetCallAvailability200JSONResponse(CallAvailability{AcceptsCalls: on}), nil
}

// PutCallAvailability implements StrictServerInterface.
func (s *Server) PutCallAvailability(ctx context.Context, req PutCallAvailabilityRequestObject) (PutCallAvailabilityResponseObject, error) {
	on, err := s.uc.SetAvailability(ctx, req.Body.AcceptsCalls)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutCallAvailability200JSONResponse(CallAvailability{AcceptsCalls: on}), nil
}
