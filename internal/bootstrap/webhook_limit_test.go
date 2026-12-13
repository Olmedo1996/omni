package bootstrap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

type budget struct{ left int }

func (b *budget) Allow(context.Context, netip.Addr) (bool, time.Duration, error) {
	if b.left == 0 {
		return false, time.Minute, nil
	}
	b.left--
	return true, 0, nil
}

// The per-IP limit covers the webhook route and nothing else.
func TestLimitedMount_OnlyLimitsItsRoutes(t *testing.T) {
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
	limitedMount(func(r chi.Router) { r.Post("/webhooks/{provider}/{token}", ok) },
		httpx.RateLimit(&budget{left: 2}, "webhook_ip", nil, nil))(r)
	r.Get("/other", ok)

	call := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "203.0.113.9:4000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	require.Equal(t, http.StatusNoContent, call(http.MethodPost, "/webhooks/simulator/a"))
	require.Equal(t, http.StatusNoContent, call(http.MethodPost, "/webhooks/simulator/b"))
	require.Equal(t, http.StatusTooManyRequests, call(http.MethodPost, "/webhooks/simulator/c"), "third probe from the same IP")
	require.Equal(t, http.StatusNoContent, call(http.MethodGet, "/other"), "other routes are not covered")
}
