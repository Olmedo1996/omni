package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
)

var (
	meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/automations")
	// evaluated counts evaluations by event and outcome (§10).
	evaluated, _ = meter.Int64Counter("omni.automations.evaluated")
	// actionsApplied counts the actions of rules that acted, by type and result.
	actionsApplied, _ = meter.Int64Counter("omni.automations.actions")
	// loopCut counts evaluations cut by the loop guards.
	loopCut, _ = meter.Int64Counter("omni.automations.loop_cut")
	// duration is how long one evaluation took, in seconds.
	duration, _ = meter.Float64Histogram("omni.automations.duration", metric.WithUnit("s"))
	// autoReplies counts greetings and out-of-office messages by kind and result.
	autoReplies, _ = meter.Int64Counter("omni.auto_replies.sent")
	// waitsFired counts the due waits of rules by outcome (spec 0052).
	waitsFired, _ = meter.Int64Counter("omni.automation_waits")
	// waitsStranded counts the waits left executing by a failed evaluation.
	waitsStranded, _ = meter.Int64Counter("omni.automation_waits.stranded")
	// autoResolved counts the idle conversations an inbox closed by itself (spec 0082).
	autoResolved, _ = meter.Int64Counter("omni.auto_resolve.resolved")
)

func recordWait(ctx context.Context, outcome string) {
	waitsFired.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

func metricAttrs(kind, result string) metric.AddOption {
	return metric.WithAttributes(attribute.String("kind", kind), attribute.String("result", result))
}

func recordEvaluated(ctx context.Context, e domain.Event, outcome string, d time.Duration) {
	evaluated.Add(ctx, 1, metric.WithAttributes(attribute.String("event", string(e)), attribute.String("outcome", outcome)))
	duration.Record(ctx, d.Seconds())
}
