package http

import (
	"context"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// bots are user agents of crawlers and link previews: they get 204 and no visitor
// (spec 0028 §4). Headless browsers are not here: tests and real users run them.
var bots = regexp.MustCompile(`(?i)bot\b|bot/|crawl|spider|slurp|facebookexternalhit|embedly|preview|bingpreview|lighthouse`)

// IsBot reports whether ua is a crawler.
func IsBot(ua string) bool { return ua == "" || bots.MatchString(ua) }

// Browser is the browser family and system of a user agent ("Firefox, Windows"): all the
// panel shows, never the full string.
func Browser(ua string) string {
	var b string
	switch {
	case strings.Contains(ua, "Edg/"):
		b = "Edge"
	case strings.Contains(ua, "OPR/"):
		b = "Opera"
	case strings.Contains(ua, "Firefox/"):
		b = "Firefox"
	case strings.Contains(ua, "Chrome/"):
		b = "Chrome"
	case strings.Contains(ua, "Safari/"):
		b = "Safari"
	default:
		b = "Other"
	}
	var os string
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		os = "iOS"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Mac OS X"):
		os = "macOS"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	default:
		return b
	}
	return b + ", " + os
}

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/webchat")

func counter(name, desc string) metric.Int64Counter {
	c, _ := meter.Int64Counter(name, metric.WithDescription(desc))
	return c
}

// Counters of spec 0028 §11. OTel names; Prometheus adds _total.
var (
	sessionsTotal = counter("omni.widget.sessions", "Widget sessions by result (new, renewed).")
	messagesTotal = counter("omni.widget.messages", "Widget visitor messages by result (sent, ignored, rejected).")
	rejectedTotal = counter("omni.widget.rejected", "Widget calls rejected by reason (origin, hmac, limit, bot).")
)

func countSession(ctx context.Context, result string) {
	sessionsTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func countMessage(ctx context.Context, result string) {
	messagesTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func rejected(ctx context.Context, reason string) {
	rejectedTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
}
