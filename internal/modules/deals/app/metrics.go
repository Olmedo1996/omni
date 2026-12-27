package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// dealMoves counts what happened to deals (spec 0060 §10): created, moved, won, lost, reopened.
var dealMoves = func() metric.Int64Counter {
	c, _ := otel.Meter("omni/deals").Int64Counter("omni.deals.moves", metric.WithDescription("Deals created and moved between stages."))
	return c
}()

func kindAttr(kind string) metric.AddOption {
	return metric.WithAttributes(attribute.String("kind", kind))
}
