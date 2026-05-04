package testgen

// SpanKind mirrors the OTLP SpanKind enum for the values most commonly
// asserted in tests.
type SpanKind string

const (
	SpanKindInternal SpanKind = "SPAN_KIND_INTERNAL"
	SpanKindServer   SpanKind = "SPAN_KIND_SERVER"
	SpanKindClient   SpanKind = "SPAN_KIND_CLIENT"
	SpanKindProducer SpanKind = "SPAN_KIND_PRODUCER"
	SpanKindConsumer SpanKind = "SPAN_KIND_CONSUMER"
)

// SpanStatusCode mirrors OTLP Status.code.
type SpanStatusCode string

const (
	StatusUnset SpanStatusCode = "STATUS_CODE_UNSET"
	StatusOK    SpanStatusCode = "STATUS_CODE_OK"
	StatusError SpanStatusCode = "STATUS_CODE_ERROR"
)

// SpanStatus is a trimmed OTLP Status.
type SpanStatus struct {
	Code    SpanStatusCode `json:"code"`
	Message string         `json:"message,omitempty"`
}

// Span is a minimal OTLP Span. Field names match the OTLP/JSON schema.
type Span struct {
	TraceID           string         `json:"traceId"`
	SpanID            string         `json:"spanId"`
	ParentSpanID      string         `json:"parentSpanId,omitempty"`
	Name              string         `json:"name"`
	Kind              SpanKind       `json:"kind"`
	StartTimeUnixNano uint64         `json:"startTimeUnixNano"`
	EndTimeUnixNano   uint64         `json:"endTimeUnixNano"`
	Attributes        map[string]any `json:"attributes,omitempty"`
	Status            SpanStatus     `json:"status"`
}

// ScopeSpans groups spans under an InstrumentationScope.
type ScopeSpans struct {
	Scope Scope  `json:"scope"`
	Spans []Span `json:"spans"`
}

// ResourceSpans is the top-level OTLP traces container.
type ResourceSpans struct {
	Resource   Resource     `json:"resource"`
	ScopeSpans []ScopeSpans `json:"scopeSpans"`
}

// TracesPayload is what an OTLP traces exporter would send: a list of
// ResourceSpans wrapped under "resourceSpans".
type TracesPayload struct {
	ResourceSpans []ResourceSpans `json:"resourceSpans"`
}

var defaultSpanNames = []string{
	"GET /api/users",
	"POST /api/orders",
	"db.query.users",
	"cache.get",
	"http.client.checkout",
	"queue.publish",
}

// Span returns a single synthetic root span.
func (g *Generator) Span() Span {
	return g.span("", defaultSpanNames)
}

func (g *Generator) span(parentSpanID string, names []string) Span {
	start := g.nextTimestamp()
	// duration: 1ms..250ms in ns
	dur := uint64(1_000_000 + g.rng.IntN(249)*1_000_000)
	statusCodes := []SpanStatusCode{StatusUnset, StatusOK, StatusOK, StatusOK, StatusError}
	status := SpanStatus{Code: pick(g, statusCodes)}
	if status.Code == StatusError {
		status.Message = "synthetic error"
	}
	kinds := []SpanKind{SpanKindInternal, SpanKindServer, SpanKindClient, SpanKindProducer, SpanKindConsumer}
	return Span{
		TraceID:           g.nextID(16),
		SpanID:            g.nextID(8),
		ParentSpanID:      parentSpanID,
		Name:              pick(g, names),
		Kind:              pick(g, kinds),
		StartTimeUnixNano: start,
		EndTimeUnixNano:   start + dur,
		Attributes: map[string]any{
			"http.method":      pick(g, []string{"GET", "POST", "PUT", "DELETE"}),
			"http.status_code": 200 + g.rng.IntN(5)*100,
			"net.peer.name":    pick(g, []string{"db", "cache", "auth", "billing"}),
		},
		Status: status,
	}
}

// Trace returns a connected trace of n spans (1 root + n-1 children sharing
// the root's traceId). n must be >= 1.
func (g *Generator) Trace(n int) []Span {
	if n < 1 {
		n = 1
	}
	spans := make([]Span, 0, n)
	root := g.span("", defaultSpanNames)
	spans = append(spans, root)
	for i := 1; i < n; i++ {
		child := g.span(root.SpanID, defaultSpanNames)
		child.TraceID = root.TraceID
		spans = append(spans, child)
	}
	return spans
}

// TracesPayload returns a payload containing `numTraces` traces, each
// `spansPerTrace` spans long, under a single resource and scope.
func (g *Generator) TracesPayload(numTraces, spansPerTrace int) TracesPayload {
	if numTraces < 1 {
		numTraces = 1
	}
	if spansPerTrace < 1 {
		spansPerTrace = 1
	}
	all := make([]Span, 0, numTraces*spansPerTrace)
	for i := 0; i < numTraces; i++ {
		all = append(all, g.Trace(spansPerTrace)...)
	}
	return TracesPayload{ResourceSpans: []ResourceSpans{{
		Resource:   g.resource(),
		ScopeSpans: []ScopeSpans{{Scope: g.scopeInfo(), Spans: all}},
	}}}
}
