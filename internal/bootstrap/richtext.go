package bootstrap

import (
	"context"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
)

// formatConversions counts the bodies written in Markdown that were converted for a channel
// (spec 0039 §10), by channel and result: ok, or fallback when the conversion left nothing and
// the text went as it was written.
var formatConversions, _ = otel.Meter("github.com/Olmedo1996/omni/internal/bootstrap").Int64Counter(
	"omni.messages.format_conversions", metric.WithDescription("Markdown bodies converted per channel, by result."))

// converted returns r with its body written for one channel (spec 0039, ADR-0048), and whether
// it was converted: a body in Markdown goes through convert, plain text and templates are left as
// they are. A conversion that leaves nothing of a body that had text falls back to the text as
// written, so that a message is never sent empty.
func converted(ctx context.Context, channel string, r conversations.DeliveryRequest, convert func(string) string) (conversations.DeliveryRequest, bool) {
	if r.Format != conversations.FormatMarkdown || r.Template != nil || r.Body == "" {
		return r, false
	}
	out := convert(r.Body)
	result := "ok"
	if strings.TrimSpace(out) == "" {
		result = "fallback"
		slog.WarnContext(ctx, "markdown conversion left an empty body; sending the text as written", "channel", channel)
	}
	formatConversions.Add(ctx, 1, metric.WithAttributes(attribute.String("channel", channel), attribute.String("result", result)))
	if result != "ok" {
		return r, false
	}
	r.Body = out
	return r, true
}
