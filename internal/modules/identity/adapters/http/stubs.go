package http

import (
	"context"
	"net/http"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Endpoints of spec 0003 not implemented yet: each task of tasks.md (T7–T10) replaces
// its stubs with the real handler and deletes them from here.

func notImplemented() error { return httpx.NewError(http.StatusNotImplemented, "not_implemented", "") }

// Signup answers 501 until its task implements it.
func (s *Server) Signup(context.Context, SignupRequestObject) (SignupResponseObject, error) {
	return nil, notImplemented()
}

// VerifyEmail answers 501 until its task implements it.
func (s *Server) VerifyEmail(context.Context, VerifyEmailRequestObject) (VerifyEmailResponseObject, error) {
	return nil, notImplemented()
}

// ResendVerification answers 501 until its task implements it.
func (s *Server) ResendVerification(context.Context, ResendVerificationRequestObject) (ResendVerificationResponseObject, error) {
	return nil, notImplemented()
}

// Login answers 501 until its task implements it.
func (s *Server) Login(context.Context, LoginRequestObject) (LoginResponseObject, error) {
	return nil, notImplemented()
}

// Logout answers 501 until its task implements it.
func (s *Server) Logout(context.Context, LogoutRequestObject) (LogoutResponseObject, error) {
	return nil, notImplemented()
}

// ForgotPassword answers 501 until its task implements it.
func (s *Server) ForgotPassword(context.Context, ForgotPasswordRequestObject) (ForgotPasswordResponseObject, error) {
	return nil, notImplemented()
}

// ResetPassword answers 501 until its task implements it.
func (s *Server) ResetPassword(context.Context, ResetPasswordRequestObject) (ResetPasswordResponseObject, error) {
	return nil, notImplemented()
}

// UpdateMe answers 501 until its task implements it.
func (s *Server) UpdateMe(context.Context, UpdateMeRequestObject) (UpdateMeResponseObject, error) {
	return nil, notImplemented()
}

// ChangePassword answers 501 until its task implements it.
func (s *Server) ChangePassword(context.Context, ChangePasswordRequestObject) (ChangePasswordResponseObject, error) {
	return nil, notImplemented()
}

// ListSessions answers 501 until its task implements it.
func (s *Server) ListSessions(context.Context, ListSessionsRequestObject) (ListSessionsResponseObject, error) {
	return nil, notImplemented()
}

// RevokeOtherSessions answers 501 until its task implements it.
func (s *Server) RevokeOtherSessions(context.Context, RevokeOtherSessionsRequestObject) (RevokeOtherSessionsResponseObject, error) {
	return nil, notImplemented()
}

// RevokeSession answers 501 until its task implements it.
func (s *Server) RevokeSession(context.Context, RevokeSessionRequestObject) (RevokeSessionResponseObject, error) {
	return nil, notImplemented()
}
