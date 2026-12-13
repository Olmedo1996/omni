//go:build integration

package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func TestOpen_TracesQueriesWithoutParameters(t *testing.T) {
	ctx := context.Background()
	d := testdb.New(t)

	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	prevT, prevM := otel.GetTracerProvider(), otel.GetMeterProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetTracerProvider(prevT); otel.SetMeterProvider(prevM) })

	pool, err := db.Open(ctx, d.URL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	ctx, parent := otel.Tracer("test").Start(ctx, "test")
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT $1::int + 1`, 41).Scan(&n))
	parent.End()
	require.Equal(t, 42, n)

	var query sdktrace.ReadOnlySpan
	for _, s := range spans.Ended() {
		for _, a := range s.Attributes() {
			if a.Key == "db.query.text" && strings.Contains(a.Value.AsString(), "SELECT $1::int + 1") {
				query = s
			}
		}
	}
	require.NotNil(t, query, "a span with the SQL text")
	require.Equal(t, parent.SpanContext().SpanID(), query.Parent().SpanID(), "child of the caller's span")
	for _, a := range query.Attributes() {
		if a.Key == "server.port" {
			continue // a random port may legitimately contain the digits of the parameter
		}
		require.NotContains(t, a.Value.String(), "41", "parameters are never recorded (%s)", a.Key)
	}

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(ctx, &rm))
	names := map[string]bool{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			names[m.Name] = true
		}
	}
	for _, want := range []string{"pgxpool.acquired_connections", "pgxpool.idle_connections", "pgxpool.empty_acquire"} {
		require.True(t, names[want], "pool metric %s recorded: %v", want, names)
	}
}
