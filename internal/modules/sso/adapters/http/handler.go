package http

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Olmedo1996/omni/internal/modules/sso/app"
	"github.com/Olmedo1996/omni/internal/modules/sso/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// MaxBodyBytes is the largest request body: a provider with its secret and scopes, or the
// settings with 50 mapping rules.
const MaxBodyBytes = 32 << 10

// LoginPath is the web page that shows a login error (?error=<code>).
const LoginPath = "/login"

// Server implements the generated StrictServerInterface for the sso tag.
type Server struct {
	svc *app.Service
	// SetSession gives the browser the cookies of a session opened by a provider.
	SetSession func(w http.ResponseWriter, s app.Session)
}

// NewServer returns the sso HTTP server.
func NewServer(svc *app.Service, setSession func(http.ResponseWriter, app.Session)) *Server {
	return &Server{svc: svc, SetSession: setSession}
}

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

type clientKey struct{}

// RequestInfo stores where the request comes from, for rate limits and new sessions.
func RequestInfo(clientOf func(*http.Request) app.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, clientOf(r))))
		})
	}
}

func clientFrom(ctx context.Context) app.Client {
	c, _ := ctx.Value(clientKey{}).(app.Client)
	return c
}

func ipOf(ctx context.Context) string {
	c := clientFrom(ctx)
	if !c.IP.IsValid() {
		return ""
	}
	return c.IP.String()
}

// ToHTTP translates the errors of the use cases (spec 0022 §7). An *httpx.Error (the
// permission checks of tenancy) passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	var pe *app.ProtocolError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(time.Duration(rl.RetryAfter) * time.Second)
	case errors.As(err, &pe):
		e := httpx.NewError(http.StatusUnprocessableEntity, "provider_protocol_error", "The provider answered, but not as OpenID Connect expects.")
		e.Meta = map[string]string{"reason": pe.Reason}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrDisabled, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone else changed it: reload and try again."},
		{domain.ErrTooManyProviders, http.StatusUnprocessableEntity, "too_many_providers", "A company can have at most 5 providers."},
		{domain.ErrIssuerLocked, http.StatusConflict, "issuer_locked", "People are linked to this provider: add a new provider for another issuer."},
		{domain.ErrProviderInUse, http.StatusConflict, "provider_in_use", "People are linked to this provider: disable it instead."},
		{domain.ErrNotTested, http.StatusUnprocessableEntity, "not_tested", "Run a successful test login before activating the provider."},
		{domain.ErrWouldLockOut, http.StatusConflict, "would_lock_out", "The company signs in only through single sign-on and this would leave nobody a way in."},
		{domain.ErrMFARequiredForAdmin, http.StatusConflict, "mfa_required_for_admin", "Turn on two-step sign-in for yourself before requiring it."},
		{domain.ErrSSOOnlyNeedsSSOSession, http.StatusConflict, "sso_session_required", "Sign in with the company's provider before restricting sign-in to it."},
		{domain.ErrDomainTaken, http.StatusConflict, "domain_taken", "Another company verified this domain."},
		{domain.ErrDomainNotVerified, http.StatusUnprocessableEntity, "domain_not_verified", "The TXT record was not found. DNS changes can take a while."},
		{domain.ErrDuplicate, http.StatusConflict, "duplicate", "The company has it already."},
		{app.ErrProviderUnavailable, http.StatusUnprocessableEntity, "provider_unavailable", "The provider did not answer."},
		{app.ErrBlockedAddress, http.StatusUnprocessableEntity, "provider_address_blocked", "The provider is in a private network, which this installation does not allow."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func etag(v int32) *string {
	s := `"` + strconv.Itoa(int(v)) + `"`
	return &s
}

func ifMatch(p *string) (int32, error) {
	v, he := httpx.ParseIfMatchValue(str(p))
	if he != nil {
		return 0, he
	}
	return int32(v), nil //nolint:gosec // versions are small positive integers
}

func loginError(code string) string { return LoginPath + "?error=" + url.QueryEscape(code) }

// ---- public sign-in ----

func toTenantLogin(t app.TenantLogin) SSOTenantLogin {
	out := SSOTenantLogin{PasswordAllowed: t.PasswordAllowed, Providers: []SSOLoginOption{}}
	if len(t.Providers) == 0 {
		return out
	}
	id, name := t.TenantID, t.TenantName
	out.TenantId, out.TenantName = &id, &name
	for _, p := range t.Providers {
		q := url.Values{"tenant_id": {t.TenantID.String()}, "provider_id": {p.ProviderID.String()}}
		out.Providers = append(out.Providers, SSOLoginOption{
			ProviderId: p.ProviderID, DisplayName: p.DisplayName, Kind: SSOProviderKind(p.Kind),
			StartUrl: "/api/v1/auth/sso/start?" + q.Encode(),
		})
	}
	return out
}

// DiscoverSSO implements POST /api/v1/auth/sso/discover.
func (s *Server) DiscoverSSO(ctx context.Context, req DiscoverSSORequestObject) (DiscoverSSOResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	t, err := s.svc.Discover(ctx, req.Body.Email, ipOf(ctx))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return DiscoverSSO200JSONResponse(toTenantLogin(t)), nil
}

// GetSSOTenantLogin implements GET /api/v1/auth/sso/tenants/{tenant_id}.
func (s *Server) GetSSOTenantLogin(ctx context.Context, req GetSSOTenantLoginRequestObject) (GetSSOTenantLoginResponseObject, error) {
	t, err := s.svc.TenantLogin(ctx, req.TenantId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetSSOTenantLogin200JSONResponse(toTenantLogin(t)), nil
}

// StartSSOLogin implements GET /api/v1/auth/sso/start: always a redirect.
func (s *Server) StartSSOLogin(ctx context.Context, req StartSSOLoginRequestObject) (StartSSOLoginResponseObject, error) {
	to, err := s.svc.StartLogin(ctx, req.Params.TenantId, req.Params.ProviderId, str(req.Params.Next), ipOf(ctx))
	if err != nil {
		to = loginError(startErrorCode(err))
	}
	return StartSSOLogin302Response{Headers: StartSSOLogin302ResponseHeaders{Location: &to}}, nil
}

func startErrorCode(err error) string {
	var rl *domain.RateLimitedError
	switch {
	case errors.As(err, &rl):
		return "rate_limited"
	case errors.Is(err, app.ErrProviderUnavailable):
		return domain.LoginProviderUnavailable
	}
	return domain.LoginFailed
}

// callbackRedirect sets the session cookies (when the login opened a session) and
// redirects.
type callbackRedirect struct {
	location string
	session  *app.Session
	set      func(http.ResponseWriter, app.Session)
}

func (r callbackRedirect) VisitSsoCallbackResponse(w http.ResponseWriter) error {
	if r.session != nil && r.set != nil {
		r.set(w, *r.session)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Location", r.location)
	w.WriteHeader(http.StatusFound)
	return nil
}

// SsoCallback implements GET /api/v1/auth/sso/callback.
func (s *Server) SsoCallback(ctx context.Context, req SsoCallbackRequestObject) (SsoCallbackResponseObject, error) {
	res, err := s.svc.Callback(ctx, app.CallbackInput{
		State: str(req.Params.State), Code: str(req.Params.Code), Error: str(req.Params.Error), Client: clientFrom(ctx),
	})
	if err != nil {
		code := domain.LoginFailed
		var le *domain.LoginError
		if errors.As(err, &le) {
			code = le.Code
		}
		to := loginError(code)
		if res.Purpose == domain.PurposeTest || res.Purpose == domain.PurposeLink {
			// The admin's test and the profile link come back to their own page.
			if page, _, _ := strings.Cut(res.Next, "?"); page != "" {
				to = page + "?sso_error=" + url.QueryEscape(code)
			}
		}
		return callbackRedirect{location: to}, nil
	}
	r := callbackRedirect{location: res.Next, set: s.SetSession}
	if res.Session.Token != "" {
		sess := res.Session
		r.session = &sess
	}
	if r.location == "" {
		r.location = "/"
	}
	return r, nil
}

// ---- profile ----

// ListMySSOLinks implements GET /api/v1/me/sso-links.
func (s *Server) ListMySSOLinks(ctx context.Context, _ ListMySSOLinksRequestObject) (ListMySSOLinksResponseObject, error) {
	ls, err := s.svc.MyLinks(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := MySSOLinkList{Items: make([]MySSOLink, len(ls))}
	for i, l := range ls {
		out.Items[i] = MySSOLink{ProviderId: l.ProviderID, DisplayName: l.DisplayName, Kind: SSOProviderKind(l.Kind), Linked: l.Linked}
	}
	return ListMySSOLinks200JSONResponse(out), nil
}

// StartSSOLink implements POST /api/v1/me/sso-links/{provider_id}.
func (s *Server) StartSSOLink(ctx context.Context, req StartSSOLinkRequestObject) (StartSSOLinkResponseObject, error) {
	to, err := s.svc.StartLink(ctx, req.ProviderId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StartSSOLink200JSONResponse{RedirectUrl: to}, nil
}

// ---- providers ----

func toProvider(p app.ProviderView) AuthProvider {
	return AuthProvider{
		Id: p.ID, Kind: SSOProviderKind(p.Kind), DisplayName: p.DisplayName, Issuer: p.Issuer, ClientId: p.ClientID,
		SecretSet: len(p.SecretEnc) > 0, SecretUpdatedAt: p.SecretUpdatedAt, Scopes: nonNil(p.Scopes),
		GroupsClaim: p.GroupsClaim, HostedDomain: p.HostedDomain, Status: SSOProviderStatus(p.Status), TestedAt: p.TestedAt,
		LinkedCount: int(p.Linked), Version: int(p.Version), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func issuerInput(kind string, in SSOIssuerInput) domain.IssuerInput {
	return domain.IssuerInput{
		Kind: domain.Kind(kind), Issuer: str(in.Issuer), DirectoryID: str(in.DirectoryId), BaseURL: str(in.BaseUrl), Realm: str(in.Realm),
	}
}

// ListAuthProviders implements GET /api/v1/tenant/auth-providers.
func (s *Server) ListAuthProviders(ctx context.Context, _ ListAuthProvidersRequestObject) (ListAuthProvidersResponseObject, error) {
	ps, err := s.svc.ListProviders(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AuthProviderList{Items: make([]AuthProvider, len(ps)), RedirectUrl: s.svc.RedirectURL()}
	for i, p := range ps {
		out.Items[i] = toProvider(p)
	}
	return ListAuthProviders200JSONResponse(out), nil
}

// CreateAuthProvider implements POST /api/v1/tenant/auth-providers.
func (s *Server) CreateAuthProvider(ctx context.Context, req CreateAuthProviderRequestObject) (CreateAuthProviderResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	in := app.ProviderInput{
		Kind: string(b.Kind), DisplayName: b.DisplayName, Issuer: issuerInput(string(b.Kind), b.Issuer), ClientID: b.ClientId,
		ClientSecret: str(b.ClientSecret), GroupsClaim: str(b.GroupsClaim), HostedDomain: str(b.HostedDomain),
	}
	if b.Scopes != nil {
		in.Scopes = *b.Scopes
	}
	p, err := s.svc.CreateProvider(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateAuthProvider201JSONResponse{Body: toProvider(p), Headers: CreateAuthProvider201ResponseHeaders{ETag: etag(p.Version)}}, nil
}

// GetAuthProvider implements GET /api/v1/tenant/auth-providers/{id}.
func (s *Server) GetAuthProvider(ctx context.Context, req GetAuthProviderRequestObject) (GetAuthProviderResponseObject, error) {
	p, err := s.svc.GetProvider(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAuthProvider200JSONResponse{Body: toProvider(p), Headers: GetAuthProvider200ResponseHeaders{ETag: etag(p.Version)}}, nil
}

// UpdateAuthProvider implements PATCH /api/v1/tenant/auth-providers/{id}.
func (s *Server) UpdateAuthProvider(ctx context.Context, req UpdateAuthProviderRequestObject) (UpdateAuthProviderResponseObject, error) {
	version, err := ifMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	in := app.ProviderPatch{
		Version: version, DisplayName: b.DisplayName, ClientID: b.ClientId, ClientSecret: str(b.ClientSecret),
		GroupsClaim: b.GroupsClaim, HostedDomain: b.HostedDomain,
	}
	if b.Issuer != nil {
		// The kind of a provider never changes: the use case fills it in.
		ii := issuerInput("", *b.Issuer)
		in.Issuer = &ii
	}
	if b.Scopes != nil {
		in.Scopes = *b.Scopes
	}
	if b.Status != nil {
		st := string(*b.Status)
		in.Status = &st
	}
	p, err := s.svc.UpdateProvider(ctx, req.Id, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAuthProvider200JSONResponse{Body: toProvider(p), Headers: UpdateAuthProvider200ResponseHeaders{ETag: etag(p.Version)}}, nil
}

// DeleteAuthProvider implements DELETE /api/v1/tenant/auth-providers/{id}.
func (s *Server) DeleteAuthProvider(ctx context.Context, req DeleteAuthProviderRequestObject) (DeleteAuthProviderResponseObject, error) {
	version, err := ifMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	if err := s.svc.DeleteProvider(ctx, req.Id, version); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAuthProvider204Response{}, nil
}

// CheckAuthProvider implements POST /api/v1/tenant/auth-providers/{id}/check.
func (s *Server) CheckAuthProvider(ctx context.Context, req CheckAuthProviderRequestObject) (CheckAuthProviderResponseObject, error) {
	d, err := s.svc.CheckProvider(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CheckAuthProvider200JSONResponse{
		Issuer: d.Issuer, AuthorizationEndpoint: d.AuthorizationEndpoint, TokenEndpoint: d.TokenEndpoint,
		KeyCount: d.KeyCount, SupportsPkce: d.SupportsPKCE,
	}, nil
}

// StartAuthProviderTest implements POST /api/v1/tenant/auth-providers/{id}/test-login.
func (s *Server) StartAuthProviderTest(ctx context.Context, req StartAuthProviderTestRequestObject) (StartAuthProviderTestResponseObject, error) {
	to, err := s.svc.StartTest(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return StartAuthProviderTest200JSONResponse{RedirectUrl: to}, nil
}

// ---- domains ----

func toDomain(d app.EmailDomain) AuthDomain {
	return AuthDomain{
		Id: d.ID, Domain: d.Domain, TxtName: d.Domain, TxtValue: domain.VerificationPrefix + d.Token,
		Verified: d.VerifiedAt != nil, VerifiedAt: d.VerifiedAt, CreatedAt: d.CreatedAt,
	}
}

// ListAuthDomains implements GET /api/v1/tenant/auth-domains.
func (s *Server) ListAuthDomains(ctx context.Context, _ ListAuthDomainsRequestObject) (ListAuthDomainsResponseObject, error) {
	ds, err := s.svc.ListDomains(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := AuthDomainList{Items: make([]AuthDomain, len(ds))}
	for i, d := range ds {
		out.Items[i] = toDomain(d)
	}
	return ListAuthDomains200JSONResponse(out), nil
}

// AddAuthDomain implements POST /api/v1/tenant/auth-domains.
func (s *Server) AddAuthDomain(ctx context.Context, req AddAuthDomainRequestObject) (AddAuthDomainResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	d, err := s.svc.AddDomain(ctx, req.Body.Domain)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return AddAuthDomain201JSONResponse(toDomain(d)), nil
}

// VerifyAuthDomain implements POST /api/v1/tenant/auth-domains/{id}/verify.
func (s *Server) VerifyAuthDomain(ctx context.Context, req VerifyAuthDomainRequestObject) (VerifyAuthDomainResponseObject, error) {
	d, err := s.svc.VerifyDomain(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return VerifyAuthDomain200JSONResponse(toDomain(d)), nil
}

// DeleteAuthDomain implements DELETE /api/v1/tenant/auth-domains/{id}.
func (s *Server) DeleteAuthDomain(ctx context.Context, req DeleteAuthDomainRequestObject) (DeleteAuthDomainResponseObject, error) {
	if err := s.svc.DeleteDomain(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteAuthDomain204Response{}, nil
}

// ---- settings ----

func toSettings(v app.SettingsView) AuthSettings {
	rm := make([]SSORoleMappingRule, len(v.RoleMapping))
	for i, r := range v.RoleMapping {
		rm[i] = SSORoleMappingRule{Group: r.Group, Role: SSORole(r.Role)}
	}
	return AuthSettings{
		PasswordLoginEnabled: v.PasswordLoginEnabled, SsoOnly: v.SSOOnly, SsoAppliesToAdmins: v.SSOAppliesToAdmins,
		SessionMaxHours: v.SessionMaxHours, AutoProvision: v.AutoProvision, DefaultRole: SSORole(v.DefaultRole),
		RoleMapping: rm, RequireGroup: v.RequireGroup, MfaRequired: v.MFARequired, Version: int(v.Version),
		ActiveProviders: int(v.ActiveProviders), VerifiedDomains: int(v.VerifiedDomains), SessionIsSso: v.SessionIsSSO,
		RedirectUrl: v.RedirectURL, MembersWithoutMfa: v.MembersWithoutMFA, CanRequireMfa: v.CanRequireMFA,
	}
}

// GetAuthSettings implements GET /api/v1/tenant/auth-settings.
func (s *Server) GetAuthSettings(ctx context.Context, _ GetAuthSettingsRequestObject) (GetAuthSettingsResponseObject, error) {
	v, err := s.svc.GetSettings(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetAuthSettings200JSONResponse{Body: toSettings(v), Headers: GetAuthSettings200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// UpdateAuthSettings implements PUT /api/v1/tenant/auth-settings.
func (s *Server) UpdateAuthSettings(ctx context.Context, req UpdateAuthSettingsRequestObject) (UpdateAuthSettingsResponseObject, error) {
	version, err := ifMatch(req.Params.IfMatch)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, badBody()
	}
	b := req.Body
	in := domain.Settings{
		PasswordLoginEnabled: b.PasswordLoginEnabled, SSOOnly: b.SsoOnly, SSOAppliesToAdmins: b.SsoAppliesToAdmins,
		SessionMaxHours: b.SessionMaxHours, AutoProvision: b.AutoProvision, DefaultRole: string(b.DefaultRole),
		RequireGroup: b.RequireGroup, MFARequired: b.MfaRequired, Version: version, RoleMapping: make([]domain.MappingRule, len(b.RoleMapping)),
	}
	for i, r := range b.RoleMapping {
		in.RoleMapping[i] = domain.MappingRule{Group: r.Group, Role: string(r.Role)}
	}
	v, err := s.svc.UpdateSettings(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateAuthSettings200JSONResponse{Body: toSettings(v), Headers: UpdateAuthSettings200ResponseHeaders{ETag: etag(v.Version)}}, nil
}
