package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/integrations")

var (
	changes, _ = meter.Int64Counter("omni.connection.changes",
		metric.WithDescription("Connection changes by provider, action (created|reconnected|disconnected|archived) and result."))
	verifySeconds, _ = meter.Float64Histogram("omni.provider.verify",
		metric.WithUnit("s"), metric.WithDescription("Duration of provider credential checks by result."))
)

// Record counts one change of a connection (omni_connection_changes_total). The module
// that orchestrates a change records failures it sees (conflict, rejected, unavailable);
// the successes are recorded here. Low cardinality labels only.
func (s *Service) Record(ctx context.Context, provider, action, result string) {
	changes.Add(ctx, 1, metric.WithAttributes(
		attribute.String("provider", provider), attribute.String("action", action), attribute.String("result", result)))
}

func observeVerify(ctx context.Context, provider, result string, d time.Duration) {
	verifySeconds.Record(ctx, d.Seconds(), metric.WithAttributes(
		attribute.String("provider", provider), attribute.String("result", result)))
}
