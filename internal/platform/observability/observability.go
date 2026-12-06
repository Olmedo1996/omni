// Package observability sets up OpenTelemetry traces and metrics (ADR-0011) and the HTTP
// middleware that creates a span and metrics per request.
//
// Without OTEL_EXPORTER_OTLP_ENDPOINT (or its _TRACES_/_METRICS_ variants) nothing is
// exported: the global providers stay no-op. With it, spans and metrics go by OTLP over
// HTTP (the OpenTelemetry default protocol; in development Grafana LGTM on :4318). Every
// other standard OTEL_* variable (headers, sampler, export interval…) is honoured by the
// SDK. Exporting never blocks a request: spans are batched and dropped if the
// destination is down.
package observability

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// ShutdownTimeout bounds the final flush of spans and metrics at stop.
const ShutdownTimeout = 5 * time.Second

// Config describes the process in its telemetry.
type Config struct {
	// ServiceName defaults to OTEL_SERVICE_NAME, or "omni".
	ServiceName    string
	ServiceVersion string
	// Role is the subcommand (api, worker, all), sent as omni.role.
	Role string
	// Env is APP_ENV, sent as deployment.environment.name.
	Env string
}

// Shutdown flushes and stops the providers.
type Shutdown func(ctx context.Context) error

// SetPropagator installs W3C Trace Context as the only propagator: an incoming
// traceparent links traces, but baggage from public clients is never accepted.
func SetPropagator() { otel.SetTextMapPropagator(propagation.TraceContext{}) }

// Setup installs the global tracer and meter providers. Without an OTLP endpoint it
// leaves the no-op providers and returns a no-op Shutdown.
func Setup(ctx context.Context, cfg Config) (Shutdown, error) {
	SetPropagator()
	if !exportConfigured() {
		return func(context.Context) error { return nil }, nil
	}

	name := cfg.ServiceName
	if name == "" {
		name = "omni"
	}
	// Later options win: OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES override the defaults.
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", name),
			attribute.String("service.version", cfg.ServiceVersion),
			attribute.String("deployment.environment.name", cfg.Env),
			attribute.String("omni.role", cfg.Role),
		),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, fmt.Errorf("observability: resource: %w", err)
	}

	traceExp, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("observability: trace exporter: %w", err)
	}
	metricExp, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("observability: metric exporter: %w", err)
	}
	// The sampler defaults to ParentBased(AlwaysOn) and honours OTEL_TRACES_SAMPLER.
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(traceExp), sdktrace.WithResource(res))
	// The reader exports every 60 s by default (OTEL_METRIC_EXPORT_INTERVAL).
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp)), sdkmetric.WithResource(res))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)

	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ShutdownTimeout)
		defer cancel()
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}

func exportConfigured() bool {
	for _, k := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		if os.Getenv(k) != "" {
			return true
		}
	}
	return false
}
