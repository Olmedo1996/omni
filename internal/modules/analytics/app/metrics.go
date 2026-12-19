package app

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/analytics/domain"
)

var (
	meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/analytics")
	// queryDuration is how long a report took, in seconds, by report and result (§10).
	queryDuration, _ = meter.Float64Histogram("omni.reports.query.duration", metric.WithUnit("s"))
	// rollupDuration is how long a rollup of one company took, in seconds.
	rollupDuration, _ = meter.Float64Histogram("omni.reports.rollup.duration", metric.WithUnit("s"))
	// rollupLag is how old the oldest fact a rollup took was, in seconds.
	rollupLag, _ = meter.Float64Histogram("omni.reports.rollup.lag", metric.WithUnit("s"))
)

// record notes one report. Only its name and result: no data.
func record(ctx context.Context, report string, err error, d time.Duration) {
	result := "ok"
	switch {
	case errors.Is(err, domain.ErrTimeout):
		result = "timeout"
	case err != nil:
		result = "error"
	}
	queryDuration.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("report", report), attribute.String("result", result)))
}
