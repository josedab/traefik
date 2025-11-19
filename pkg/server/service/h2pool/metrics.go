package h2pool

import (
	"sync/atomic"
)

// Counter represents a simple counter metric.
type Counter interface {
	Add(delta float64)
}

// Gauge represents a metric that can go up and down.
type Gauge interface {
	Add(delta float64)
	Set(value float64)
}

// Metrics holds all metrics for the HTTP/2 connection pool.
type Metrics struct {
	// ConnectionsActive tracks the number of active HTTP/2 connections.
	ConnectionsActive Gauge
	// ConnectionsCreated tracks the total number of HTTP/2 connections created.
	ConnectionsCreated Counter
	// StreamsActive tracks the number of active HTTP/2 streams.
	StreamsActive Gauge
	// StreamsTotal tracks the total number of HTTP/2 streams created.
	StreamsTotal Counter
}

// NewMetrics creates a new Metrics instance with the given gauges and counters.
func NewMetrics(connectionsActive Gauge, connectionsCreated Counter, streamsActive Gauge, streamsTotal Counter) *Metrics {
	return &Metrics{
		ConnectionsActive:  connectionsActive,
		ConnectionsCreated: connectionsCreated,
		StreamsActive:      streamsActive,
		StreamsTotal:       streamsTotal,
	}
}

// NoopMetrics returns a Metrics instance that does nothing.
// Use this when metrics are disabled.
func NoopMetrics() *Metrics {
	return &Metrics{
		ConnectionsActive:  &noopGauge{},
		ConnectionsCreated: &noopCounter{},
		StreamsActive:      &noopGauge{},
		StreamsTotal:       &noopCounter{},
	}
}

// noopCounter is a Counter that does nothing.
type noopCounter struct{}

func (n *noopCounter) Add(_ float64) {}

// noopGauge is a Gauge that does nothing.
type noopGauge struct{}

func (n *noopGauge) Add(_ float64) {}
func (n *noopGauge) Set(_ float64) {}

// AtomicGauge is a thread-safe gauge implementation using atomic operations.
type AtomicGauge struct {
	value int64
}

// NewAtomicGauge creates a new AtomicGauge.
func NewAtomicGauge() *AtomicGauge {
	return &AtomicGauge{}
}

// Add adds delta to the gauge value.
func (g *AtomicGauge) Add(delta float64) {
	atomic.AddInt64(&g.value, int64(delta))
}

// Set sets the gauge to the given value.
func (g *AtomicGauge) Set(value float64) {
	atomic.StoreInt64(&g.value, int64(value))
}

// Value returns the current gauge value.
func (g *AtomicGauge) Value() int64 {
	return atomic.LoadInt64(&g.value)
}

// AtomicCounter is a thread-safe counter implementation using atomic operations.
type AtomicCounter struct {
	value int64
}

// NewAtomicCounter creates a new AtomicCounter.
func NewAtomicCounter() *AtomicCounter {
	return &AtomicCounter{}
}

// Add adds delta to the counter value.
func (c *AtomicCounter) Add(delta float64) {
	atomic.AddInt64(&c.value, int64(delta))
}

// Value returns the current counter value.
func (c *AtomicCounter) Value() int64 {
	return atomic.LoadInt64(&c.value)
}
