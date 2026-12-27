package app

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	meter    = otel.Meter("github.com/Olmedo1996/omni/internal/modules/flows")
	runs, _  = meter.Int64Counter("omni.flows.runs", metric.WithDescription("Runs of flows started and ended, by result."))
	steps, _ = meter.Int64Counter("omni.flows.steps", metric.WithDescription("Blocks walked by runs, by kind."))
)

func runsStarted(ctx context.Context) {
	runs.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "started")))
}

func runsEnded(ctx context.Context, state, reason string) {
	runs.Add(ctx, 1, metric.WithAttributes(attribute.String("result", state), attribute.String("reason", reason)))
}

func stepsWalked(ctx context.Context, kind string) {
	steps.Add(ctx, 1, metric.WithAttributes(attribute.String("block", kind)))
}
