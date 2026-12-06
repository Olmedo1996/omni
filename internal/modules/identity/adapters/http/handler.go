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
