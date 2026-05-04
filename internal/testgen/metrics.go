package testgen

import "sort"

// AggregationTemporality follows OTLP enum.
type AggregationTemporality string

const (
	TemporalityCumulative AggregationTemporality = "AGGREGATION_TEMPORALITY_CUMULATIVE"
	TemporalityDelta      AggregationTemporality = "AGGREGATION_TEMPORALITY_DELTA"
)

// NumberDataPoint is a single gauge sample (OTLP NumberDataPoint).
type NumberDataPoint struct {
	StartTimeUnixNano uint64         `json:"startTimeUnixNano,omitempty"`
	TimeUnixNano      uint64         `json:"timeUnixNano"`
	AsDouble          float64        `json:"asDouble"`
	Attributes        map[string]any `json:"attributes,omitempty"`
}

// Gauge is an OTLP Gauge metric body.
type Gauge struct {
	DataPoints []NumberDataPoint `json:"dataPoints"`
}

// HistogramDataPoint is a single histogram sample (OTLP HistogramDataPoint).
type HistogramDataPoint struct {
	StartTimeUnixNano uint64         `json:"startTimeUnixNano"`
	TimeUnixNano      uint64         `json:"timeUnixNano"`
	Count             uint64         `json:"count"`
	Sum               float64        `json:"sum"`
	Min               float64        `json:"min"`
	Max               float64        `json:"max"`
	BucketCounts      []uint64       `json:"bucketCounts"`
	ExplicitBounds    []float64      `json:"explicitBounds"`
	Attributes        map[string]any `json:"attributes,omitempty"`
}

// Histogram is an OTLP Histogram metric body.
type Histogram struct {
	AggregationTemporality AggregationTemporality `json:"aggregationTemporality"`
	DataPoints             []HistogramDataPoint   `json:"dataPoints"`
}

// Metric is a minimal OTLP Metric. Exactly one of Gauge or Histogram is set.
type Metric struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Unit        string     `json:"unit,omitempty"`
	Gauge       *Gauge     `json:"gauge,omitempty"`
	Histogram   *Histogram `json:"histogram,omitempty"`
}

// ScopeMetrics groups metrics under an InstrumentationScope.
type ScopeMetrics struct {
	Scope   Scope    `json:"scope"`
	Metrics []Metric `json:"metrics"`
}

// ResourceMetrics is the top-level OTLP metrics container.
type ResourceMetrics struct {
	Resource     Resource       `json:"resource"`
	ScopeMetrics []ScopeMetrics `json:"scopeMetrics"`
}

// MetricsPayload is what an OTLP metrics exporter would send.
type MetricsPayload struct {
	ResourceMetrics []ResourceMetrics `json:"resourceMetrics"`
}

// DefaultHistogramBounds is a set of sensible default explicit bucket
// boundaries (in milliseconds) suitable for HTTP latency-style histograms.
var DefaultHistogramBounds = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

// Gauge returns a synthetic gauge metric with `points` data points.
// `name` becomes the metric name; if empty, "synthetic.gauge" is used.
func (g *Generator) Gauge(name string, points int) Metric {
	if name == "" {
		name = "synthetic.gauge"
	}
	if points < 1 {
		points = 1
	}
	dps := make([]NumberDataPoint, 0, points)
	for i := 0; i < points; i++ {
		dps = append(dps, NumberDataPoint{
			TimeUnixNano: g.nextTimestamp(),
			AsDouble:     g.rng.Float64() * 100, // 0..100
			Attributes: map[string]any{
				"host":   pick(g, []string{"host-a", "host-b", "host-c"}),
				"region": pick(g, []string{"us-east-1", "eu-west-1"}),
			},
		})
	}
	return Metric{
		Name:        name,
		Description: "synthetic gauge",
		Unit:        "1",
		Gauge:       &Gauge{DataPoints: dps},
	}
}

// Histogram returns a synthetic histogram metric. `bounds` are explicit
// bucket upper boundaries; if nil, DefaultHistogramBounds is used. Each
// data point synthesizes `samplesPerPoint` observations drawn from a
// log-normal-ish distribution and then bucketed against `bounds`.
func (g *Generator) Histogram(name string, points, samplesPerPoint int, bounds []float64) Metric {
	if name == "" {
		name = "synthetic.histogram"
	}
	if points < 1 {
		points = 1
	}
	if samplesPerPoint < 1 {
		samplesPerPoint = 1
	}
	if bounds == nil {
		bounds = DefaultHistogramBounds
	}
	// Defensive copy + sort to satisfy OTLP "explicit_bounds must be ascending".
	sortedBounds := append([]float64(nil), bounds...)
	sort.Float64s(sortedBounds)

	dps := make([]HistogramDataPoint, 0, points)
	for i := 0; i < points; i++ {
		start := g.nextTimestamp()
		end := start + 60_000_000_000 // 60s window

		samples := make([]float64, samplesPerPoint)
		for j := range samples {
			// Skewed positive distribution: u^-0.5 style heavy tail, capped.
			u := g.rng.Float64()
			if u < 1e-6 {
				u = 1e-6
			}
			v := 5.0 / (u * u) // ms
			if v > 10_000 {
				v = 10_000
			}
			samples[j] = v
		}

		buckets := make([]uint64, len(sortedBounds)+1)
		var sum, mn, mx float64
		mn = samples[0]
		mx = samples[0]
		for _, v := range samples {
			sum += v
			if v < mn {
				mn = v
			}
			if v > mx {
				mx = v
			}
			idx := sort.SearchFloat64s(sortedBounds, v)
			// SearchFloat64s returns the index where v would be inserted; if
			// v is <= bounds[idx] it belongs in bucket idx (the +Inf bucket
			// at len(bounds) catches values greater than every bound).
			if idx < len(sortedBounds) && v == sortedBounds[idx] {
				// values exactly equal to a bound go into that bucket
			}
			buckets[idx]++
		}

		dps = append(dps, HistogramDataPoint{
			StartTimeUnixNano: start,
			TimeUnixNano:      end,
			Count:             uint64(samplesPerPoint),
			Sum:               sum,
			Min:               mn,
			Max:               mx,
			BucketCounts:      buckets,
			ExplicitBounds:    sortedBounds,
			Attributes: map[string]any{
				"http.route":  pick(g, []string{"/api/users", "/api/orders", "/healthz"}),
				"http.method": pick(g, []string{"GET", "POST"}),
			},
		})
	}
	return Metric{
		Name:        name,
		Description: "synthetic latency histogram",
		Unit:        "ms",
		Histogram: &Histogram{
			AggregationTemporality: TemporalityCumulative,
			DataPoints:             dps,
		},
	}
}

// MetricsPayload returns a payload containing one gauge and one histogram
// under a single resource and scope.
func (g *Generator) MetricsPayload(gaugePoints, histogramPoints, samplesPerHistogramPoint int) MetricsPayload {
	metrics := []Metric{
		g.Gauge("synthetic.cpu.utilization", gaugePoints),
		g.Histogram("synthetic.http.server.duration", histogramPoints, samplesPerHistogramPoint, nil),
	}
	return MetricsPayload{ResourceMetrics: []ResourceMetrics{{
		Resource:     g.resource(),
		ScopeMetrics: []ScopeMetrics{{Scope: g.scopeInfo(), Metrics: metrics}},
	}}}
}
