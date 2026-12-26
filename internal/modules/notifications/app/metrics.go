package app

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

// Metrics of spec 0030 §10. Labels have low cardinality: no ids, names or tenants.
var (
	meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/notifications")

	notificationsChanged, _ = meter.Int64Counter("omni.notifications.changed",
		metric.WithDescription("Notices created or updated, by reason and whether new."))
	emailsTotal, _ = meter.Int64Counter("omni.notifications.email",
		metric.WithDescription("Notification emails, by result."))
	pushesTotal, _ = meter.Int64Counter("omni.notifications.push",
		metric.WithDescription("Browser pushes, by result."))
	sweptTotal, _ = meter.Int64Counter("omni.notifications.swept",
		metric.WithDescription("Notices removed by the daily retention."))
	// Spec 0052 §10.
	remindersCreated, _ = meter.Int64Counter("omni.reminders.created",
		metric.WithDescription("Reminders set."))
	remindersDue, _ = meter.Int64Counter("omni.reminders.due",
		metric.WithDescription("Reminders whose time came and that notified their person."))
	remindersCancelled, _ = meter.Int64Counter("omni.reminders.cancelled",
		metric.WithDescription("Reminders cancelled because the customer replied first."))
)

func count(ctx context.Context, c metric.Int64Counter, reason domain.Reason, created bool) {
	c.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", string(reason)), attribute.Bool("created", created)))
}

func countDelivery(ctx context.Context, c metric.Int64Counter, result string) {
	c.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func countSwept(ctx context.Context, n int64) {
	if n > 0 {
		sweptTotal.Add(ctx, n)
	}
}
