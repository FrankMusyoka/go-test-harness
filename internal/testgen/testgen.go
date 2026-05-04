// Package testgen produces synthetic, OTLP-spec-conformant telemetry
// payloads for use in tests, fixtures, and load harnesses.
//
// It uses the official go.opentelemetry.io/proto/otlp types so all output
// is guaranteed to match the OTel wire schema. Each generator returns a
// strongly-typed *Export*ServiceRequest that can be serialized to valid
// OTLP/protobuf bytes via Marshal, or to OTLP/JSON via MarshalJSON.
//
// Six payload categories are supported:
//
//  1. Traces (spans)
//  2. Logs (with event_name)
//  3. Gauge metrics
//  4. Sum (counter) metrics
//  5. Explicit-bucket Histogram metrics
//  6. ExponentialHistogram metrics
//
// All generators are seedable; given the same seed and clock they produce
// byte-identical payloads, suitable for golden tests.
package testgen

import (
	"math/rand/v2"
	"time"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
)

// Generator is a seeded source of synthetic telemetry. Construct via New.
type Generator struct {
	rng   *rand.Rand
	now   func() time.Time
	seq   uint64
	svc   string
	scope string
}

// Option configures a Generator.
type Option func(*Generator)

// WithService overrides the synthetic service.name resource attribute.
func WithService(name string) Option { return func(g *Generator) { g.svc = name } }

// WithScope overrides the instrumentation scope name.
func WithScope(name string) Option { return func(g *Generator) { g.scope = name } }

// WithClock overrides the clock used for timestamps.
func WithClock(now func() time.Time) Option { return func(g *Generator) { g.now = now } }

// New returns a Generator seeded by the given seed.
func New(seed uint64, opts ...Option) *Generator {
	g := &Generator{
		rng:   rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15)),
		now:   func() time.Time { return time.Unix(1_700_000_000, 0).UTC() },
		svc:   "synthetic-service",
		scope: "github.com/example/go-test-harness/testgen",
	}
	for _, o := range opts {
		o(g)
	}
	return g
}

// nextID returns a random ID of the given byte length. Trace IDs are
// 16 bytes and span IDs are 8 bytes per the OTLP spec.
func (g *Generator) nextID(nBytes int) []byte {
	b := make([]byte, nBytes)
	for i := range b {
		b[i] = byte(g.rng.UintN(256))
	}
	return b
}

// nextTimestamp returns a deterministic, monotonically increasing
// nanosecond timestamp derived from the configured clock.
func (g *Generator) nextTimestamp() uint64 {
	g.seq++
	return uint64(g.now().UnixNano()) + g.seq*1_000_000 // 1ms apart
}

func (g *Generator) resource() *resourcepb.Resource {
	return &resourcepb.Resource{
		Attributes: []*commonpb.KeyValue{
			kvString("service.name", g.svc),
			kvString("service.instance.id", "instance-0"),
			kvString("deployment.environment", "test"),
			kvString("telemetry.sdk.language", "go"),
			kvString("telemetry.sdk.name", "synthetic"),
		},
	}
}

func (g *Generator) scopeInfo() *commonpb.InstrumentationScope {
	return &commonpb.InstrumentationScope{
		Name:    g.scope,
		Version: "0.0.0-synthetic",
	}
}

// kvString builds a string-valued OTLP KeyValue.
func kvString(k, v string) *commonpb.KeyValue {
	return &commonpb.KeyValue{
		Key:   k,
		Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}},
	}
}

// kvInt builds an int64-valued OTLP KeyValue.
func kvInt(k string, v int64) *commonpb.KeyValue {
	return &commonpb.KeyValue{
		Key:   k,
		Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: v}},
	}
}

// pick returns a deterministic element from xs.
func pick[T any](g *Generator, xs []T) T {
	return xs[g.rng.IntN(len(xs))]
}
