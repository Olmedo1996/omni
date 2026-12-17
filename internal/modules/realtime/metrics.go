package realtime

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/realtime")

// widgetSockets counts the open sockets of widget visitors (spec 0028 §10). No label: who the
// visitor is, or which company, never goes into a metric.
var widgetSockets, _ = meter.Int64UpDownCounter("omni.widget.ws.connections",
	metric.WithDescription("Open WebSocket connections of web chat widget visitors."))
