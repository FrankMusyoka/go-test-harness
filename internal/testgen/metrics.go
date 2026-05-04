package testgen

import (
	"math"
	"sort"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// DefaultHistogramBoundsMs is a typical set of HTTP-latency-style explicit
// bucket bounds in milliseconds.
var DefaultHistogramBoundsMs = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

func (g *Generator) defaultDPAttrs() []*commonpb.KeyValue {
	return []*commonpb.KeyValue{
		kvString("http.route", pick(g, []string{"/api/users", "/api/orders", "/healthz"})),
		kvString("http.method", pick(g, []string{"GET", "POST"})),
	}
}

// Gauge returns a synthetic OTLP Gauge metric with `points` data points.
func (g *Generator) Gauge(name string, points int) *metricspb.Metric {
	if name == "" {
		name = "synthetic.cpu.utilization"
	}
	if points < 1 {
		points = 1
	}
	dps := make([]*metricspb.NumberDataPoint, 0, points)
	for i := 0; i < points; i++ {
		dps = append(dps, &metricspb.NumberDataPoint{
			TimeUnixNano: g.nextTimestamp(),
			Value:        &metricspb.NumberDataPoint_AsDouble{AsDouble: g.rng.Float64() * 100},
			Attributes:   g.defaultDPAttrs(),
		})
	}
	return &metricspb.Metric{
		Name:        name,
		Description: "synthetic gauge",
		Unit:        "1",
		Data:        &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: dps}},
	}
}

// Sum returns a synthetic OTLP Sum (counter) metric. Monotonic, cumulative.
func (g *Generator) Sum(name string, points int) *metricspb.Metric {
	if name == "" {
		name = "synthetic.requests"
	}
	if points < 1 {
		points = 1
	}
	start := g.nextTimestamp()
	var cumulative int64
	dps := make([]*metricspb.NumberDataPoint, 0, points)
	for i := 0; i < points; i++ {
		cumulative += int64(g.rng.IntN(100) + 1)
		dps = append(dps, &metricspb.NumberDataPoint{
			StartTimeUnixNano: start,
			TimeUnixNano:      g.nextTimestamp(),
			Value:             &metricspb.NumberDataPoint_AsInt{AsInt: cumulative},
			Attributes:        g.defaultDPAttrs(),
		})
	}
	return &metricspb.Metric{
		Name:        name,
		Description: "synthetic monotonic counter",
		Unit:        "1",
		Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{
			DataPoints:             dps,
			IsMonotonic:            true,
			AggregationTemporality: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		}},
	}
}

// Histogram returns a synthetic explicit-bucket Histogram metric. If
// bounds is nil, DefaultHistogramBoundsMs is used.
func (g *Generator) Histogram(name string, points, samplesPerPoint int, bounds []float64) *metricspb.Metric {
	if name == "" {
		name = "synthetic.http.server.duration"
	}
	if points < 1 {
		points = 1
	}
	if samplesPerPoint < 1 {
		samplesPerPoint = 1
	}
	if bounds == nil {
		bounds = DefaultHistogramBoundsMs
	}
	sortedBounds := append([]float64(nil), bounds...)
	sort.Float64s(sortedBounds)

	dps := make([]*metricspb.HistogramDataPoint, 0, points)
	for i := 0; i < points; i++ {
		start := g.nextTimestamp()
		end := start + 60_000_000_000

		buckets := make([]uint64, len(sortedBounds)+1)
		var sum, mn, mx float64
		first := true
		for j := 0; j < samplesPerPoint; j++ {
			v := g.heavyTailSample()
			sum += v
			if first || v < mn {
				mn = v
			}
			if first || v > mx {
				mx = v
			}
			first = false
			idx := sort.SearchFloat64s(sortedBounds, v)
			buckets[idx]++
		}
		dps = append(dps, &metricspb.HistogramDataPoint{
			StartTimeUnixNano: start,
			TimeUnixNano:      end,
			Count:             uint64(samplesPerPoint),
			Sum:               &sum,
			Min:               &mn,
			Max:               &mx,
			BucketCounts:      buckets,
			ExplicitBounds:    sortedBounds,
			Attributes:        g.defaultDPAttrs(),
		})
	}
	return &metricspb.Metric{
		Name:        name,
		Description: "synthetic latency histogram",
		Unit:        "ms",
		Data: &metricspb.Metric_Histogram{Histogram: &metricspb.Histogram{
			DataPoints:             dps,
			AggregationTemporality: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		}},
	}
}

// ExponentialHistogram returns a synthetic OTLP ExponentialHistogram with
// the given scale (resolution). Positive samples only.
func (g *Generator) ExponentialHistogram(name string, points, samplesPerPoint int, scale int32) *metricspb.Metric {
	if name == "" {
		name = "synthetic.http.server.duration.exp"
	}
	if points < 1 {
		points = 1
	}
	if samplesPerPoint < 1 {
		samplesPerPoint = 1
	}
	// Bucket index for value v at given scale: floor(log2(v) * 2^scale).
	base := math.Exp2(math.Exp2(float64(-scale)))
	_ = base // documentation; use direct formula below.

	dps := make([]*metricspb.ExponentialHistogramDataPoint, 0, points)
	for i := 0; i < points; i++ {
		start := g.nextTimestamp()
		end := start + 60_000_000_000

		var zeroCount uint64
		idxToCount := map[int32]uint64{}
		var sum, mn, mx float64
		first := true
		for j := 0; j < samplesPerPoint; j++ {
			v := g.heavyTailSample()
			sum += v
			if first || v < mn {
				mn = v
			}
			if first || v > mx {
				mx = v
			}
			first = false
			if v <= 0 {
				zeroCount++
				continue
			}
			idx := int32(math.Floor(math.Log2(v) * math.Exp2(float64(scale))))
			idxToCount[idx]++
		}
		// Compact the sparse map to a contiguous bucket_counts array
		// starting at the minimum index (the OTLP `offset`).
		var minIdx int32 = math.MaxInt32
		var maxIdx int32 = math.MinInt32
		for k := range idxToCount {
			if k < minIdx {
				minIdx = k
			}
			if k > maxIdx {
				maxIdx = k
			}
		}
		var positive *metricspb.ExponentialHistogramDataPoint_Buckets
		if len(idxToCount) > 0 {
			counts := make([]uint64, maxIdx-minIdx+1)
			for k, c := range idxToCount {
				counts[k-minIdx] = c
			}
			positive = &metricspb.ExponentialHistogramDataPoint_Buckets{
				Offset:       minIdx,
				BucketCounts: counts,
			}
		} else {
			positive = &metricspb.ExponentialHistogramDataPoint_Buckets{}
		}

		dps = append(dps, &metricspb.ExponentialHistogramDataPoint{
			StartTimeUnixNano: start,
			TimeUnixNano:      end,
			Count:             uint64(samplesPerPoint),
			Sum:               &sum,
			Min:               &mn,
			Max:               &mx,
			Scale:             scale,
			ZeroCount:         zeroCount,
			Positive:          positive,
			Negative:          &metricspb.ExponentialHistogramDataPoint_Buckets{},
			Attributes:        g.defaultDPAttrs(),
		})
	}
	return &metricspb.Metric{
		Name:        name,
		Description: "synthetic exponential histogram",
		Unit:        "ms",
		Data: &metricspb.Metric_ExponentialHistogram{ExponentialHistogram: &metricspb.ExponentialHistogram{
			DataPoints:             dps,
			AggregationTemporality: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		}},
	}
}

// heavyTailSample produces a positive log-tailed sample in milliseconds.
func (g *Generator) heavyTailSample() float64 {
	u := g.rng.Float64()
	if u < 1e-6 {
		u = 1e-6
	}
	v := 5.0 / (u * u)
	if v > 10_000 {
		v = 10_000
	}
	return v
}

// MetricsPayload returns an OTLP ExportMetricsServiceRequest containing
// one of each of the four metric kinds (gauge, sum, histogram,
// exponential histogram) under a single resource/scope.
func (g *Generator) MetricsPayload(gaugePts, sumPts, histPts, samplesPerHist int) *colmetricspb.ExportMetricsServiceRequest {
	metrics := []*metricspb.Metric{
		g.Gauge("synthetic.cpu.utilization", gaugePts),
		g.Sum("synthetic.requests", sumPts),
		g.Histogram("synthetic.http.server.duration", histPts, samplesPerHist, nil),
		g.ExponentialHistogram("synthetic.http.server.duration.exp", histPts, samplesPerHist, 3),
	}
	return &colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			Resource: g.resource(),
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Scope:   g.scopeInfo(),
				Metrics: metrics,
			}},
		}},
	}
}

// SingleMetricPayload wraps any single Metric in an ExportMetricsServiceRequest.
// Convenient for tests that focus on one of the four metric categories.
func (g *Generator) SingleMetricPayload(m *metricspb.Metric) *colmetricspb.ExportMetricsServiceRequest {
	return &colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{
			Resource: g.resource(),
			ScopeMetrics: []*metricspb.ScopeMetrics{{
				Scope:   g.scopeInfo(),
				Metrics: []*metricspb.Metric{m},
			}},
		}},
	}
}
