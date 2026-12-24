package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/csat")

var (
	sentCount, _ = meter.Int64Counter("omni.csat.sent", metric.WithDescription("Satisfaction surveys sent"))
	skipped, _   = meter.Int64Counter("omni.csat.skipped", metric.WithDescription("Resolutions that got no survey, by reason"))
	responses, _ = meter.Int64Counter("omni.csat.responses", metric.WithDescription("Survey answers stored, new or changed"))
)

func reasonAttr(r string) metric.AddOption {
	return metric.WithAttributes(attribute.String("reason", r))
}
