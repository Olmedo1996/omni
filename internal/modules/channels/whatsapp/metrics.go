package whatsapp

import (
	"context"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metrics of spec 0020 §10. Labels are bounded: an outcome is a Class or "ok", a code is
// Meta's numeric code or an HTTP status bucket. Nothing about a contact or a message.
var (
	sendTotal, _ = meter.Int64Counter("omni.whatsapp.send",
		metric.WithDescription("Messages sent to the Cloud API, by outcome (ok, retry, permanent, token, unknown)."))
	sendDuration, _ = meter.Float64Histogram("omni.whatsapp.send.duration",
		metric.WithDescription("Duration of a send to the Cloud API."), metric.WithUnit("s"))
	apiErrors, _ = meter.Int64Counter("omni.whatsapp.api.errors",
		metric.WithDescription("Failed Graph API calls, by Meta error code."))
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
	switch {
	case e.Code > 0 && e.Code < 1_000_000:
		code = strconv.Itoa(e.Code)
	case e.Status >= 400 && e.Status < 600:
		code = "http_" + strconv.Itoa(e.Status/100) + "xx"
	}
	apiErrors.Add(ctx, 1, metric.WithAttributes(attribute.String("code", code), attribute.String("class", string(e.Class))))
}
