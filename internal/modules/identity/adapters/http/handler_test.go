package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	identityhttp "github.com/Olmedo1996/omni/internal/modules/identity/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

type stubGetMe struct {
	user domain.User
	err  error
}

func (s stubGetMe) Execute(context.Context, uuid.UUID) (domain.User, error) { return s.user, s.err }

type fixed struct{ p auth.Principal }

func (f fixed) Authenticate(*http.Request) (auth.Principal, bool, error) { return f.p, true, nil }

func serve(t *testing.T, getMe identityhttp.MeGetter, authn auth.Authenticator) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Use(auth.Middleware(authn, slog.New(slog.NewTextHandler(io.Discard, nil))))
	identityhttp.HandlerFromMux(identityhttp.NewStrictHandlerWithOptions(identityhttp.NewServer(getMe), nil,
		identityhttp.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
			ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil))),
		}), r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	return rec
}

func TestGetMe(t *testing.T) {
	uid := uuid.MustParse("0193a6a4-0000-7000-8000-000000000001")
	signedIn := fixed{p: auth.Principal{UserID: uid}}

	tests := []struct {
		name     string
		getMe    stubGetMe
		authn    auth.Authenticator
		status   int
		wantBody string
		wantCode string
	}{
		{
			name:     "authenticated user",
			getMe:    stubGetMe{user: domain.User{ID: uid, Email: "dev@omni.local", DisplayName: "Dev"}},
			authn:    signedIn,
			status:   http.StatusOK,
			wantBody: `{"id":"0193a6a4-0000-7000-8000-000000000001","email":"dev@omni.local","display_name":"Dev","locale":"es","time_zone":"UTC","email_verified":false}`,
		},
		{
			name:     "no principal",
			getMe:    stubGetMe{err: errors.New("must not be called")},
			authn:    auth.Anonymous{},
			status:   http.StatusUnauthorized,
			wantCode: "unauthorized",
		},
		{
			name:     "user no longer exists",
			getMe:    stubGetMe{err: domain.ErrUserNotFound},
			authn:    signedIn,
			status:   http.StatusUnauthorized,
			wantCode: "unauthorized",
		},
		{
			name:     "database error",
			getMe:    stubGetMe{err: errors.New("connection refused")},
			authn:    signedIn,
			status:   http.StatusServiceUnavailable,
			wantCode: "service_unavailable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, tt.getMe, tt.authn)
			require.Equal(t, tt.status, rec.Code)
			if tt.status == http.StatusOK {
				require.JSONEq(t, tt.wantBody, rec.Body.String())
				return
			}
			require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			var p map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
			require.Equal(t, tt.wantCode, p["code"])
			require.Equal(t, "/api/v1/me", p["instance"])
			require.NotContains(t, rec.Body.String(), "connection refused")
		})
	}
}
