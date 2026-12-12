package observability

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// unmatchedRoute labels requests that matched no route, so a scanner probing random
// URLs cannot create one metric series per URL.
const unmatchedRoute = "unmatched"

// secretPathPrefix starts the paths whose last segment is a bearer secret.
const secretPathPrefix = "/webhooks/"

// HTTPMiddleware returns the chi middleware that creates a span and the standard HTTP
// metrics per request. Span names and the http.route label use the chi route pattern
// (/api/v1/things/{id}), never the raw path, so ids do not reach names or labels.
// /healthz and /readyz are not traced. The query string and client IPs are redacted
// from spans.
func HTTPMiddleware() func(http.Handler) http.Handler {
	otelMW := otelhttp.NewMiddleware("http.server",
		otelhttp.WithPropagators(propagation.TraceContext{}),
		otelhttp.WithFilter(func(r *http.Request) bool {
			return r.URL.Path != "/healthz" && r.URL.Path != "/readyz"
		}),
		// Called at the start (no route yet: just the method) and again by otelhttp at the
		// end when chi has set r.Pattern.
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if route := routePattern(r); route != unmatchedRoute {
				return r.Method + " " + route
			}
			return r.Method
		}),
	)
	return func(next http.Handler) http.Handler {
		return otelMW(routeTagger(next))
	}
}

// routeTagger runs inside the otelhttp span: after the request is routed it names the
// span "METHOD pattern" and labels span and metrics with http.route.
func routeTagger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		route := routePattern(r)
		attr := attribute.String("http.route", route)
		span := trace.SpanFromContext(r.Context())
		span.SetName(r.Method + " " + route)
		span.SetAttributes(attr)
		if r.URL.RawQuery != "" {
			// otelhttp records url.query, which can hold tokens: overwrite it (same key,
			// last value wins).
			span.SetAttributes(attribute.String("url.query", "REDACTED"))
		}
		// The path of a webhook carries the bearer token of a channel connection (spec
		// 0008): otelhttp records it as url.path (and http.target in the old convention),
		// so overwrite both with the route pattern.
		if strings.HasPrefix(r.URL.Path, secretPathPrefix) {
			shown := route
			if route == unmatchedRoute {
				shown = "REDACTED"
			}
			span.SetAttributes(attribute.String("url.path", shown), attribute.String("http.target", shown))
		}
		// Client IPs are personal data, and client.address comes from an unverified
		// X-Forwarded-For: keep neither in traces.
		span.SetAttributes(redactedIPs...)
		if labeler, ok := otelhttp.LabelerFromContext(r.Context()); ok {
			labeler.Add(attr)
		}
	})
}

// redactedIPs overwrite the address attributes otelhttp records at span start.
var redactedIPs = []attribute.KeyValue{ //nolint:gochecknoglobals // read-only
	attribute.String("client.address", "REDACTED"),
	attribute.String("network.peer.address", "REDACTED"),
}

// routePattern returns the chi route pattern of a routed request, or "unmatched".
func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
		return rc.RoutePattern()
	}
	return unmatchedRoute
}
