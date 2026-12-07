package http

import (
	"context"
	"errors"
	"net/http"
	"net/netip"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// UseCases are the tenancy use cases as the handler needs them (*app.Service).
type UseCases interface {
	ListMyTenants(ctx context.Context, a app.Actor, active uuid.UUID) (app.MyTenants, error)
	SetActiveTenant(ctx context.Context, a app.Actor, tenantID uuid.UUID) (app.ActiveTenant, error)
	CreateTenant(ctx context.Context, a app.Actor, in app.CreateTenantInput) (app.ActiveTenant, error)
}

// Server implements the generated StrictServerInterface for the tenancy tag.
//
// Errors are returned as *httpx.Error: httpx.ResponseErrorHandler writes the problem with
// instance, request_id and trace_id.
type Server struct {
	uc UseCases
}

// NewServer returns the tenancy HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// errNotImplemented answers the routes of later tasks of spec 0004.
var errNotImplemented = httpx.NewError(http.StatusNotImplemented, "not_implemented", "")

type requestInfoKey struct{}

type requestInfo struct {
	ip             netip.Addr
	acceptLanguage string
}

// RequestInfo returns a middleware that keeps the client IP (behind trusted proxies) and
// Accept-Language of each request for the handlers.
func RequestInfo(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ri := requestInfo{ip: httpx.ClientIP(r, trusted), acceptLanguage: r.Header.Get("Accept-Language")}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, ri)))
		})
	}
}

func actor(ctx context.Context) (app.Actor, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return app.Actor{}, httpx.Unauthorized()
	}
	return app.Actor{UserID: p.UserID, SessionID: p.SessionID}, nil
}

// ToHTTP translates the domain errors of the use cases; anything else is a 503 (the
// database or the password hasher).
func ToHTTP(err error) error {
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	switch {
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNoActiveTenant, http.StatusForbidden, "no_active_tenant", "Choose a company."},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Your role does not allow this."},
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrLastAdmin, http.StatusConflict, "last_admin", "The company would be left without an admin."},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone changed this. Reload."},
		{domain.ErrAlreadyMember, http.StatusConflict, "already_member", "That person is already a member."},
		{domain.ErrInvitationPending, http.StatusConflict, "invitation_pending", "That email has a pending invitation."},
		{domain.ErrInvitationNotPending, http.StatusConflict, "invitation_not_pending", "The invitation was accepted or revoked."},
		{domain.ErrInvalidToken, http.StatusBadRequest, "invalid_token", "The invitation is invalid, used, revoked or expired."},
		{domain.ErrEmailMismatch, http.StatusForbidden, "invitation_email_mismatch", "The invitation is for another email."},
		{domain.ErrAccountExists, http.StatusConflict, "account_exists", "An account with that email exists. Log in."},
		{domain.ErrTenantCreationDisabled, http.StatusForbidden, "tenant_creation_disabled", "Creating companies is disabled."},
		{domain.ErrEmailNotVerified, http.StatusForbidden, "email_not_verified", "Confirm your email first."},
		{domain.ErrInvalidSetupCode, http.StatusForbidden, "invalid_setup_code", "Wrong installation code."},
		{domain.ErrSetupDone, http.StatusConflict, "setup_done", "This installation is already configured."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

// ---- routes (filled by the tasks of spec 0004) ----

func toActiveTenant(t app.ActiveTenant) ActiveTenant {
	return ActiveTenant{Id: t.ID, Name: t.Name, Role: Role(t.Role)}
}

// CreateTenant implements POST /api/v1/tenants.
func (s *Server) CreateTenant(ctx context.Context, req CreateTenantRequestObject) (CreateTenantResponseObject, error) {
	a, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	in := app.CreateTenantInput{Name: req.Body.Name, TimeZone: req.Body.TimeZone}
	if req.Body.DefaultLocale != nil {
		l := string(*req.Body.DefaultLocale)
		in.DefaultLocale = &l
	}
	t, err := s.uc.CreateTenant(ctx, a, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateTenant201JSONResponse(toActiveTenant(t)), nil
}

// ListMyTenants implements GET /api/v1/me/tenants.
func (s *Server) ListMyTenants(ctx context.Context, _ ListMyTenantsRequestObject) (ListMyTenantsResponseObject, error) {
	a, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	var active uuid.UUID
	if m, ok := app.MemberFrom(ctx); ok {
		active = m.TenantID
	}
	got, err := s.uc.ListMyTenants(ctx, a, active)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListMyTenants200JSONResponse{Items: make([]TenantMembership, len(got.Items))}
	for i, m := range got.Items {
		out.Items[i] = TenantMembership{Id: m.TenantID, Name: m.Name, Role: Role(m.Role), LastUsedAt: m.LastUsedAt}
	}
	if got.ActiveTenantID != uuid.Nil {
		out.ActiveTenantId = &got.ActiveTenantID
	}
	return out, nil
}

// SetActiveTenant implements POST /api/v1/me/active-tenant.
func (s *Server) SetActiveTenant(ctx context.Context, req SetActiveTenantRequestObject) (SetActiveTenantResponseObject, error) {
	a, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	t, err := s.uc.SetActiveTenant(ctx, a, req.Body.TenantId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetActiveTenant200JSONResponse(toActiveTenant(t)), nil
}

// GetTenant implements GET /api/v1/tenant.
func (s *Server) GetTenant(context.Context, GetTenantRequestObject) (GetTenantResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateTenant implements PATCH /api/v1/tenant.
func (s *Server) UpdateTenant(context.Context, UpdateTenantRequestObject) (UpdateTenantResponseObject, error) {
	return nil, errNotImplemented
}

// ListMembers implements GET /api/v1/tenant/members.
func (s *Server) ListMembers(context.Context, ListMembersRequestObject) (ListMembersResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateMember implements PATCH /api/v1/tenant/members/{user_id}.
func (s *Server) UpdateMember(context.Context, UpdateMemberRequestObject) (UpdateMemberResponseObject, error) {
	return nil, errNotImplemented
}

// RemoveMember implements DELETE /api/v1/tenant/members/{user_id}.
func (s *Server) RemoveMember(context.Context, RemoveMemberRequestObject) (RemoveMemberResponseObject, error) {
	return nil, errNotImplemented
}

// LeaveTenant implements POST /api/v1/tenant/leave.
func (s *Server) LeaveTenant(context.Context, LeaveTenantRequestObject) (LeaveTenantResponseObject, error) {
	return nil, errNotImplemented
}

// ListInvitations implements GET /api/v1/tenant/invitations.
func (s *Server) ListInvitations(context.Context, ListInvitationsRequestObject) (ListInvitationsResponseObject, error) {
	return nil, errNotImplemented
}

// CreateInvitation implements POST /api/v1/tenant/invitations.
func (s *Server) CreateInvitation(context.Context, CreateInvitationRequestObject) (CreateInvitationResponseObject, error) {
	return nil, errNotImplemented
}

// ResendInvitation implements POST /api/v1/tenant/invitations/{id}/resend.
func (s *Server) ResendInvitation(context.Context, ResendInvitationRequestObject) (ResendInvitationResponseObject, error) {
	return nil, errNotImplemented
}

// RevokeInvitation implements DELETE /api/v1/tenant/invitations/{id}.
func (s *Server) RevokeInvitation(context.Context, RevokeInvitationRequestObject) (RevokeInvitationResponseObject, error) {
	return nil, errNotImplemented
}

// PreviewInvitation implements POST /api/v1/invitations/preview.
func (s *Server) PreviewInvitation(context.Context, PreviewInvitationRequestObject) (PreviewInvitationResponseObject, error) {
	return nil, errNotImplemented
}

// AcceptInvitation implements POST /api/v1/invitations/accept.
func (s *Server) AcceptInvitation(context.Context, AcceptInvitationRequestObject) (AcceptInvitationResponseObject, error) {
	return nil, errNotImplemented
}

// AcceptInvitationNew implements POST /api/v1/invitations/accept-new.
func (s *Server) AcceptInvitationNew(context.Context, AcceptInvitationNewRequestObject) (AcceptInvitationNewResponseObject, error) {
	return nil, errNotImplemented
}

// GetSetupStatus implements GET /api/v1/setup.
func (s *Server) GetSetupStatus(context.Context, GetSetupStatusRequestObject) (GetSetupStatusResponseObject, error) {
	return nil, errNotImplemented
}

// RunSetup implements POST /api/v1/setup.
func (s *Server) RunSetup(context.Context, RunSetupRequestObject) (RunSetupResponseObject, error) {
	return nil, errNotImplemented
}
