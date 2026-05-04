package testgen

import (
	"bytes"
	"testing"

	collogspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/protobuf/proto"
)

// roundtripProto marshals m, unmarshals into a fresh instance of the same
// type, and re-marshals; it returns the second byte sequence and any error.
// If the schema does not match the OTel spec, proto.Unmarshal will fail.
func roundtripProto[T proto.Message](t *testing.T, m T, fresh T) []byte {
	t.Helper()
	b, err := Marshal(m)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if len(b) == 0 {
		t.Fatalf("Marshal produced 0 bytes")
	}
	if err := proto.Unmarshal(b, fresh); err != nil {
		t.Fatalf("Unmarshal failed (schema mismatch): %v", err)
	}
	b2, err := Marshal(fresh)
	if err != nil {
		t.Fatalf("re-Marshal: %v", err)
	}
	return b2
}

func TestTraces_ValidOTLPBytes(t *testing.T) {
	g := New(42)
	req := g.TracesPayload(2, 3)
	roundtripProto(t, req, &coltracepb.ExportTraceServiceRequest{})

	spans := req.ResourceSpans[0].ScopeSpans[0].Spans
	if len(spans) != 6 {
		t.Fatalf("expected 6 spans, got %d", len(spans))
	}
	for i := 0; i < 6; i += 3 {
		root := spans[i]
		if len(root.TraceId) != 16 || len(root.SpanId) != 8 {
			t.Errorf("invalid id sizes (trace=%d span=%d)", len(root.TraceId), len(root.SpanId))
		}
		if len(root.ParentSpanId) != 0 {
			t.Errorf("root has non-empty parent_span_id")
		}
		for j := 1; j < 3; j++ {
			c := spans[i+j]
			if !bytes.Equal(c.TraceId, root.TraceId) {
				t.Errorf("child trace_id mismatch")
			}
			if !bytes.Equal(c.ParentSpanId, root.SpanId) {
				t.Errorf("child parent_span_id mismatch")
			}
		}
	}
}

func TestLogs_ValidOTLPBytes_AndEventName(t *testing.T) {
	g := New(7)
	req := g.LogsPayload(15)
	roundtripProto(t, req, &collogspb.ExportLogsServiceRequest{})

	recs := req.ResourceLogs[0].ScopeLogs[0].LogRecords
	if len(recs) != 15 {
		t.Fatalf("expected 15 logs, got %d", len(recs))
	}
	for i, r := range recs {
		if r.EventName == "" {
			t.Errorf("log[%d] missing event_name", i)
		}
		if r.SeverityNumber == logspb.SeverityNumber_SEVERITY_NUMBER_UNSPECIFIED {
			t.Errorf("log[%d] severity unspecified", i)
		}
		if r.Body == nil || r.Body.GetStringValue() == "" {
			t.Errorf("log[%d] empty body", i)
		}
	}
}

func TestMetrics_AllSixCategoriesValid(t *testing.T) {
	g := New(99)

	// Cover all six categories explicitly.
	cases := []struct {
		name   string
		metric *metricspb.Metric
		check  func(*testing.T, *metricspb.Metric)
	}{
		{"gauge", g.Gauge("test.gauge", 5), func(t *testing.T, m *metricspb.Metric) {
			if m.GetGauge() == nil || len(m.GetGauge().DataPoints) != 5 {
				t.Errorf("gauge shape wrong")
			}
		}},
		{"sum", g.Sum("test.sum", 5), func(t *testing.T, m *metricspb.Metric) {
			s := m.GetSum()
			if s == nil || len(s.DataPoints) != 5 {
				t.Fatalf("sum shape wrong")
			}
			if !s.IsMonotonic {
				t.Errorf("expected monotonic sum")
			}
			if s.AggregationTemporality != metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE {
				t.Errorf("wrong temporality")
			}
		}},
		{"histogram", g.Histogram("test.hist", 2, 50, nil), func(t *testing.T, m *metricspb.Metric) {
			h := m.GetHistogram()
			if h == nil {
				t.Fatalf("not a histogram")
			}
			for i, dp := range h.DataPoints {
				if len(dp.BucketCounts) != len(dp.ExplicitBounds)+1 {
					t.Errorf("dp[%d]: bucket_counts=%d bounds=%d (must be bounds+1 per spec)",
						i, len(dp.BucketCounts), len(dp.ExplicitBounds))
				}
				var sum uint64
				for _, c := range dp.BucketCounts {
					sum += c
				}
				if sum != dp.Count {
					t.Errorf("dp[%d]: bucket sum=%d != count=%d", i, sum, dp.Count)
				}
				for j := 1; j < len(dp.ExplicitBounds); j++ {
					if dp.ExplicitBounds[j] <= dp.ExplicitBounds[j-1] {
						t.Errorf("dp[%d]: bounds not strictly ascending", i)
					}
				}
			}
		}},
		{"exponential_histogram", g.ExponentialHistogram("test.exphist", 2, 50, 3), func(t *testing.T, m *metricspb.Metric) {
			eh := m.GetExponentialHistogram()
			if eh == nil {
				t.Fatalf("not an exponential histogram")
			}
			for i, dp := range eh.DataPoints {
				if dp.Scale != 3 {
					t.Errorf("dp[%d]: scale=%d want 3", i, dp.Scale)
				}
				var total uint64 = dp.ZeroCount
				if dp.Positive != nil {
					for _, c := range dp.Positive.BucketCounts {
						total += c
					}
				}
				if dp.Negative != nil {
					for _, c := range dp.Negative.BucketCounts {
						total += c
					}
				}
				if total != dp.Count {
					t.Errorf("dp[%d]: bucket+zero sum=%d != count=%d", i, total, dp.Count)
				}
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, tc.metric)
			req := g.SingleMetricPayload(tc.metric)
			roundtripProto(t, req, &colmetricspb.ExportMetricsServiceRequest{})
		})
	}

	// Also marshal the combined payload (one of each kind together).
	t.Run("combined_payload", func(t *testing.T) {
		req := g.MetricsPayload(3, 3, 2, 30)
		roundtripProto(t, req, &colmetricspb.ExportMetricsServiceRequest{})
		ms := req.ResourceMetrics[0].ScopeMetrics[0].Metrics
		if len(ms) != 4 {
			t.Fatalf("expected 4 metrics in combined payload, got %d", len(ms))
		}
		want := []string{"Gauge", "Sum", "Histogram", "ExponentialHistogram"}
		got := []string{
			typeName(ms[0]),
			typeName(ms[1]),
			typeName(ms[2]),
			typeName(ms[3]),
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("metric[%d]: type=%s want %s", i, got[i], want[i])
			}
		}
	})
}

func typeName(m *metricspb.Metric) string {
	switch m.Data.(type) {
	case *metricspb.Metric_Gauge:
		return "Gauge"
	case *metricspb.Metric_Sum:
		return "Sum"
	case *metricspb.Metric_Histogram:
		return "Histogram"
	case *metricspb.Metric_ExponentialHistogram:
		return "ExponentialHistogram"
	case *metricspb.Metric_Summary:
		return "Summary"
	}
	return "Unknown"
}

func TestDeterminism_SameSeedSameBytes(t *testing.T) {
	g1 := New(1234)
	g2 := New(1234)

	pairs := []struct {
		a, b proto.Message
	}{
		{g1.TracesPayload(1, 3), g2.TracesPayload(1, 3)},
		{g1.LogsPayload(5), g2.LogsPayload(5)},
		{g1.MetricsPayload(2, 2, 1, 20), g2.MetricsPayload(2, 2, 1, 20)},
	}
	for i, p := range pairs {
		ba, err := Marshal(p.a)
		if err != nil {
			t.Fatalf("pair %d: marshal a: %v", i, err)
		}
		bb, err := Marshal(p.b)
		if err != nil {
			t.Fatalf("pair %d: marshal b: %v", i, err)
		}
		if !bytes.Equal(ba, bb) {
			t.Errorf("pair %d: same seed produced different bytes (%d vs %d)", i, len(ba), len(bb))
		}
	}
}

func TestMarshalJSON_AllSix(t *testing.T) {
	g := New(2)
	msgs := []proto.Message{
		g.TracesPayload(1, 2),
		g.LogsPayload(2),
		g.SingleMetricPayload(g.Gauge("", 1)),
		g.SingleMetricPayload(g.Sum("", 1)),
		g.SingleMetricPayload(g.Histogram("", 1, 5, nil)),
		g.SingleMetricPayload(g.ExponentialHistogram("", 1, 5, 3)),
	}
	for i, m := range msgs {
		js, err := MarshalJSON(m)
		if err != nil {
			t.Errorf("payload %d: MarshalJSON failed: %v", i, err)
		}
		if len(js) == 0 {
			t.Errorf("payload %d: empty JSON", i)
		}
	}
}
