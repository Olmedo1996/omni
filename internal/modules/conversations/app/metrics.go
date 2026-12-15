package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/conversations")

var (
	bulkOps, _ = meter.Int64Counter("omni.bulk.operations",
		metric.WithDescription("Bulk operations on conversations by action and result (ok|partial|failed)."))
	bulkSeconds, _ = meter.Float64Histogram("omni.bulk.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of bulk operations on conversations by action."))
	bulkSize, _ = meter.Int64Histogram("omni.bulk.size",
		metric.WithDescription("Conversations per bulk operation by action."))
)

// observeBulk records one operation (omni_bulk_operations_total, spec 0026 §10). Low
// cardinality labels only.
func observeBulk(ctx context.Context, action string, s BulkSummary, size int, d time.Duration) {
	result := "ok"
	switch {
	case s.Changed+s.Unchanged == 0:
		result = "failed"
	case s.Failed+s.NotProcessed > 0:
		result = "partial"
	}
	ops := metric.WithAttributes(attribute.String("action", action))
	bulkOps.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action), attribute.String("result", result)))
	bulkSeconds.Record(ctx, d.Seconds(), ops)
	bulkSize.Record(ctx, int64(size), ops)
}
