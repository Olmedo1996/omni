package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{name: "valid id is kept", incoming: "abc-123_X.y", keep: true},
		{name: "64 chars is kept", incoming: strings.Repeat("a", 64), keep: true},
		{name: "65 chars is replaced", incoming: strings.Repeat("a", 65)},
		{name: "invalid chars are replaced", incoming: "abc<script>"},
		{name: "spaces are replaced", incoming: "a b"},
		{name: "missing is generated", incoming: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen string
			h := httpx.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = httpx.RequestIDFrom(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				req.Header.Set(httpx.RequestIDHeader, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			require.NotEmpty(t, seen)
			require.Equal(t, seen, rec.Header().Get(httpx.RequestIDHeader))
			if tt.keep {
				require.Equal(t, tt.incoming, seen)
			} else {
				require.NotEqual(t, tt.incoming, seen)
			}
		})
	}
}

func TestAccessLog_NoSensitiveData(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog(logger))
	r.Post("/api/v1/things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/things/secret-id?token=query-secret",
		strings.NewReader(`{"body":"body-secret"}`))
	req.Header.Set("Authorization", "Bearer auth-secret")
	req.Header.Set("Cookie", "session=cookie-secret")
	req.Header.Set(httpx.RequestIDHeader, "req-1")
	r.ServeHTTP(httptest.NewRecorder(), req)

	line := buf.String()
	for _, secret := range []string{"query-secret", "token=", "body-secret", "auth-secret", "cookie-secret", "secret-id"} {
		require.NotContains(t, line, secret)
	}

	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	require.Equal(t, "POST", entry["method"])
	require.Equal(t, "/api/v1/things/{id}", entry["route"])
	require.EqualValues(t, 201, entry["status"])
	require.Equal(t, "req-1", entry["request_id"])
	require.Contains(t, entry, "duration")
}

func TestRecoverer(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.Recoverer(slog.New(slog.NewJSONHandler(&buf, nil)))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "internal", body["code"])
	require.NotContains(t, rec.Body.String(), "boom")
	require.Contains(t, buf.String(), "panic in handler")
}

func TestNewServer_Timeouts(t *testing.T) {
	srv := httpx.NewServer(":0", http.NotFoundHandler(), slog.Default())
	require.Equal(t, 5*time.Second, srv.ReadHeaderTimeout)
	require.Equal(t, 15*time.Second, srv.ReadTimeout)
	require.Equal(t, 15*time.Second, srv.WriteTimeout)
	require.Equal(t, 60*time.Second, srv.IdleTimeout)
}

// On a stop signal the server stops accepting connections but finishes in-flight requests.
func TestServe_GracefulShutdown(t *testing.T) {
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("done"))
	})
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- httpx.Serve(ctx, httpx.NewServer(ln.Addr().String(), h, slog.Default()), ln) }()

	type result struct {
		body string
		err  error
	}
	got := make(chan result, 1)
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+ln.Addr().String(), nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			got <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		got <- result{body: b.String()}
	}()

	<-started
	cancel()
	res := <-got
	require.NoError(t, res.err)
	require.Equal(t, "done", res.body)
	require.NoError(t, <-served)

	// New connections are refused after shutdown.
	_, err = net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	require.Error(t, err)
}

// The access log of a webhook shows the route pattern, never the token in the path.
func TestAccessLog_WebhookTokenNotLogged(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	token := strings.Repeat("Tk9", 20)
	r := chi.NewRouter()
	r.Use(httpx.AccessLog(logger))
	r.Post("/webhooks/{provider}/{token}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, path := range []string{"/webhooks/dev_fake/" + token, "/webhooks/other/" + token} {
		method := http.MethodPost
		if strings.Contains(path, "other") {
			method = http.MethodGet // not routed: 405, still no token
		}
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil))
	}
	require.NotContains(t, buf.String(), token)
	require.Contains(t, buf.String(), "/webhooks/{provider}/{token}")
}
