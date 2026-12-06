package http

import (
	"context"
	"net/http"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// Endpoints of spec 0003 not implemented yet: T8–T10 replace these with the real
// handlers and delete them from here.

func notImplemented() error { return httpx.NewError(http.StatusNotImplemented, "not_implemented", "") }

// Signup answers 501 until T8.
func (s *Server) Signup(context.Context, SignupRequestObject) (SignupResponseObject, error) {
	return nil, notImplemented()
}

// VerifyEmail answers 501 until T8.
func (s *Server) VerifyEmail(context.Context, VerifyEmailRequestObject) (VerifyEmailResponseObject, error) {
	return nil, notImplemented()
}

// ResendVerification answers 501 until T8.
func (s *Server) ResendVerification(context.Context, ResendVerificationRequestObject) (ResendVerificationResponseObject, error) {
	return nil, notImplemented()
}

// ForgotPassword answers 501 until T9.
func (s *Server) ForgotPassword(context.Context, ForgotPasswordRequestObject) (ForgotPasswordResponseObject, error) {
	return nil, notImplemented()
}

// ResetPassword answers 501 until T9.
func (s *Server) ResetPassword(context.Context, ResetPasswordRequestObject) (ResetPasswordResponseObject, error) {
	return nil, notImplemented()
}

// UpdateMe answers 501 until T10.
func (s *Server) UpdateMe(context.Context, UpdateMeRequestObject) (UpdateMeResponseObject, error) {
	return nil, notImplemented()
}

// ChangePassword answers 501 until T10.
func (s *Server) ChangePassword(context.Context, ChangePasswordRequestObject) (ChangePasswordResponseObject, error) {
	return nil, notImplemented()
}

// ListSessions answers 501 until T10.
func (s *Server) ListSessions(context.Context, ListSessionsRequestObject) (ListSessionsResponseObject, error) {
	return nil, notImplemented()
}

// RevokeOtherSessions answers 501 until T10.
func (s *Server) RevokeOtherSessions(context.Context, RevokeOtherSessionsRequestObject) (RevokeOtherSessionsResponseObject, error) {
	return nil, notImplemented()
}

// RevokeSession answers 501 until T10.
func (s *Server) RevokeSession(context.Context, RevokeSessionRequestObject) (RevokeSessionResponseObject, error) {
	return nil, notImplemented()
}
