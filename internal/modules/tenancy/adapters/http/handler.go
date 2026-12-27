package http

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	GetTenant(ctx context.Context) (app.TenantView, error)
	UpdateTenant(ctx context.Context, ch domain.SettingsChange, version int32) (app.TenantView, error)
	GetAppearance(ctx context.Context) (app.Appearance, error)
	UpdateAppearance(ctx context.Context, a domain.Appearance, version int32) (app.Appearance, error)
	Image(ctx context.Context, kind string) ([]byte, string, error)
	SetImage(ctx context.Context, kind string, data []byte) (app.Appearance, error)
	ListMembers(ctx context.Context) ([]app.MemberView, error)
	ChangeRole(ctx context.Context, target uuid.UUID, role domain.Role) (app.MemberView, error)
	SetMemberCustomRole(ctx context.Context, target, roleID uuid.UUID) (app.MemberView, error)
	ListCustomRoles(ctx context.Context) ([]app.CustomRole, error)
	CreateCustomRole(ctx context.Context, r domain.CustomRole) (app.CustomRole, error)
	UpdateCustomRole(ctx context.Context, id uuid.UUID, version int32, r domain.CustomRole) (app.CustomRole, error)
	DeleteCustomRole(ctx context.Context, id uuid.UUID, version int32, target app.RoleTarget) error
	RemoveMember(ctx context.Context, target uuid.UUID) error
	ResetMemberMFA(ctx context.Context, target uuid.UUID) error
	Leave(ctx context.Context) error
	Invite(ctx context.Context, email string, role domain.Role) (app.InvitationView, error)
	ListInvitations(ctx context.Context) ([]app.InvitationView, error)
	ResendInvitation(ctx context.Context, id uuid.UUID) error
	RevokeInvitation(ctx context.Context, id uuid.UUID) error
	PreviewInvitation(ctx context.Context, token string, ip netip.Addr) (app.InvitationPreview, error)
	AcceptInvitation(ctx context.Context, a app.Actor, token string, ip netip.Addr) (app.ActiveTenant, error)
	AcceptInvitationNew(ctx context.Context, in app.AcceptNewInput) error
	SetupAvailable(ctx context.Context) (bool, error)
	Setup(ctx context.Context, in app.SetupInput) error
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

func info(ctx context.Context) requestInfo {
	i, _ := ctx.Value(requestInfoKey{}).(requestInfo)
	return i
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
	var he *httpx.Error
	switch {
	case errors.As(err, &he):
		// Already an answer (spec 0022: sso_required from WithAccessDenied).
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	case errors.Is(err, domain.ErrUnauthenticated):
		return httpx.Unauthorized()
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNoActiveTenant, http.StatusForbidden, "no_active_tenant", "Choose a company."},
		{domain.ErrActiveTenantChanged, http.StatusConflict, "active_tenant_changed", "The active company changed in another tab."},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, "Your role does not allow this."},
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrLastAdmin, http.StatusConflict, "last_admin", "The company would be left without an admin."},
		{domain.ErrMFAOtherCompanies, http.StatusConflict, "mfa_other_companies", "This person belongs to other companies: they reset it themselves with a backup code, or the operator does."},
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
		{domain.ErrRoleNameTaken, http.StatusUnprocessableEntity, "role_name_taken", "Another role has that name."},
		{domain.ErrRoleLimit, http.StatusUnprocessableEntity, "role_limit", "The company already has 50 roles."},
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
		out.Items[i] = TenantMembership{Id: m.TenantID, Name: m.Name, Role: Role(m.Role), LastUsedAt: m.LastUsedAt,
			CustomRole: toCustomRef(m.Custom), Permissions: effective(m.Role, m.Custom)}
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

func toTenant(t app.TenantView) Tenant {
	return Tenant{
		Id: t.ID, Name: t.Name, DefaultLocale: Locale(t.DefaultLocale), TimeZone: t.TimeZone,
		Version: int(t.Version), MyRole: Role(t.MyRole),
	}
}

func toMember(m app.MemberView) Member {
	return Member{UserId: m.UserID, DisplayName: m.DisplayName, Email: m.Email, Role: Role(m.Role), CustomRole: toCustomRef(m.Custom),
		JoinedAt: m.JoinedAt, MfaEnabled: m.MFAEnabled}
}

// GetTenant implements GET /api/v1/tenant.
func (s *Server) GetTenant(ctx context.Context, _ GetTenantRequestObject) (GetTenantResponseObject, error) {
	t, err := s.uc.GetTenant(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetTenant200JSONResponse(toTenant(t)), nil
}

// UpdateTenant implements PATCH /api/v1/tenant.
func (s *Server) UpdateTenant(ctx context.Context, req UpdateTenantRequestObject) (UpdateTenantResponseObject, error) {
	ch := domain.SettingsChange{Name: req.Body.Name, TimeZone: req.Body.TimeZone}
	if req.Body.DefaultLocale != nil {
		l := string(*req.Body.DefaultLocale)
		ch.DefaultLocale = &l
	}
	if req.Body.Version < 1 || req.Body.Version > math.MaxInt32 {
		return nil, ToHTTP(domain.ErrVersionConflict)
	}
	t, err := s.uc.UpdateTenant(ctx, ch, int32(req.Body.Version))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateTenant200JSONResponse(toTenant(t)), nil
}

func toAppearance(a app.Appearance) TenantAppearance {
	url := func(has bool, kind string) *string {
		if !has {
			return nil
		}
		u := fmt.Sprintf("/api/v1/tenant/appearance/images/%s?v=%d", kind, a.ImagesVersion)
		return &u
	}
	return TenantAppearance{PrimaryColor: a.PrimaryColor, Radius: UiRadius(a.Radius), FontSize: UiFontSize(a.FontSize),
		Version: int(a.Version), LogoLightUrl: url(a.HasLogoLight, domain.ImageLogoLight),
		LogoDarkUrl: url(a.HasLogoDark, domain.ImageLogoDark), FaviconUrl: url(a.HasFavicon, domain.ImageFavicon)}
}

// GetTenantAppearance implements GET /api/v1/tenant/appearance (spec 0057).
func (s *Server) GetTenantAppearance(ctx context.Context, _ GetTenantAppearanceRequestObject) (GetTenantAppearanceResponseObject, error) {
	a, err := s.uc.GetAppearance(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetTenantAppearance200JSONResponse(toAppearance(a)), nil
}

// UpdateTenantAppearance implements PUT /api/v1/tenant/appearance (spec 0057).
func (s *Server) UpdateTenantAppearance(ctx context.Context, req UpdateTenantAppearanceRequestObject) (UpdateTenantAppearanceResponseObject, error) {
	v, err := version32(req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	a, err := s.uc.UpdateAppearance(ctx, domain.Appearance{PrimaryColor: req.Body.PrimaryColor, Radius: string(req.Body.Radius),
		FontSize: string(req.Body.FontSize)}, v)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateTenantAppearance200JSONResponse(toAppearance(a)), nil
}

// ListMembers implements GET /api/v1/tenant/members.
func (s *Server) ListMembers(ctx context.Context, _ ListMembersRequestObject) (ListMembersResponseObject, error) {
	ms, err := s.uc.ListMembers(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListMembers200JSONResponse{Items: make([]Member, len(ms))}
	for i, m := range ms {
		out.Items[i] = toMember(m)
	}
	return out, nil
}

// UpdateMember implements PATCH /api/v1/tenant/members/{user_id}.
func (s *Server) UpdateMember(ctx context.Context, req UpdateMemberRequestObject) (UpdateMemberResponseObject, error) {
	switch b := req.Body; {
	case b.CustomRoleId != nil && b.Role == nil:
		m, err := s.uc.SetMemberCustomRole(ctx, req.UserId, *b.CustomRoleId)
		if err != nil {
			return nil, ToHTTP(err)
		}
		return UpdateMember200JSONResponse(toMember(m)), nil
	case b.Role != nil && b.CustomRoleId == nil:
		role, err := domain.ParseRole(string(*b.Role))
		if err != nil {
			return nil, ToHTTP(err)
		}
		m, err := s.uc.ChangeRole(ctx, req.UserId, role)
		if err != nil {
			return nil, ToHTTP(err)
		}
		return UpdateMember200JSONResponse(toMember(m)), nil
	}
	// Neither or both: the session and the permission still come first, as for any request.
	if _, err := app.Authorize(ctx, domain.PermMembersManage); err != nil {
		return nil, ToHTTP(err)
	}
	return nil, ToHTTP(domain.FieldErr("role", domain.CodeInvalidRole))
}

// RemoveMember implements DELETE /api/v1/tenant/members/{user_id}.
func (s *Server) RemoveMember(ctx context.Context, req RemoveMemberRequestObject) (RemoveMemberResponseObject, error) {
	if err := s.uc.RemoveMember(ctx, req.UserId); err != nil {
		return nil, ToHTTP(err)
	}
	return RemoveMember204Response{}, nil
}

// LeaveTenant implements POST /api/v1/tenant/leave.
func (s *Server) LeaveTenant(ctx context.Context, _ LeaveTenantRequestObject) (LeaveTenantResponseObject, error) {
	if err := s.uc.Leave(ctx); err != nil {
		return nil, ToHTTP(err)
	}
	return LeaveTenant204Response{}, nil
}

func toInvitation(i app.InvitationView) Invitation {
	return Invitation{
		Id: i.ID, Email: i.Email, Role: Role(i.Role), Status: InvitationStatus(i.Status),
		InvitedBy:  Inviter{UserId: i.InvitedBy, DisplayName: i.InviterName},
		LastSentAt: i.LastSentAt, ExpiresAt: i.ExpiresAt,
	}
}

// ListInvitations implements GET /api/v1/tenant/invitations.
func (s *Server) ListInvitations(ctx context.Context, _ ListInvitationsRequestObject) (ListInvitationsResponseObject, error) {
	invs, err := s.uc.ListInvitations(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListInvitations200JSONResponse{Items: make([]Invitation, len(invs))}
	for i, inv := range invs {
		out.Items[i] = toInvitation(inv)
	}
	return out, nil
}

// CreateInvitation implements POST /api/v1/tenant/invitations.
func (s *Server) CreateInvitation(ctx context.Context, req CreateInvitationRequestObject) (CreateInvitationResponseObject, error) {
	role, err := domain.ParseRole(string(req.Body.Role))
	if err != nil {
		return nil, ToHTTP(err)
	}
	inv, err := s.uc.Invite(ctx, req.Body.Email, role)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateInvitation201JSONResponse(toInvitation(inv)), nil
}

// ResendInvitation implements POST /api/v1/tenant/invitations/{id}/resend.
func (s *Server) ResendInvitation(ctx context.Context, req ResendInvitationRequestObject) (ResendInvitationResponseObject, error) {
	if err := s.uc.ResendInvitation(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return ResendInvitation202Response{}, nil
}

// RevokeInvitation implements DELETE /api/v1/tenant/invitations/{id}.
func (s *Server) RevokeInvitation(ctx context.Context, req RevokeInvitationRequestObject) (RevokeInvitationResponseObject, error) {
	if err := s.uc.RevokeInvitation(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return RevokeInvitation204Response{}, nil
}

// PreviewInvitation implements POST /api/v1/invitations/preview.
func (s *Server) PreviewInvitation(ctx context.Context, req PreviewInvitationRequestObject) (PreviewInvitationResponseObject, error) {
	p, err := s.uc.PreviewInvitation(ctx, req.Body.Token, info(ctx).ip)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PreviewInvitation200JSONResponse{
		TenantName: p.TenantName, InviterName: p.InviterName, Email: p.Email, Role: Role(p.Role),
		AccountState: AccountState(p.AccountState),
	}, nil
}

// AcceptInvitation implements POST /api/v1/invitations/accept.
func (s *Server) AcceptInvitation(ctx context.Context, req AcceptInvitationRequestObject) (AcceptInvitationResponseObject, error) {
	a, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	t, err := s.uc.AcceptInvitation(ctx, a, req.Body.Token, info(ctx).ip)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AcceptInvitation200JSONResponse(toActiveTenant(t)), nil
}

// AcceptInvitationNew implements POST /api/v1/invitations/accept-new.
func (s *Server) AcceptInvitationNew(ctx context.Context, req AcceptInvitationNewRequestObject) (AcceptInvitationNewResponseObject, error) {
	i := info(ctx)
	err := s.uc.AcceptInvitationNew(ctx, app.AcceptNewInput{
		Token: req.Body.Token, DisplayName: req.Body.DisplayName, Password: req.Body.Password,
		Locale: domain.RequestedLocale(i.acceptLanguage), IP: i.ip,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AcceptInvitationNew204Response{}, nil
}

// GetSetupStatus implements GET /api/v1/setup.
func (s *Server) GetSetupStatus(ctx context.Context, _ GetSetupStatusRequestObject) (GetSetupStatusResponseObject, error) {
	ok, err := s.uc.SetupAvailable(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetSetupStatus200JSONResponse{Available: ok}, nil
}

// RunSetup implements POST /api/v1/setup.
func (s *Server) RunSetup(ctx context.Context, req RunSetupRequestObject) (RunSetupResponseObject, error) {
	i := info(ctx)
	err := s.uc.Setup(ctx, app.SetupInput{
		Code: req.Body.Code, Email: req.Body.Email, DisplayName: req.Body.DisplayName, Password: req.Body.Password,
		TenantName: req.Body.TenantName, TimeZone: req.Body.TimeZone,
		Locale: domain.LocaleFromAcceptLanguage(i.acceptLanguage), IP: i.ip,
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RunSetup201Response{}, nil
}

// ResetMemberMFA implements POST /api/v1/tenant/members/{user_id}/mfa/reset (spec 0036).
func (s *Server) ResetMemberMFA(ctx context.Context, req ResetMemberMFARequestObject) (ResetMemberMFAResponseObject, error) {
	if err := s.uc.ResetMemberMFA(ctx, req.UserId); err != nil {
		return nil, ToHTTP(err)
	}
	return ResetMemberMFA204Response{}, nil
}
