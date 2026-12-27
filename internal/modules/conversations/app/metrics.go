package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/conversations")

var (
	bulkOps, _ = meter.Int64Counter("omni.bulk.operations",
		metric.WithDescription("Bulk operations on conversations by action and result (ok|partial|failed)."))
	bulkSeconds, _ = meter.Float64Histogram("omni.bulk.duration",
		metric.WithUnit("s"), metric.WithDescription("Duration of bulk operations on conversations by action."))
	bulkSize, _ = meter.Int64Histogram("omni.bulk.size",
		metric.WithDescription("Conversations per bulk operation by action."))
	messageChanges, _ = meter.Int64Counter("omni.message_changes",
		metric.WithDescription("Edits and deletions of messages by action (edit|delete|incoming_edit), channel and result."))
	metaComments, _ = meter.Int64Counter("omni.meta.comments",
		metric.WithDescription("What people did with public comments of posts (spec 0061), by result (reply_public|reply_private|hidden|shown)."))
	resolveBlockedTotal, _ = meter.Int64Counter("omni.resolve_blocked",
		metric.WithDescription("Resolves refused because a required attribute is empty, by who tried (person|rule)."))
)

// resolveBlocked counts a resolve refused for a required attribute (spec 0053 §10).
func resolveBlocked(ctx context.Context, a Actor) {
	who := "person"
	if a.Rule != nil {
		who = "rule"
	}
	resolveBlockedTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("source", who)))
}

// observeBulk records one operation (omni_bulk_operations_total, spec 0026 §10). Low
// cardinality labels only.
func observeBulk(ctx context.Context, action string, s BulkSummary, size int, d time.Duration) {
	result := "ok"
	switch {
	case s.Changed+s.Unchanged == 0:
		result = "failed"
	case s.Failed+s.NotProcessed > 0:
		result = "partial"
	}
	ops := metric.WithAttributes(attribute.String("action", action))
	bulkOps.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action), attribute.String("result", result)))
	bulkSeconds.Record(ctx, d.Seconds(), ops)
	bulkSize.Record(ctx, int64(size), ops)
}

// observeChange counts an edit or a deletion of a message (spec 0055 §10).
func observeChange(ctx context.Context, action, channel string, err error) {
	result := "ok"
	if err != nil {
		result = "refused"
	}
	if channel == "" {
		channel = "unknown"
	}
	messageChanges.Add(ctx, 1, metric.WithAttributes(attribute.String("action", action),
		attribute.String("channel", channel), attribute.String("result", result)))
}

// observeComment counts an answer to a comment, or a hide or show (spec 0061 §10).
func observeComment(ctx context.Context, result string) {
	metaComments.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}
