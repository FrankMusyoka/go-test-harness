package testgen

import (
	"encoding/json"
	"testing"
)

func TestTracesPayload_ShapeAndDeterminism(t *testing.T) {
	g1 := New(42)
	g2 := New(42)
	a := g1.TracesPayload(2, 3)
	b := g2.TracesPayload(2, 3)

	if len(a.ResourceSpans) != 1 {
		t.Fatalf("expected 1 ResourceSpans, got %d", len(a.ResourceSpans))
	}
	spans := a.ResourceSpans[0].ScopeSpans[0].Spans
	if len(spans) != 6 {
		t.Fatalf("expected 6 spans (2 traces * 3 spans), got %d", len(spans))
	}
	// Children share the root traceId; first span of each trace is the root.
	for i := 0; i < 6; i += 3 {
		root := spans[i]
		if root.ParentSpanID != "" {
			t.Errorf("span[%d] should be root, got parent=%s", i, root.ParentSpanID)
		}
		for j := 1; j < 3; j++ {
			c := spans[i+j]
			if c.TraceID != root.TraceID {
				t.Errorf("child span traceId mismatch: got %s want %s", c.TraceID, root.TraceID)
			}
			if c.ParentSpanID != root.SpanID {
				t.Errorf("child parent mismatch: got %s want %s", c.ParentSpanID, root.SpanID)
			}
		}
	}
	// Determinism: same seed => identical JSON.
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("payloads differ for same seed")
	}
}

func TestLogsPayload_HasEventNamesAndSeverity(t *testing.T) {
	g := New(7)
	p := g.LogsPayload(20)
	recs := p.ResourceLogs[0].ScopeLogs[0].LogRecords
	if len(recs) != 20 {
		t.Fatalf("expected 20 records, got %d", len(recs))
	}
	for i, r := range recs {
		if r.EventName == "" {
			t.Errorf("record %d missing EventName", i)
		}
		if r.SeverityNumber == 0 || r.SeverityText == "" {
			t.Errorf("record %d missing severity", i)
		}
		if r.TimeUnixNano == 0 {
			t.Errorf("record %d missing timestamp", i)
		}
	}
}

func TestLogsCorrelatedWithSpans(t *testing.T) {
	g := New(11)
	spans := g.Trace(2)
	logs := g.LogsCorrelatedWith(spans, 4)
	if len(logs) != 4 {
		t.Fatalf("expected 4 logs, got %d", len(logs))
	}
	for i, l := range logs {
		want := spans[i%len(spans)]
		if l.TraceID != want.TraceID || l.SpanID != want.SpanID {
			t.Errorf("log[%d] correlation mismatch", i)
		}
	}
}

func TestMetricsPayload_GaugeAndHistogramShape(t *testing.T) {
	g := New(99)
	p := g.MetricsPayload(3, 2, 50)
	metrics := p.ResourceMetrics[0].ScopeMetrics[0].Metrics
	if len(metrics) != 2 {
		t.Fatalf("expected 2 metrics, got %d", len(metrics))
	}
	gauge := metrics[0]
	hist := metrics[1]
	if gauge.Gauge == nil || gauge.Histogram != nil {
		t.Fatalf("first metric should be a gauge")
	}
	if len(gauge.Gauge.DataPoints) != 3 {
		t.Errorf("gauge: expected 3 points, got %d", len(gauge.Gauge.DataPoints))
	}
	if hist.Histogram == nil || hist.Gauge != nil {
		t.Fatalf("second metric should be a histogram")
	}
	if len(hist.Histogram.DataPoints) != 2 {
		t.Errorf("histogram: expected 2 points, got %d", len(hist.Histogram.DataPoints))
	}
	for i, dp := range hist.Histogram.DataPoints {
		// bucketCounts must equal len(explicitBounds) + 1
		if len(dp.BucketCounts) != len(dp.ExplicitBounds)+1 {
			t.Errorf("dp[%d]: bucketCounts=%d bounds=%d (must be bounds+1)",
				i, len(dp.BucketCounts), len(dp.ExplicitBounds))
		}
		// counts must sum to dp.Count
		var sum uint64
		for _, c := range dp.BucketCounts {
			sum += c
		}
		if sum != dp.Count {
			t.Errorf("dp[%d]: bucket sum=%d != count=%d", i, sum, dp.Count)
		}
		if dp.Min > dp.Max {
			t.Errorf("dp[%d]: min %f > max %f", i, dp.Min, dp.Max)
		}
		// bounds must be ascending
		for j := 1; j < len(dp.ExplicitBounds); j++ {
			if dp.ExplicitBounds[j] <= dp.ExplicitBounds[j-1] {
				t.Errorf("dp[%d]: bounds not strictly ascending at %d", i, j)
			}
		}
	}
}

func TestPayloadsMarshalToJSON(t *testing.T) {
	g := New(1)
	for _, v := range []any{
		g.TracesPayload(1, 2),
		g.LogsPayload(3),
		g.MetricsPayload(2, 1, 10),
	} {
		if _, err := json.Marshal(v); err != nil {
			t.Fatalf("marshal failed: %v", err)
		}
	}
}
