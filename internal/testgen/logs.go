package testgen

// SeverityNumber follows OTLP severity_number (subset commonly used).
type SeverityNumber int

const (
	SeverityTrace SeverityNumber = 1
	SeverityDebug SeverityNumber = 5
	SeverityInfo  SeverityNumber = 9
	SeverityWarn  SeverityNumber = 13
	SeverityError SeverityNumber = 17
	SeverityFatal SeverityNumber = 21
)

// LogRecord is a minimal OTLP LogRecord. The "EventName" field corresponds
// to the OTLP `event_name` attribute introduced for log-based events.
type LogRecord struct {
	TimeUnixNano         uint64         `json:"timeUnixNano"`
	ObservedTimeUnixNano uint64         `json:"observedTimeUnixNano"`
	SeverityNumber       SeverityNumber `json:"severityNumber"`
	SeverityText         string         `json:"severityText"`
	EventName            string         `json:"eventName,omitempty"`
	Body                 string         `json:"body"`
	TraceID              string         `json:"traceId,omitempty"`
	SpanID               string         `json:"spanId,omitempty"`
	Attributes           map[string]any `json:"attributes,omitempty"`
}

// ScopeLogs groups log records under an InstrumentationScope.
type ScopeLogs struct {
	Scope      Scope       `json:"scope"`
	LogRecords []LogRecord `json:"logRecords"`
}

// ResourceLogs is the top-level OTLP logs container.
type ResourceLogs struct {
	Resource  Resource    `json:"resource"`
	ScopeLogs []ScopeLogs `json:"scopeLogs"`
}

// LogsPayload is what an OTLP logs exporter would send.
type LogsPayload struct {
	ResourceLogs []ResourceLogs `json:"resourceLogs"`
}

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
	n SeverityNumber
	t string
}{
	{SeverityDebug, "DEBUG"},
	{SeverityInfo, "INFO"},
	{SeverityInfo, "INFO"},
	{SeverityInfo, "INFO"},
	{SeverityWarn, "WARN"},
	{SeverityError, "ERROR"},
}

// Log returns a single synthetic log record.
func (g *Generator) Log() LogRecord {
	ts := g.nextTimestamp()
	sev := pick(g, severityTable)
	event := pick(g, defaultEventNames)
	rec := LogRecord{
		TimeUnixNano:         ts,
		ObservedTimeUnixNano: ts,
		SeverityNumber:       sev.n,
		SeverityText:         sev.t,
		EventName:            event,
		Body:                 "synthetic " + sev.t + " event: " + event,
		Attributes: map[string]any{
			"event.name":  event, // duplicated as attribute for backward-compat consumers
			"app.user_id": g.rng.IntN(10_000),
			"app.region":  pick(g, []string{"us-east-1", "eu-west-1", "ap-south-1"}),
		},
	}
	if sev.n >= SeverityError {
		rec.Attributes["error.type"] = pick(g, []string{"timeout", "validation", "auth", "internal"})
	}
	return rec
}

// LogsPayload returns a payload containing n synthetic log records under a
// single resource and scope.
func (g *Generator) LogsPayload(n int) LogsPayload {
	if n < 1 {
		n = 1
	}
	recs := make([]LogRecord, 0, n)
	for i := 0; i < n; i++ {
		recs = append(recs, g.Log())
	}
	return LogsPayload{ResourceLogs: []ResourceLogs{{
		Resource:  g.resource(),
		ScopeLogs: []ScopeLogs{{Scope: g.scopeInfo(), LogRecords: recs}},
	}}}
}

// LogsCorrelatedWith returns log records whose traceId/spanId reference the
// given spans (round-robined). Useful for testing trace<->log correlation.
func (g *Generator) LogsCorrelatedWith(spans []Span, n int) []LogRecord {
	if n < 1 {
		n = 1
	}
	out := make([]LogRecord, 0, n)
	for i := 0; i < n; i++ {
		rec := g.Log()
		if len(spans) > 0 {
			s := spans[i%len(spans)]
			rec.TraceID = s.TraceID
			rec.SpanID = s.SpanID
		}
		out = append(out, rec)
	}
	return out
}
