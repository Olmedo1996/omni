package app

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
)

// metrics of spec 0029 §10. Labels have low cardinality: no ids, names or tenants.
type metrics struct {
	uploaded metric.Int64Counter
	fetched  metric.Int64Counter
	rejected metric.Int64Counter
	swept    metric.Int64Counter
	bytes    metric.Int64Histogram
	fetch    metric.Float64Histogram
}

func newMetrics() *metrics {
	meter := otel.Meter("github.com/Olmedo1996/omni/internal/modules/attachments")
	uploaded, _ := meter.Int64Counter("omni.attachments.uploaded",
		metric.WithDescription("Files uploaded by agents and visitors, by who and kind."))
	fetched, _ := meter.Int64Counter("omni.attachments.fetched",
		metric.WithDescription("Downloads of customers' files from their provider, by result."))
	rejected, _ := meter.Int64Counter("omni.attachments.rejected",
		metric.WithDescription("Files from customers of a kind the inbox does not take, by kind."))
	swept, _ := meter.Int64Counter("omni.attachments.sweep.deleted",
		metric.WithDescription("Files removed from storage by the sweep."))
	bytes, _ := meter.Int64Histogram("omni.attachments.bytes", metric.WithUnit("By"),
		metric.WithDescription("Size of the files stored."))
	fetch, _ := meter.Float64Histogram("omni.attachments.fetch.duration", metric.WithUnit("s"),
		metric.WithDescription("Duration of one download of a customer's file."))
	return &metrics{uploaded: uploaded, fetched: fetched, rejected: rejected, swept: swept, bytes: bytes, fetch: fetch}
}

func (m *metrics) Uploaded(ctx context.Context, by string, kind domain.Kind, size int64) {
	m.uploaded.Add(ctx, 1, metric.WithAttributes(attribute.String("by", by), attribute.String("kind", string(kind))))
	m.bytes.Record(ctx, size)
}

func (m *metrics) Fetched(ctx context.Context, result string, d time.Duration) {
	m.fetched.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	m.fetch.Record(ctx, d.Seconds())
}

func (m *metrics) Rejected(ctx context.Context, kind domain.Kind) {
	m.rejected.Add(ctx, 1, metric.WithAttributes(attribute.String("kind", string(kind))))
}

func (m *metrics) Swept(ctx context.Context, n int64) {
	if n > 0 {
		m.swept.Add(ctx, n)
	}
}
