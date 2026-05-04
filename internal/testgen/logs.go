package testgen

import (
	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

var defaultEventNames = []string{
	"user.login",
	"user.logout",
	"order.placed",
	"order.cancelled",
	"payment.completed",
	"payment.failed",
	"cache.miss",
	"cache.hit",
}

var severityTable = []struct {
	n logspb.SeverityNumber
	t string
}{
	{logspb.SeverityNumber_SEVERITY_NUMBER_DEBUG, "DEBUG"},
	{logspb.SeverityNumber_SEVERITY_NUMBER_INFO, "INFO"},
	{logspb.SeverityNumber_SEVERITY_NUMBER_INFO, "INFO"},
	{logspb.SeverityNumber_SEVERITY_NUMBER_INFO, "INFO"},
	{logspb.SeverityNumber_SEVERITY_NUMBER_WARN, "WARN"},
	{logspb.SeverityNumber_SEVERITY_NUMBER_ERROR, "ERROR"},
}

// Log returns a single synthetic OTLP LogRecord with an event_name set.
func (g *Generator) Log() *logspb.LogRecord {
	ts := g.nextTimestamp()
	sev := pick(g, severityTable)
	event := pick(g, defaultEventNames)

	attrs := []*commonpb.KeyValue{
		kvInt("app.user_id", int64(g.rng.IntN(10_000))),
		kvString("app.region", pick(g, []string{"us-east-1", "eu-west-1", "ap-south-1"})),
	}
	if sev.n >= logspb.SeverityNumber_SEVERITY_NUMBER_ERROR {
		attrs = append(attrs, kvString("error.type",
			pick(g, []string{"timeout", "validation", "auth", "internal"})))
	}

	return &logspb.LogRecord{
		TimeUnixNano:         ts,
		ObservedTimeUnixNano: ts,
		SeverityNumber:       sev.n,
		SeverityText:         sev.t,
		EventName:            event,
		Body: &commonpb.AnyValue{
			Value: &commonpb.AnyValue_StringValue{
				StringValue: "synthetic " + sev.t + " event: " + event,
			},
		},
		Attributes: attrs,
	}
}

// LogsPayload returns an OTLP ExportLogsServiceRequest containing n log
// records under one resource/scope.
func (g *Generator) LogsPayload(n int) *collogspb.ExportLogsServiceRequest {
	if n < 1 {
		n = 1
	}
	recs := make([]*logspb.LogRecord, 0, n)
	for i := 0; i < n; i++ {
		recs = append(recs, g.Log())
	}
	return &collogspb.ExportLogsServiceRequest{
		ResourceLogs: []*logspb.ResourceLogs{{
			Resource: g.resource(),
			ScopeLogs: []*logspb.ScopeLogs{{
				Scope:      g.scopeInfo(),
				LogRecords: recs,
			}},
		}},
	}
}

// LogsCorrelatedWith returns n log records whose trace_id/span_id reference
// the supplied spans round-robin. Useful for trace<->log correlation tests.
func (g *Generator) LogsCorrelatedWith(spans []*tracepb.Span, n int) []*logspb.LogRecord {
	if n < 1 {
		n = 1
	}
	out := make([]*logspb.LogRecord, 0, n)
	for i := 0; i < n; i++ {
		rec := g.Log()
		if len(spans) > 0 {
			s := spans[i%len(spans)]
			rec.TraceId = s.TraceId
			rec.SpanId = s.SpanId
		}
		out = append(out, rec)
	}
	return out
}
