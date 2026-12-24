package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	meter          = otel.Meter("omni/apikeys")
	requests, _    = meter.Int64Counter("omni.api_key.requests", metric.WithDescription("Requests that came with an API key, by result (spec 0043)."))
	keysCreated, _ = meter.Int64Counter("omni.api_key.created", metric.WithDescription("API keys created (spec 0043)."))
)

func resultAttr(r string) metric.AddOption {
	return metric.WithAttributes(attribute.String("result", r))
}
