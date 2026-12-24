package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var (
	meter             = otel.Meter("github.com/Olmedo1996/omni/internal/modules/knowledge")
	chunksEmbedded, _ = meter.Int64Counter("omni.knowledge.chunks", metric.WithDescription("Chunks of the knowledge base embedded."))
	pageFetches, _    = meter.Int64Counter("omni.knowledge.fetch", metric.WithDescription("Web pages fetched for the knowledge base, by result."))
	pdfReads, _       = meter.Int64Counter("omni.knowledge.pdf", metric.WithDescription("PDF files read for the knowledge base, by result."))
	searches, _       = meter.Int64Counter("omni.knowledge.searches", metric.WithDescription("Searches of the knowledge base, by whether meaning counted."))
)

func resultAttr(failure string) metric.AddOption {
	if failure == "" {
		failure = "ok"
	}
	return metric.WithAttributes(attribute.String("result", failure))
}

func semanticAttr(semantic bool) metric.AddOption {
	return metric.WithAttributes(attribute.Bool("semantic", semantic))
}
