package bootstrap_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/bootstrap"
	"github.com/Olmedo1996/omni/internal/platform/auth"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func dbDown(context.Context) error { return errors.New("connection refused") }
func dbUp(context.Context) error   { return nil }

func TestHealthz_OKEvenWhenDatabaseIsDown(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}), "/healthz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
}

func TestReadyz(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}), "/readyz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	rec = get(t, bootstrap.NewRouter(discard, dbDown, auth.Anonymous{}), "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	require.JSONEq(t, `{"type":"about:blank","title":"Service Unavailable","status":503}`, rec.Body.String())
}

func TestRouter_SetsRequestID(t *testing.T) {
	rec := get(t, bootstrap.NewRouter(discard, dbUp, auth.Anonymous{}), "/healthz")
	require.NotEmpty(t, rec.Header().Get("X-Request-Id"))
}
