package telegram

import (
	"context"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metrics of spec 0021 §10. Labels are bounded: an outcome is a Class or "ok", a code is
// an HTTP status bucket. Nothing about a contact, a bot or a message.
var (
	sendTotal, _ = meter.Int64Counter("omni.telegram.send",
		metric.WithDescription("Messages sent to the Bot API, by outcome (ok, retry, permanent, token, unknown)."))
	sendDuration, _ = meter.Float64Histogram("omni.telegram.send.duration",
		metric.WithDescription("Duration of a send to the Bot API."), metric.WithUnit("s"))
	apiErrors, _ = meter.Int64Counter("omni.telegram.api.errors",
		metric.WithDescription("Failed Bot API calls, by status."))
)

func observeSend(ctx context.Context, start time.Time, err error) {
	outcome := "ok"
	if err != nil {
		outcome = "error"
		if e, ok := AsError(err); ok {
			outcome = string(e.Class)
		}
	}
	attrs := metric.WithAttributes(attribute.String("outcome", outcome))
	sendTotal.Add(ctx, 1, attrs)
	sendDuration.Record(ctx, time.Since(start).Seconds(), attrs)
}

func observeAPIError(ctx context.Context, e *Error) {
	code := "none"
	switch e.Status {
	case 400, 401, 403, 404, 429:
		code = strconv.Itoa(e.Status)
	default:
		if e.Status >= 400 && e.Status < 600 {
			code = "http_" + strconv.Itoa(e.Status/100) + "xx"
		}
	}
	apiErrors.Add(ctx, 1, metric.WithAttributes(attribute.String("code", code), attribute.String("class", string(e.Class))))
}
