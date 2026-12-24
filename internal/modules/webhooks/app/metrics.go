package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	meter         = otel.Meter("omni/webhooks")
	deliveries, _ = meter.Int64Counter("omni.webhook.deliveries", metric.WithDescription("Tries of webhook deliveries, by result (spec 0043)."))
	paused, _     = meter.Int64Counter("omni.webhook.paused", metric.WithDescription("Webhooks paused after three days of failures (spec 0043)."))
)

func resultAttr(r string) metric.AddOption {
	return metric.WithAttributes(attribute.String("result", r))
}
