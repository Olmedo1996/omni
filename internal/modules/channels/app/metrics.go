package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/channels")

// foreignEvents counts events addressed to another provider account than the connection's
// (omni_channel_foreign_events_total; whatsapp_foreign_events_total in spec 0020).
var foreignEvents, _ = meter.Int64Counter("omni.channel.foreign_events",
	metric.WithDescription("Webhook events dropped because they name another provider account, by provider."))
