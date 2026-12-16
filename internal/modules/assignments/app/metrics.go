package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// metrics of spec 0027 §10. Labels have low cardinality: no ids.
type metrics struct {
	assigned metric.Int64Counter
	waiting  metric.Int64Gauge
	run      metric.Float64Histogram
}

func newMetrics() *metrics {
	meter := otel.Meter("github.com/Olmedo1996/omni/internal/modules/assignments")
	assigned, _ := meter.Int64Counter("omni.auto_assign",
		metric.WithDescription("Waiting conversations looked at by automatic assignment, by result (assigned|waiting) and reason."))
	waiting, _ := meter.Int64Gauge("omni.assignment.queue_waiting",
		metric.WithDescription("Open conversations without an owner in inboxes that assign automatically, at the last sweep."))
	run, _ := meter.Float64Histogram("omni.assignment.job.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of one run of the assignment job of an inbox."))
	return &metrics{assigned: assigned, waiting: waiting, run: run}
}

func (m *metrics) outcome(ctx context.Context, reason string) {
	result := "assigned"
	if reason != "" {
		result = "waiting"
	}
	m.assigned.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result), attribute.String("reason", reason)))
}

func (m *metrics) queue(ctx context.Context, n int64) { m.waiting.Record(ctx, n) }

func (m *metrics) took(ctx context.Context, d time.Duration) { m.run.Record(ctx, d.Seconds()) }
