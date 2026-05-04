// Package testgen produces deterministic, OTLP-shaped synthetic telemetry
// payloads for use in tests, fixtures, and load harnesses. It has zero
// external dependencies; the emitted structs marshal to JSON that is
// structurally compatible with the OTLP/JSON wire format for traces, logs,
// and metrics, but trimmed to the fields most tests assert on.
//
// All generators are seedable so test runs can be reproduced.
package testgen

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"time"
)

// Generator is a seeded source of synthetic telemetry. The zero value is
// not usable; construct via New or NewWithClock.
type Generator struct {
	rng   *rand.Rand
	now   func() time.Time
	seq   uint64 // monotonic sequence used for stable IDs
	svc   string
	scope string
}

// Option configures a Generator.
type Option func(*Generator)

// WithService overrides the synthetic service.name resource attribute.
func WithService(name string) Option { return func(g *Generator) { g.svc = name } }

// WithScope overrides the instrumentation scope name.
func WithScope(name string) Option { return func(g *Generator) { g.scope = name } }

// WithClock overrides the clock used for timestamps. Useful for golden tests.
func WithClock(now func() time.Time) Option { return func(g *Generator) { g.now = now } }

// New returns a Generator seeded by the given seed. Equal seeds + equal
// clocks produce byte-identical payloads.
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

// Resource is a minimal OTLP Resource: a bag of attributes.
type Resource struct {
	Attributes map[string]any `json:"attributes"`
}

// Scope is a minimal OTLP InstrumentationScope.
type Scope struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (g *Generator) resource() Resource {
	return Resource{Attributes: map[string]any{
		"service.name":           g.svc,
		"service.instance.id":    fmt.Sprintf("instance-%d", g.rng.IntN(8)),
		"deployment.environment": "test",
	}}
}

func (g *Generator) scopeInfo() Scope {
	return Scope{Name: g.scope, Version: "0.0.0-synthetic"}
}

// nextID returns a hex-encoded random ID of the given byte length. Trace IDs
// are 16 bytes and span IDs are 8 bytes per OTLP.
func (g *Generator) nextID(nBytes int) string {
	b := make([]byte, nBytes)
	for i := range b {
		b[i] = byte(g.rng.UintN(256))
	}
	return hex.EncodeToString(b)
}

// nextTimestamp advances the internal sequence and returns a deterministic
// nanosecond timestamp derived from the configured clock.
func (g *Generator) nextTimestamp() uint64 {
	g.seq++
	return uint64(g.now().UnixNano()) + g.seq*1_000_000 // 1ms apart
}

// pick returns a deterministic element from xs.
func pick[T any](g *Generator, xs []T) T {
	return xs[g.rng.IntN(len(xs))]
}
