package bootstrap_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/config"
)

type fakeDev struct {
	id    uuid.UUID
	err   error
	calls int
}

func (f *fakeDev) EnsureDevUser(context.Context) (uuid.UUID, error) {
	f.calls++
	return f.id, f.err
}

func TestSelectAuthenticator_OutsideDevelopmentIsAnonymous(t *testing.T) {
	for _, env := range []config.Env{config.Production, config.Test} {
		t.Run(string(env), func(t *testing.T) {
			dev := &fakeDev{err: errors.New("must not be called")}
			a, err := bootstrap.SelectAuthenticator(context.Background(), config.Config{Env: env}, dev, discard)
			require.NoError(t, err)
			require.IsType(t, auth.Anonymous{}, a)
			require.Zero(t, dev.calls, "the dev user is never created outside development")
		})
	}
}

func TestSelectAuthenticator_DevelopmentUsesDevUser(t *testing.T) {
	var buf bytes.Buffer
	dev := &fakeDev{id: uuid.New()}
	a, err := bootstrap.SelectAuthenticator(context.Background(), config.Config{Env: config.Development}, dev,
		slog.New(slog.NewJSONHandler(&buf, nil)))
	require.NoError(t, err)
	require.Equal(t, identity.DevAuthenticator{UserID: dev.id}, a)
	require.Equal(t, 1, dev.calls)
	require.Contains(t, buf.String(), `"level":"WARN"`)
}

func TestSelectAuthenticator_DevUserErrorStopsStartup(t *testing.T) {
	dev := &fakeDev{err: errors.New("db down")}
	_, err := bootstrap.SelectAuthenticator(context.Background(), config.Config{Env: config.Development}, dev, discard)
	require.Error(t, err)
}

func TestPublicAuthRoute(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/v1/auth/login":                     true,
		"/api/v1/auth/signup":                    true,
		"/api/v1/auth/password/reset":            true,
		"/api/v1/auth/email-verification/resend": true,
		"/api/v1/auth/logout":                    false,
		"/api/v1/me":                             false,
		"/api/v1/me/password":                    false,
	} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		require.Equal(t, want, bootstrap.PublicAuthRoute(r), path)
	}
}
