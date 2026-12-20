package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/channels")

// foreignEvents counts events addressed to another provider account than the connection's
// (omni_channel_foreign_events_total; whatsapp_foreign_events_total in spec 0020).
var foreignEvents, _ = meter.Int64Counter("omni.channel.foreign_events",
	metric.WithDescription("Webhook events dropped because they name another provider account, by provider."))

// pulls counts the readings of providers omni pulls from (omni_channel_pulls_total{provider,
// result}); pulledEvents the events they brought (spec 0035 §10).
var (
	pulls, _ = meter.Int64Counter("omni.channel.pulls",
		metric.WithDescription("Readings of providers omni pulls from (email), by provider and result."))
	pulledEvents, _ = meter.Int64Counter("omni.channel.pulled_events",
		metric.WithDescription("Events read from providers omni pulls from, by provider."))
)

func pullAttrs(provider, result string) metric.MeasurementOption {
	return metric.WithAttributes(attribute.String("provider", provider), attribute.String("result", result))
}
