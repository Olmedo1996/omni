package observability_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/baggage"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/Olmedo1996/omni/internal/platform/observability"
)

// inMemory installs in-memory trace and metric providers as the globals for one test.
func inMemory(t *testing.T) (*tracetest.SpanRecorder, *sdkmetric.ManualReader) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prevT, prevM, prevP := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	observability.SetPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevT)
		otel.SetMeterProvider(prevM)
		otel.SetTextMapPropagator(prevP)
	})
	return rec, reader
}

func router(seen *trace.SpanContext, bag *baggage.Baggage) http.Handler {
	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware())
	h := func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = trace.SpanContextFromContext(r.Context())
		}
		if bag != nil {
			*bag = baggage.FromContext(r.Context())
		}
		w.WriteHeader(http.StatusNoContent)
	}
	r.Get("/api/v1/things/{id}", h)
	r.Get("/healthz", h)
	r.Get("/readyz", h)
	return r
}

func do(h http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHTTPMiddleware_SpanNamedByRoutePattern(t *testing.T) {
	spans, _ := inMemory(t)
	do(router(nil, nil), "/api/v1/things/0190c8a2-secret-id?token=query-secret", nil)

	ended := spans.Ended()
	require.Len(t, ended, 1)
	require.Equal(t, "GET /api/v1/things/{id}", ended[0].Name())
	require.Contains(t, ended[0].Attributes(), attribute.String("http.route", "/api/v1/things/{id}"))
	for _, a := range ended[0].Attributes() {
		require.NotContains(t, a.Value.String(), "query-secret", "query strings never reach spans (%s)", a.Key)
		if a.Key != "url.path" { // the path itself is a standard attribute of the span
			require.NotContains(t, a.Value.String(), "secret-id", a.Key)
		}
	}
}

func TestHTTPMiddleware_ClientIPsNeverReachSpans(t *testing.T) {
	spans, _ := inMemory(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/things/x", nil)
	req.RemoteAddr = "203.0.113.7:4242"
	req.Header.Set("X-Forwarded-For", "198.51.100.9")
	router(nil, nil).ServeHTTP(httptest.NewRecorder(), req)

	ended := spans.Ended()
	require.Len(t, ended, 1)
	for _, a := range ended[0].Attributes() {
		require.NotContains(t, a.Value.String(), "203.0.113.7", a.Key)
		require.NotContains(t, a.Value.String(), "198.51.100.9", "unverified X-Forwarded-For (%s)", a.Key)
	}
}

func TestHTTPMiddleware_MetricsUseRoutePatternOrUnmatched(t *testing.T) {
	_, reader := inMemory(t)
	h := router(nil, nil)
	do(h, "/api/v1/things/1", nil)
	do(h, "/api/v1/things/2", nil)
	do(h, "/no/such/route/42", nil)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	routes := map[string]bool{}
	found := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "http.server.request.duration" {
				continue
			}
			found = true
			hist, ok := m.Data.(metricdata.Histogram[float64])
			require.True(t, ok)
			for _, dp := range hist.DataPoints {
				v, ok := dp.Attributes.Value("http.route")
				require.True(t, ok, "every data point has http.route")
				routes[v.AsString()] = true
			}
		}
	}
	require.True(t, found)
	require.Equal(t, map[string]bool{"/api/v1/things/{id}": true, "unmatched": true}, routes)
}

func TestHTTPMiddleware_ProbesAreNotTraced(t *testing.T) {
	spans, _ := inMemory(t)
	h := router(nil, nil)
	do(h, "/healthz", nil)
	do(h, "/readyz", nil)
	require.Empty(t, spans.Ended())
}

func TestHTTPMiddleware_AcceptsTraceparentButNotBaggage(t *testing.T) {
	spans, _ := inMemory(t)
	var seen trace.SpanContext
	var bag baggage.Baggage
	do(router(&seen, &bag), "/api/v1/things/1", map[string]string{
		"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		"baggage":     "tenant_id=evil",
	})
	require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", seen.TraceID().String())
	require.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", spans.Ended()[0].SpanContext().TraceID().String())
	require.Zero(t, bag.Len(), "baggage from clients is ignored")
}

func TestSetup_WithoutEndpointIsNoop(t *testing.T) {
	for _, k := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		t.Setenv(k, "")
	}
	prevT, prevM := otel.GetTracerProvider(), otel.GetMeterProvider()
	shutdown, err := observability.Setup(context.Background(), observability.Config{ServiceVersion: "test", Role: "api", Env: "test"})
	require.NoError(t, err)
	require.Equal(t, prevT, otel.GetTracerProvider(), "providers untouched")
	require.Equal(t, prevM, otel.GetMeterProvider())
	require.NoError(t, shutdown(context.Background()))
}

// With an endpoint, spans and metrics reach it (OTLP over HTTP) and shutdown flushes them.
func TestSetup_ExportsToEndpoint(t *testing.T) {
	var mu sync.Mutex
	paths := map[string]int{}
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		paths[r.URL.Path]++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(collector.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	prevT, prevM, prevP := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevT)
		otel.SetMeterProvider(prevM)
		otel.SetTextMapPropagator(prevP)
	})

	shutdown, err := observability.Setup(context.Background(), observability.Config{ServiceVersion: "test", Role: "api", Env: "test"})
	require.NoError(t, err)
	_, span := otel.Tracer("test").Start(context.Background(), "op")
	span.End()
	counter, err := otel.Meter("test").Int64Counter("test.count")
	require.NoError(t, err)
	counter.Add(context.Background(), 1)

	start := time.Now()
	require.NoError(t, shutdown(context.Background()))
	require.Less(t, time.Since(start), 5*time.Second)

	mu.Lock()
	defer mu.Unlock()
	require.Positive(t, paths["/v1/traces"])
	require.Positive(t, paths["/v1/metrics"])
}

// The path of a webhook holds the bearer token of a channel connection (spec 0008 §10):
// neither the span (any attribute) nor the metric labels may show it, routed or not.
func TestHTTPMiddleware_WebhookTokenNeverReachesSpansOrMetrics(t *testing.T) {
	spans, reader := inMemory(t)
	token := strings.Repeat("Tk9", 20) // a stand-in with the shape of a token
	r := chi.NewRouter()
	r.Use(observability.HTTPMiddleware())
	r.Get("/webhooks/{provider}/{token}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	do(r, "/webhooks/dev_fake/"+token, nil)

	// The same without a route (the endpoint arrives with the first channel spec).
	bare := chi.NewRouter()
	bare.Use(observability.HTTPMiddleware())
	bare.Get("/other", func(http.ResponseWriter, *http.Request) {}) // chi runs middlewares only once it has a route
	do(bare, "/webhooks/dev_fake/"+token, nil)

	ended := spans.Ended()
	require.Len(t, ended, 2)
	require.Equal(t, "GET /webhooks/{provider}/{token}", ended[0].Name())
	for _, sp := range ended {
		require.NotContains(t, sp.Name(), token)
		for _, a := range sp.Attributes() {
			require.NotContains(t, a.Value.String(), token, "span attribute %s", a.Key)
		}
	}

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if hist, ok := m.Data.(metricdata.Histogram[float64]); ok {
				for _, dp := range hist.DataPoints {
					for _, kv := range dp.Attributes.ToSlice() {
						require.NotContains(t, kv.Value.String(), token, "metric %s label %s", m.Name, kv.Key)
					}
				}
			}
		}
	}
}
