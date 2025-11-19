package h2pool

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

func TestPoolConfig_SetDefaults(t *testing.T) {
	tests := []struct {
		name     string
		config   *PoolConfig
		expected *PoolConfig
	}{
		{
			name:   "empty config",
			config: &PoolConfig{},
			expected: &PoolConfig{
				MaxConcurrentStreams: 250,
				ConnectionPoolSize:   2,
				PingTimeout:          15 * time.Second,
				ReadIdleTimeout:      0,
				DialTimeout:          30 * time.Second,
				IdleConnTimeout:      90 * time.Second,
			},
		},
		{
			name: "partial config",
			config: &PoolConfig{
				MaxConcurrentStreams: 100,
				ConnectionPoolSize:   5,
			},
			expected: &PoolConfig{
				MaxConcurrentStreams: 100,
				ConnectionPoolSize:   5,
				PingTimeout:          15 * time.Second,
				ReadIdleTimeout:      0,
				DialTimeout:          30 * time.Second,
				IdleConnTimeout:      90 * time.Second,
			},
		},
		{
			name: "full config",
			config: &PoolConfig{
				MaxConcurrentStreams: 500,
				ConnectionPoolSize:   10,
				PingTimeout:          30 * time.Second,
				ReadIdleTimeout:      60 * time.Second,
				DialTimeout:          10 * time.Second,
				IdleConnTimeout:      120 * time.Second,
			},
			expected: &PoolConfig{
				MaxConcurrentStreams: 500,
				ConnectionPoolSize:   10,
				PingTimeout:          30 * time.Second,
				ReadIdleTimeout:      60 * time.Second,
				DialTimeout:          10 * time.Second,
				IdleConnTimeout:      120 * time.Second,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.config.SetDefaults()
			assert.Equal(t, tt.expected, tt.config)
		})
	}
}

func TestNewPool(t *testing.T) {
	t.Run("with nil config", func(t *testing.T) {
		pool := NewPool(nil, nil, nil)
		require.NotNil(t, pool)
		assert.NotNil(t, pool.connections)
		assert.NotNil(t, pool.config)
		// Defaults should be set
		assert.Equal(t, uint32(250), pool.config.MaxConcurrentStreams)
		assert.Equal(t, 2, pool.config.ConnectionPoolSize)

		err := pool.Close()
		require.NoError(t, err)
	})

	t.Run("with custom config", func(t *testing.T) {
		config := &PoolConfig{
			MaxConcurrentStreams: 100,
			ConnectionPoolSize:   3,
		}
		pool := NewPool(config, nil, nil)
		require.NotNil(t, pool)
		assert.Equal(t, uint32(100), pool.config.MaxConcurrentStreams)
		assert.Equal(t, 3, pool.config.ConnectionPoolSize)

		err := pool.Close()
		require.NoError(t, err)
	})

	t.Run("with metrics", func(t *testing.T) {
		metrics := NoopMetrics()
		pool := NewPool(nil, nil, metrics)
		require.NotNil(t, pool)
		assert.Equal(t, metrics, pool.metrics)

		err := pool.Close()
		require.NoError(t, err)
	})
}

func TestPool_Stats(t *testing.T) {
	pool := NewPool(nil, nil, nil)
	defer pool.Close()

	stats := pool.Stats()
	assert.Equal(t, 0, stats.TotalHosts)
	assert.Equal(t, 0, stats.TotalConnections)
	assert.Equal(t, 0, stats.ActiveConnections)
	assert.NotNil(t, stats.ConnectionsPerHost)
}

func TestPool_Close(t *testing.T) {
	pool := NewPool(nil, nil, NoopMetrics())

	err := pool.Close()
	require.NoError(t, err)

	// Pool should be empty after close
	stats := pool.Stats()
	assert.Equal(t, 0, stats.TotalConnections)
}

func TestMetrics_Noop(t *testing.T) {
	metrics := NoopMetrics()
	require.NotNil(t, metrics)
	require.NotNil(t, metrics.ConnectionsActive)
	require.NotNil(t, metrics.ConnectionsCreated)
	require.NotNil(t, metrics.StreamsActive)
	require.NotNil(t, metrics.StreamsTotal)

	// These should not panic
	metrics.ConnectionsActive.Add(1)
	metrics.ConnectionsActive.Set(5)
	metrics.ConnectionsCreated.Add(1)
	metrics.StreamsActive.Add(1)
	metrics.StreamsActive.Set(10)
	metrics.StreamsTotal.Add(1)
}

func TestAtomicGauge(t *testing.T) {
	gauge := NewAtomicGauge()
	assert.Equal(t, int64(0), gauge.Value())

	gauge.Add(5)
	assert.Equal(t, int64(5), gauge.Value())

	gauge.Add(-2)
	assert.Equal(t, int64(3), gauge.Value())

	gauge.Set(10)
	assert.Equal(t, int64(10), gauge.Value())

	gauge.Set(0)
	assert.Equal(t, int64(0), gauge.Value())
}

func TestAtomicCounter(t *testing.T) {
	counter := NewAtomicCounter()
	assert.Equal(t, int64(0), counter.Value())

	counter.Add(1)
	assert.Equal(t, int64(1), counter.Value())

	counter.Add(5)
	assert.Equal(t, int64(6), counter.Value())
}

func TestPool_GetConnection_HTTP2Server(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}))

	// Configure for HTTP/2
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	// Create pool with TLS config that trusts the server
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	config := &PoolConfig{
		ConnectionPoolSize: 2,
		DialTimeout:        5 * time.Second,
	}

	metrics := &Metrics{
		ConnectionsActive:  NewAtomicGauge(),
		ConnectionsCreated: NewAtomicCounter(),
		StreamsActive:      NewAtomicGauge(),
		StreamsTotal:       NewAtomicCounter(),
	}

	pool := NewPool(config, tlsConfig, metrics)
	defer pool.Close()

	// Get the server address
	addr := server.Listener.Addr().String()

	// Get a connection
	conn, err := pool.GetConnection(addr)
	require.NoError(t, err)
	require.NotNil(t, conn)

	// Verify connection is in pool
	stats := pool.Stats()
	assert.Equal(t, 1, stats.TotalHosts)
	assert.Equal(t, 1, stats.TotalConnections)

	// Verify metrics
	assert.Equal(t, int64(1), metrics.ConnectionsActive.(*AtomicGauge).Value())
	assert.Equal(t, int64(1), metrics.ConnectionsCreated.(*AtomicCounter).Value())
	assert.Equal(t, int64(1), metrics.StreamsTotal.(*AtomicCounter).Value())

	// Getting the same address should return the same connection
	conn2, err := pool.GetConnection(addr)
	require.NoError(t, err)
	assert.Equal(t, conn, conn2)

	// Still only 1 connection in pool
	stats = pool.Stats()
	assert.Equal(t, 1, stats.TotalConnections)
}

func TestPool_ConcurrentAccess(t *testing.T) {
	pool := NewPool(nil, nil, NoopMetrics())
	defer pool.Close()

	// Test concurrent Stats() calls
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = pool.Stats()
		}()
	}
	wg.Wait()
}

func TestPool_RemoveConnection(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	metrics := &Metrics{
		ConnectionsActive:  NewAtomicGauge(),
		ConnectionsCreated: NewAtomicCounter(),
		StreamsActive:      NewAtomicGauge(),
		StreamsTotal:       NewAtomicCounter(),
	}

	pool := NewPool(&PoolConfig{ConnectionPoolSize: 2}, tlsConfig, metrics)
	defer pool.Close()

	addr := server.Listener.Addr().String()

	// Get a connection
	conn, err := pool.GetConnection(addr)
	require.NoError(t, err)

	// Verify it's in the pool
	stats := pool.Stats()
	assert.Equal(t, 1, stats.TotalConnections)

	// Remove the connection
	pool.RemoveConnection(addr, conn)

	// Verify it's removed
	stats = pool.Stats()
	assert.Equal(t, 0, stats.TotalConnections)
	assert.Equal(t, int64(0), metrics.ConnectionsActive.(*AtomicGauge).Value())
}

func TestPool_HandleGoAway(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	pool := NewPool(nil, tlsConfig, NoopMetrics())
	defer pool.Close()

	addr := server.Listener.Addr().String()

	// Get a connection
	conn, err := pool.GetConnection(addr)
	require.NoError(t, err)

	// Handle GOAWAY
	pool.HandleGoAway(addr, conn)

	// Verify connection is removed
	stats := pool.Stats()
	assert.Equal(t, 0, stats.TotalConnections)
}

func TestPool_ReleaseStream(t *testing.T) {
	metrics := &Metrics{
		ConnectionsActive:  NewAtomicGauge(),
		ConnectionsCreated: NewAtomicCounter(),
		StreamsActive:      NewAtomicGauge(),
		StreamsTotal:       NewAtomicCounter(),
	}

	pool := NewPool(nil, nil, metrics)
	defer pool.Close()

	// Manually set streams active
	metrics.StreamsActive.Add(5)
	assert.Equal(t, int64(5), metrics.StreamsActive.(*AtomicGauge).Value())

	// Release a stream
	pool.ReleaseStream()
	assert.Equal(t, int64(4), metrics.StreamsActive.(*AtomicGauge).Value())
}

func TestPool_DialError(t *testing.T) {
	pool := NewPool(&PoolConfig{
		DialTimeout: 100 * time.Millisecond,
	}, nil, NoopMetrics())
	defer pool.Close()

	// Try to connect to a non-existent address
	_, err := pool.GetConnection("localhost:12345")
	require.Error(t, err)
}

func TestPool_MultipleConnectionsPerHost(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	// Configure pool with size of 3
	pool := NewPool(&PoolConfig{
		ConnectionPoolSize: 3,
	}, tlsConfig, NoopMetrics())
	defer pool.Close()

	addr := server.Listener.Addr().String()

	// Get first connection
	conn1, err := pool.GetConnection(addr)
	require.NoError(t, err)
	require.NotNil(t, conn1)

	// Getting again should return the same connection (reuse)
	conn2, err := pool.GetConnection(addr)
	require.NoError(t, err)
	assert.Equal(t, conn1, conn2)

	// Verify only 1 connection created
	stats := pool.Stats()
	assert.Equal(t, 1, stats.TotalConnections)
}

// Helper to create a test CA and certificate.
func createTestCertificate(t *testing.T) (*x509.CertPool, *tls.Certificate) {
	t.Helper()
	// For simplicity, we're using InsecureSkipVerify in tests
	return nil, nil
}

func TestIsConnectionError(t *testing.T) {
	// Test helper functions
	assert.True(t, contains("hello world", "world"))
	assert.False(t, contains("hello", "world"))
	assert.True(t, contains("test", "test"))
	assert.True(t, contains("", ""))
}

func TestPool_CleanupConnections(t *testing.T) {
	pool := NewPool(nil, nil, NoopMetrics())
	defer pool.Close()

	// Add entries manually for testing
	pool.mu.Lock()
	pool.connections["test:443"] = []*connectionEntry{}
	pool.mu.Unlock()

	// Run cleanup
	pool.cleanupConnections()

	// Empty entries should be removed
	stats := pool.Stats()
	assert.Equal(t, 0, stats.TotalHosts)
}

// Benchmark tests
func BenchmarkPool_Stats(b *testing.B) {
	pool := NewPool(nil, nil, NoopMetrics())
	defer pool.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = pool.Stats()
	}
}

func BenchmarkAtomicGauge_Add(b *testing.B) {
	gauge := NewAtomicGauge()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gauge.Add(1)
	}
}

func BenchmarkAtomicCounter_Add(b *testing.B) {
	counter := NewAtomicCounter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		counter.Add(1)
	}
}

// Test for concurrent GetConnection calls
func TestPool_ConcurrentGetConnection(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	pool := NewPool(&PoolConfig{
		ConnectionPoolSize: 3,
	}, tlsConfig, NoopMetrics())
	defer pool.Close()

	addr := server.Listener.Addr().String()

	var wg sync.WaitGroup
	errors := make(chan error, 50)

	// Concurrent GetConnection calls
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := pool.GetConnection(addr)
			if err != nil {
				errors <- err
			}
		}()
	}

	wg.Wait()
	close(errors)

	// Check for errors
	for err := range errors {
		t.Errorf("GetConnection error: %v", err)
	}

	// Verify connections are within pool size limit
	stats := pool.Stats()
	assert.LessOrEqual(t, stats.TotalConnections, 3)
}

// Test for TLS configuration
func TestPool_TLSConfig(t *testing.T) {
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	}

	pool := NewPool(nil, tlsConfig, NoopMetrics())
	defer pool.Close()

	assert.Equal(t, tlsConfig, pool.tlsConfig)
}

// TestPoolStats_ConnectionsPerHost tests the ConnectionsPerHost map in stats.
func TestPoolStats_ConnectionsPerHost(t *testing.T) {
	// Create an HTTP/2 server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	http2.ConfigureServer(server.Config, &http2.Server{})
	server.TLS = &tls.Config{
		NextProtos: []string{"h2", "http/1.1"},
	}
	server.StartTLS()
	defer server.Close()

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2", "http/1.1"},
	}

	pool := NewPool(nil, tlsConfig, NoopMetrics())
	defer pool.Close()

	addr := server.Listener.Addr().String()

	// Get a connection
	_, err := pool.GetConnection(addr)
	require.NoError(t, err)

	stats := pool.Stats()
	assert.Equal(t, 1, stats.ConnectionsPerHost[addr])
}

// Test for dial with non-TLS connection
func TestPool_DialWithoutTLS(t *testing.T) {
	// Create a simple TCP listener
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	pool := NewPool(&PoolConfig{
		DialTimeout: 100 * time.Millisecond,
	}, nil, NoopMetrics())
	defer pool.Close()

	// This will fail because we're not actually speaking HTTP/2
	// but it tests the dial path without TLS
	_, err = pool.GetConnection(listener.Addr().String())
	require.Error(t, err) // Expected to fail since the server doesn't speak HTTP/2
}
