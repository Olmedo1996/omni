package app

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/contacts")

func counter(name, desc string) metric.Int64Counter {
	c, _ := meter.Int64Counter(name, metric.WithDescription(desc))
	return c
}

// Counters of spec 0007 §10. OTel names; Prometheus adds _total. Labels are fixed
// values (a result), never free text: no name, email or phone ever becomes a label.
var (
	resolvedTotal = counter("omni.contacts.resolved", "ResolveByIdentity outcomes by result.")
	actionsTotal  = counter("omni.contacts.actions", "Contact state changes by action.")
	// consentChanges counts the changes of marketing consent (spec 0059).
	consentChanges = counter("omni.contacts.consent_changes", "Changes of a contact's marketing consent.")
)

func count(ctx context.Context, c metric.Int64Counter, attrs ...attribute.KeyValue) {
	c.Add(ctx, 1, metric.WithAttributes(attrs...))
}

// The results of ResolveByIdentity, as metric label values.
const (
	ResultFound    = "found"
	ResultCreated  = "created"
	ResultMatched  = "matched"
	ResultRestored = "restored"
	ResultBlocked  = "blocked"
)

func (s *Service) countResolved(ctx context.Context, result string) {
	count(ctx, resolvedTotal, attribute.String("result", result))
}

func (s *Service) countAction(ctx context.Context, action string) {
	count(ctx, actionsTotal, attribute.String("action", action))
}
