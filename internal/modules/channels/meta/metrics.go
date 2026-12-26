package meta

import (
	"context"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/channels/meta")

var (
	webhookEvents, _ = meter.Int64Counter("omni.meta.webhook.events",
		metric.WithDescription("Messenger and Instagram webhook items by provider and kind."))
	sendDuration, _ = meter.Float64Histogram("omni.meta.send.duration", metric.WithUnit("s"),
		metric.WithDescription("Time of a send to Meta, by provider and result."))
	apiErrors, _ = meter.Int64Counter("omni.meta.api.errors",
		metric.WithDescription("Failed calls to Meta by class and code."))
	tokenRefreshes, _ = meter.Int64Counter("omni.meta.token.refresh",
		metric.WithDescription("Instagram token renewals by result (renewed|failed)."))
)

func refreshes(ctx context.Context, result string) {
	tokenRefreshes.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func count(provider, kind string) {
	webhookEvents.Add(context.Background(), 1, metric.WithAttributes(
		attribute.String("provider", provider), attribute.String("kind", kind)))
}

func observeSend(ctx context.Context, provider string, start time.Time, err error) {
	result := "ok"
	if e, ok := AsError(err); ok {
		result = string(e.Class)
	} else if err != nil {
		result = "invalid"
	}
	sendDuration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(
		attribute.String("provider", provider), attribute.String("result", result)))
}

func observeAPIError(ctx context.Context, e *Error) {
	apiErrors.Add(ctx, 1, metric.WithAttributes(attribute.String("class", string(e.Class)),
		attribute.String("code", strconv.Itoa(e.Code))))
}
