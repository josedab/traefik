// Package splice provides zero-copy data transfer using the Linux splice() system call.
package splice

import (
	"io"
	"net"
	"sync"
)

// Copier provides zero-copy data transfer between network connections.
// On Linux, it uses the splice() system call for efficient kernel-to-kernel
// data transfer. On other platforms, it falls back to standard io.Copy.
type Copier interface {
	// Copy transfers data from src to dst, returning the number of bytes transferred.
	// It may return io.EOF when the source connection is closed.
	Copy(dst, src net.Conn) (int64, error)

	// Close releases any resources held by the copier.
	Close() error
}

// Config holds configuration for splice operations.
type Config struct {
	// Enabled controls whether splice is used (only effective on Linux).
	Enabled bool `description:"Enable zero-copy proxying with splice()." json:"enabled,omitempty" toml:"enabled,omitempty" yaml:"enabled,omitempty" export:"true"`

	// MinSize is the minimum transfer size in bytes to use splice.
	// Below this threshold, standard io.Copy is used to avoid splice overhead.
	// Default: 32768 (32KB)
	MinSize int64 `description:"Minimum size in bytes to use splice (default 32768)." json:"minSize,omitempty" toml:"minSize,omitempty" yaml:"minSize,omitempty" export:"true"`
}

// DefaultConfig returns the default splice configuration.
func DefaultConfig() *Config {
	return &Config{
		Enabled: true,
		MinSize: 32768, // 32KB
	}
}

// Metrics tracks splice operation statistics.
type Metrics struct {
	mu              sync.RWMutex
	totalBytes      int64
	totalOperations int64
	fallbackCount   int64
	spliceCount     int64
	errorCount      int64
}

// NewMetrics creates a new Metrics instance.
func NewMetrics() *Metrics {
	return &Metrics{}
}

// RecordTransfer records a successful transfer operation.
func (m *Metrics) RecordTransfer(bytes int64, usedSplice bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.totalBytes += bytes
	m.totalOperations++
	if usedSplice {
		m.spliceCount++
	} else {
		m.fallbackCount++
	}
}

// RecordError records a transfer error.
func (m *Metrics) RecordError() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errorCount++
}

// Stats returns the current metrics.
func (m *Metrics) Stats() (totalBytes, totalOps, spliceOps, fallbackOps, errors int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.totalBytes, m.totalOperations, m.spliceCount, m.fallbackCount, m.errorCount
}

// Pool manages a pool of reusable Copiers to reduce allocation overhead.
type Pool struct {
	pool    sync.Pool
	metrics *Metrics
}

// NewPool creates a new Copier pool.
func NewPool(metrics *Metrics) *Pool {
	p := &Pool{
		metrics: metrics,
	}
	p.pool = sync.Pool{
		New: func() interface{} {
			copier, err := NewCopier()
			if err != nil {
				// Fall back to standard copier on error
				return &standardCopier{}
			}
			return copier
		},
	}
	return p
}

// Get retrieves a Copier from the pool.
func (p *Pool) Get() Copier {
	return p.pool.Get().(Copier)
}

// Put returns a Copier to the pool.
func (p *Pool) Put(c Copier) {
	p.pool.Put(c)
}

// standardCopier provides a fallback using io.Copy.
type standardCopier struct{}

func (s *standardCopier) Copy(dst, src net.Conn) (int64, error) {
	return io.Copy(dst, src)
}

func (s *standardCopier) Close() error {
	return nil
}

// IsSupported returns whether splice is supported on the current platform.
func IsSupported() bool {
	return isSpliceSupported()
}

// CanUseSplice determines if splice can be used for the given connection.
func CanUseSplice(conn net.Conn) bool {
	if !IsSupported() {
		return false
	}
	return canSpliceConn(conn)
}
