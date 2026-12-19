package app

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/search/domain"
)

var (
	meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/search")
	// duration is how long one kind of search took, in seconds, by kind and result (§10).
	duration, _ = meter.Float64Histogram("omni.search.duration", metric.WithUnit("s"))
)

// record notes one query. Never the text searched for.
func record(ctx context.Context, kind domain.Kind, err error, d time.Duration) {
	result := "ok"
	switch {
	case errors.Is(err, domain.ErrTimeout):
		result = "timeout"
	case err != nil:
		result = "error"
	}
	duration.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("kind", string(kind)), attribute.String("result", result)))
}
