package testgen

import (
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

var defaultSpanNames = []string{
	"GET /api/users",
	"POST /api/orders",
	"db.query.users",
	"cache.get",
	"http.client.checkout",
	"queue.publish",
}

// Span returns a single synthetic root span.
func (g *Generator) Span() *tracepb.Span { return g.span(nil, defaultSpanNames) }

func (g *Generator) span(parentSpanID []byte, names []string) *tracepb.Span {
	start := g.nextTimestamp()
	dur := uint64(1_000_000 + g.rng.IntN(249)*1_000_000) // 1ms..250ms

	statuses := []tracepb.Status_StatusCode{
		tracepb.Status_STATUS_CODE_UNSET,
		tracepb.Status_STATUS_CODE_OK,
		tracepb.Status_STATUS_CODE_OK,
		tracepb.Status_STATUS_CODE_ERROR,
	}
	stCode := pick(g, statuses)
	st := &tracepb.Status{Code: stCode}
	if stCode == tracepb.Status_STATUS_CODE_ERROR {
		st.Message = "synthetic error"
	}

	kinds := []tracepb.Span_SpanKind{
		tracepb.Span_SPAN_KIND_INTERNAL,
		tracepb.Span_SPAN_KIND_SERVER,
		tracepb.Span_SPAN_KIND_CLIENT,
		tracepb.Span_SPAN_KIND_PRODUCER,
		tracepb.Span_SPAN_KIND_CONSUMER,
	}

	return &tracepb.Span{
		TraceId:           g.nextID(16),
		SpanId:            g.nextID(8),
		ParentSpanId:      parentSpanID,
		Name:              pick(g, names),
		Kind:              pick(g, kinds),
		StartTimeUnixNano: start,
		EndTimeUnixNano:   start + dur,
		Attributes: []*commonpb.KeyValue{
			kvString("http.method", pick(g, []string{"GET", "POST", "PUT", "DELETE"})),
			kvInt("http.status_code", int64(200+g.rng.IntN(5)*100)),
			kvString("net.peer.name", pick(g, []string{"db", "cache", "auth", "billing"})),
		},
		Status: st,
	}
}

// Trace returns n connected spans (1 root + n-1 children sharing the
// root's traceId). n must be >= 1.
func (g *Generator) Trace(n int) []*tracepb.Span {
	if n < 1 {
		n = 1
	}
	out := make([]*tracepb.Span, 0, n)
	root := g.span(nil, defaultSpanNames)
	out = append(out, root)
	for i := 1; i < n; i++ {
		c := g.span(root.SpanId, defaultSpanNames)
		c.TraceId = root.TraceId
		out = append(out, c)
	}
	return out
}

// TracesPayload returns an OTLP ExportTraceServiceRequest containing
// numTraces traces of spansPerTrace spans each, under one resource/scope.
func (g *Generator) TracesPayload(numTraces, spansPerTrace int) *coltracepb.ExportTraceServiceRequest {
	if numTraces < 1 {
		numTraces = 1
	}
	if spansPerTrace < 1 {
		spansPerTrace = 1
	}
	all := make([]*tracepb.Span, 0, numTraces*spansPerTrace)
	for i := 0; i < numTraces; i++ {
		all = append(all, g.Trace(spansPerTrace)...)
	}
	return &coltracepb.ExportTraceServiceRequest{
		ResourceSpans: []*tracepb.ResourceSpans{{
			Resource: g.resource(),
			ScopeSpans: []*tracepb.ScopeSpans{{
				Scope: g.scopeInfo(),
				Spans: all,
			}},
		}},
	}
}
