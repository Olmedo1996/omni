package app

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
)

var misses, _ = otel.Meter("github.com/Olmedo1996/omni/internal/modules/sla").Int64Counter(
	"omni.sla.misses", metric.WithDescription("Targets of an SLA that were missed, by target (spec 0034 §10)."))

func missMetric(ctx context.Context, k domain.Kind) {
	misses.Add(ctx, 1, metric.WithAttributes(attribute.String("target", string(k))))
}
