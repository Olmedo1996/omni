package app

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/identity")

func counter(name, desc string) metric.Int64Counter {
	c, _ := meter.Int64Counter(name, metric.WithDescription(desc))
	return c
}

// Counters of spec 0003 §10, by result. OTel names; Prometheus adds _total.
var (
	loginTotal     = counter("omni.auth.login", "Login attempts by result.")
	signupTotal    = counter("omni.auth.signup", "Sign-ups by result.")
	resetTotal     = counter("omni.auth.password_reset", "Password resets by result.")
	emailSentTotal = counter("omni.email.sent", "Emails sent by kind and result.")
)

func count(ctx context.Context, c metric.Int64Counter, attrs ...attribute.KeyValue) {
	c.Add(ctx, 1, metric.WithAttributes(attrs...))
}

func attributeResult(r string) attribute.KeyValue { return attribute.String("result", r) }
