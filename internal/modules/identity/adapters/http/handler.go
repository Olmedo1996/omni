package http

import (
	"context"
	"errors"
	"net/http"
	"net/netip"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// UseCases are the identity use cases as the handler needs them (*app.Service).
type UseCases interface {
	GetMe(ctx context.Context, userID uuid.UUID) (domain.User, error)
	Login(ctx context.Context, email, password string, c app.Client) (app.LoginResult, error)
	Logout(ctx context.Context, a app.Authenticated) error
	Signup(ctx context.Context, in app.SignupInput, c app.Client) error
	VerifyEmail(ctx context.Context, token string, c app.Client) error
	ResendVerification(ctx context.Context, email string, c app.Client) error
	ForgotPassword(ctx context.Context, email string, c app.Client) error
	ResetPassword(ctx context.Context, token, password string, c app.Client) error
	UpdateProfile(ctx context.Context, userID uuid.UUID, ch app.ProfileChanges) (domain.User, error)
	ChangePassword(ctx context.Context, a app.Authenticated, current, next string) error
	ListSessions(ctx context.Context, a app.Authenticated) ([]domain.Session, error)
	RevokeSession(ctx context.Context, a app.Authenticated, sessionID uuid.UUID) error
	RevokeOtherSessions(ctx context.Context, a app.Authenticated) error
}

// Server implements the generated StrictServerInterface for the identity tag.
//
// Errors are returned as *httpx.Error: httpx.ResponseErrorHandler writes the problem with
// instance, request_id and trace_id, which the typed responses cannot know.
type Server struct {
	uc      UseCases
	cookies Cookies
}

// NewServer returns the identity HTTP server.
func NewServer(uc UseCases, cookies Cookies) *Server { return &Server{uc: uc, cookies: cookies} }

var _ StrictServerInterface = (*Server)(nil)

// request metadata the strict handlers cannot see: Mount stores it in the context.
type requestInfoKey struct{}

type requestInfo struct {
	client         app.Client
	acceptLanguage string
}

// RequestInfo returns a middleware that keeps the client of each request (User-Agent,
// IP behind trusted proxies, Accept-Language) for the handlers.
func RequestInfo(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info := requestInfo{
				client:         app.Client{UserAgent: r.UserAgent(), IP: httpx.ClientIP(r, trusted)},
				acceptLanguage: r.Header.Get("Accept-Language"),
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info)))
		})
	}
}

func info(ctx context.Context) requestInfo {
	i, _ := ctx.Value(requestInfoKey{}).(requestInfo)
	return i
}

func toMe(u domain.User) Me {
	return Me{Id: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: Locale(u.Locale), TimeZone: u.TimeZone, EmailVerified: u.EmailVerified}
}

// toHTTP translates the domain errors of the use cases; anything else is a 503 (the
// database or the password hasher).
func toHTTP(err error) error {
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
	case errors.Is(err, domain.ErrInvalidCredentials):
		return httpx.NewError(http.StatusUnauthorized, "invalid_credentials", "Wrong email or password.")
	case errors.Is(err, domain.ErrEmailNotVerified):
		return httpx.NewError(http.StatusForbidden, "email_not_verified", "Confirm your email before logging in.")
	case errors.Is(err, domain.ErrInvalidToken):
		return httpx.NewError(http.StatusBadRequest, "invalid_token", "The link is invalid, used or expired.")
	case errors.Is(err, domain.ErrSignupDisabled):
		return httpx.NewError(http.StatusForbidden, "signup_disabled", "Sign-up is disabled.")
	case errors.Is(err, domain.ErrSSORequired):
		return httpx.NewError(http.StatusConflict, "sso_required", "Your company signs you in with its own provider: use Sign in with SSO.")
	case errors.Is(err, domain.ErrSessionNotFound):
		return httpx.NotFound()
	case errors.Is(err, domain.ErrUserNotFound):
		return httpx.Unauthorized()
	default:
		return httpx.ServiceUnavailable(err)
	}
}

func principal(ctx context.Context) (auth.Principal, error) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return auth.Principal{}, httpx.Unauthorized()
	}
	return p, nil
}

func authenticated(ctx context.Context) (app.Authenticated, error) {
	p, err := principal(ctx)
	return app.Authenticated{UserID: p.UserID, SessionID: p.SessionID}, err
}

// GetMe answers 200 with the principal's user, 401 without principal or when the user
// no longer exists.
func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.uc.GetMe(ctx, p.UserID)
	if err != nil {
		return nil, toHTTP(err)
	}
	return GetMe200JSONResponse(toMe(u)), nil
}

// Login opens a session and sets its cookies.
func (s *Server) Login(ctx context.Context, req LoginRequestObject) (LoginResponseObject, error) {
	res, err := s.uc.Login(ctx, req.Body.Email, req.Body.Password, info(ctx).client)
	if err != nil {
		return nil, toHTTP(err)
	}
	return loginOK{me: toMe(res.User), cookies: s.cookies, token: res.Token, session: res.SessionID}, nil
}

// Logout revokes the current session, if any, and clears the cookies (always 204).
func (s *Server) Logout(ctx context.Context, _ LogoutRequestObject) (LogoutResponseObject, error) {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		if err := s.uc.Logout(ctx, app.Authenticated{UserID: p.UserID, SessionID: p.SessionID}); err != nil {
			return nil, toHTTP(err)
		}
	}
	return logoutOK{cookies: s.cookies}, nil
}

var accepted = Accepted{Status: AcceptedStatusAccepted}

// Signup answers 202 with the same body whether the email is new or not.
func (s *Server) Signup(ctx context.Context, req SignupRequestObject) (SignupResponseObject, error) {
	i := info(ctx)
	in := app.SignupInput{
		Email: req.Body.Email, DisplayName: req.Body.DisplayName, Password: req.Body.Password,
		Locale: domain.LocaleFromAcceptLanguage(i.acceptLanguage),
	}
	if req.Body.TimeZone != nil {
		in.TimeZone = *req.Body.TimeZone
	}
	if err := s.uc.Signup(ctx, in, i.client); err != nil {
		return nil, toHTTP(err)
	}
	return Signup202JSONResponse(accepted), nil
}

// VerifyEmail consumes the token of the confirmation link.
func (s *Server) VerifyEmail(ctx context.Context, req VerifyEmailRequestObject) (VerifyEmailResponseObject, error) {
	if err := s.uc.VerifyEmail(ctx, req.Body.Token, info(ctx).client); err != nil {
		return nil, toHTTP(err)
	}
	return VerifyEmail204Response{}, nil
}

// ResendVerification answers 202 whether or not an email is sent.
func (s *Server) ResendVerification(ctx context.Context, req ResendVerificationRequestObject) (ResendVerificationResponseObject, error) {
	if err := s.uc.ResendVerification(ctx, req.Body.Email, info(ctx).client); err != nil {
		return nil, toHTTP(err)
	}
	return ResendVerification202JSONResponse(accepted), nil
}

// ForgotPassword answers 202 whether or not the account exists.
func (s *Server) ForgotPassword(ctx context.Context, req ForgotPasswordRequestObject) (ForgotPasswordResponseObject, error) {
	if err := s.uc.ForgotPassword(ctx, req.Body.Email, info(ctx).client); err != nil {
		return nil, toHTTP(err)
	}
	return ForgotPassword202JSONResponse(accepted), nil
}

// ResetPassword sets the new password; the user logs in afterwards.
func (s *Server) ResetPassword(ctx context.Context, req ResetPasswordRequestObject) (ResetPasswordResponseObject, error) {
	if err := s.uc.ResetPassword(ctx, req.Body.Token, req.Body.Password, info(ctx).client); err != nil {
		return nil, toHTTP(err)
	}
	return ResetPassword204Response{}, nil
}

// UpdateMe changes the fields present in the body.
func (s *Server) UpdateMe(ctx context.Context, req UpdateMeRequestObject) (UpdateMeResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	ch := app.ProfileChanges{DisplayName: req.Body.DisplayName, TimeZone: req.Body.TimeZone}
	if req.Body.Locale != nil {
		l := string(*req.Body.Locale)
		ch.Locale = &l
	}
	u, err := s.uc.UpdateProfile(ctx, a.UserID, ch)
	if err != nil {
		return nil, toHTTP(err)
	}
	return UpdateMe200JSONResponse(toMe(u)), nil
}

// ChangePassword sets a new password and revokes the other sessions.
func (s *Server) ChangePassword(ctx context.Context, req ChangePasswordRequestObject) (ChangePasswordResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.ChangePassword(ctx, a, req.Body.CurrentPassword, req.Body.NewPassword); err != nil {
		return nil, toHTTP(err)
	}
	return ChangePassword204Response{}, nil
}

// ListSessions lists the active sessions of the user.
func (s *Server) ListSessions(ctx context.Context, _ ListSessionsRequestObject) (ListSessionsResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.uc.ListSessions(ctx, a)
	if err != nil {
		return nil, toHTTP(err)
	}
	items := make([]Session, len(list))
	for i, x := range list {
		items[i] = Session{Id: x.ID, CreatedAt: x.CreatedAt, LastSeenAt: x.LastSeenAt, Current: x.Current}
		if x.UserAgent != "" {
			ua := x.UserAgent
			items[i].UserAgent = &ua
		}
		if x.IP.IsValid() {
			ip := x.IP.String()
			items[i].Ip = &ip
		}
	}
	return ListSessions200JSONResponse(SessionList{Items: items}), nil
}

// RevokeSession revokes one session; revoking the current one is a logout and clears
// the cookies.
func (s *Server) RevokeSession(ctx context.Context, req RevokeSessionRequestObject) (RevokeSessionResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.RevokeSession(ctx, a, req.Id); err != nil {
		return nil, toHTTP(err)
	}
	if req.Id == a.SessionID {
		return revokeCurrentOK{cookies: s.cookies}, nil
	}
	return RevokeSession204Response{}, nil
}

// RevokeOtherSessions revokes every session but the current one.
func (s *Server) RevokeOtherSessions(ctx context.Context, _ RevokeOtherSessionsRequestObject) (RevokeOtherSessionsResponseObject, error) {
	a, err := authenticated(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.uc.RevokeOtherSessions(ctx, a); err != nil {
		return nil, toHTTP(err)
	}
	return RevokeOtherSessions204Response{}, nil
}
