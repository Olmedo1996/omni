package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/Olmedo1996/omni/internal/platform/logging"
)

func TestNew_AddsTraceAndSpanIDs(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, slog.LevelInfo).With("role", "api")

	ctx, span := sdktrace.NewTracerProvider().Tracer("test").Start(context.Background(), "op")
	logger.InfoContext(ctx, "inside")
	span.End()

	var entry map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &entry))
	require.Equal(t, span.SpanContext().TraceID().String(), entry["trace_id"])
	require.Equal(t, span.SpanContext().SpanID().String(), entry["span_id"])
	require.Equal(t, "api", entry["role"])
}

func TestNew_WithoutSpan(t *testing.T) {
	var buf bytes.Buffer
	logging.New(&buf, slog.LevelInfo).InfoContext(context.Background(), "outside")
	require.NotContains(t, buf.String(), "trace_id")
	require.NotContains(t, buf.String(), "span_id")
}

func TestNew_Level(t *testing.T) {
	var buf bytes.Buffer
	logging.New(&buf, slog.LevelWarn).Info("hidden")
	require.Empty(t, buf.String())
}
