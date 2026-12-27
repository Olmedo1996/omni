package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/campaigns")

var (
	recipients, _   = meter.Int64Counter("omni.campaigns.recipients", metric.WithDescription("Campaign recipients that ended, by status"))
	keywords, _     = meter.Int64Counter("omni.campaigns.keywords", metric.WithDescription("Opt-out and opt-in words heard that changed a consent"))
	unsubscribes, _ = meter.Int64Counter("omni.campaigns.unsubscribes", metric.WithDescription("Unsubscribe links of campaign mails that were used"))
)

func statusAttr(status string) metric.AddOption {
	return metric.WithAttributes(attribute.String("status", status))
}
