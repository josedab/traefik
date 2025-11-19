// Package h2pool provides HTTP/2 connection pooling with multiplexing support
// for backend connections, reducing connection overhead and improving latency
// by reusing persistent connections.
package h2pool

import (
	"crypto/tls"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"golang.org/x/net/http2"
)

// PoolConfig holds configuration for HTTP/2 connection pool.
type PoolConfig struct {
	// MaxConcurrentStreams is the maximum number of concurrent streams per connection.
	// Defaults to 250 if not set.
	MaxConcurrentStreams uint32

	// ConnectionPoolSize is the number of HTTP/2 connections to maintain per host.
	// Defaults to 2 if not set.
	ConnectionPoolSize int

	// PingTimeout is the timeout for HTTP/2 ping frames.
	// Defaults to 15 seconds if not set.
	PingTimeout time.Duration

	// ReadIdleTimeout is the timeout after which a health check using ping frame
	// will be carried out if no frame is received on the connection.
	ReadIdleTimeout time.Duration

	// DialTimeout is the timeout for establishing a connection.
	// Defaults to 30 seconds if not set.
	DialTimeout time.Duration

	// IdleConnTimeout is the timeout for idle connections.
	// Defaults to 90 seconds if not set.
	IdleConnTimeout time.Duration
}

// SetDefaults sets default values for pool configuration.
func (c *PoolConfig) SetDefaults() {
	if c.MaxConcurrentStreams == 0 {
		c.MaxConcurrentStreams = 250
	}
	if c.ConnectionPoolSize == 0 {
		c.ConnectionPoolSize = 2
	}
	if c.PingTimeout == 0 {
		c.PingTimeout = 15 * time.Second
	}
	if c.ReadIdleTimeout == 0 {
		c.ReadIdleTimeout = 0 // Disabled by default
	}
	if c.DialTimeout == 0 {
		c.DialTimeout = 30 * time.Second
	}
	if c.IdleConnTimeout == 0 {
		c.IdleConnTimeout = 90 * time.Second
	}
}

// connectionEntry holds a single HTTP/2 connection and its metadata.
type connectionEntry struct {
	conn      *http2.ClientConn
	createdAt time.Time
	addr      string
}

// Pool manages a pool of HTTP/2 connections for backend communication.
type Pool struct {
	connections map[string][]*connectionEntry
	mu          sync.RWMutex
	config      *PoolConfig
	tlsConfig   *tls.Config
	metrics     *Metrics
	stopCh      chan struct{}
	wg          sync.WaitGroup
}

// NewPool creates a new HTTP/2 connection pool.
func NewPool(config *PoolConfig, tlsConfig *tls.Config, metrics *Metrics) *Pool {
	if config == nil {
		config = &PoolConfig{}
	}
	config.SetDefaults()

	p := &Pool{
		connections: make(map[string][]*connectionEntry),
		config:      config,
		tlsConfig:   tlsConfig,
		metrics:     metrics,
		stopCh:      make(chan struct{}),
	}

	// Start health monitoring
	p.wg.Add(1)
	go p.monitor()

	return p
}

// GetConnection returns an HTTP/2 connection for the given address.
// It will reuse existing connections if available, or create new ones as needed.
func (p *Pool) GetConnection(addr string) (*http2.ClientConn, error) {
	// First, try to get an existing connection
	p.mu.RLock()
	entries, ok := p.connections[addr]
	if ok {
		for _, entry := range entries {
			if entry.conn.CanTakeNewRequest() {
				p.mu.RUnlock()
				if p.metrics != nil {
					p.metrics.StreamsActive.Add(1)
					p.metrics.StreamsTotal.Add(1)
				}
				return entry.conn, nil
			}
		}
	}
	p.mu.RUnlock()

	// Need to create a new connection
	p.mu.Lock()
	defer p.mu.Unlock()

	// Double-check after acquiring write lock
	entries, ok = p.connections[addr]
	if ok {
		for _, entry := range entries {
			if entry.conn.CanTakeNewRequest() {
				if p.metrics != nil {
					p.metrics.StreamsActive.Add(1)
					p.metrics.StreamsTotal.Add(1)
				}
				return entry.conn, nil
			}
		}
	}

	// Check if we've reached the pool size limit for this host
	if ok && len(entries) >= p.config.ConnectionPoolSize {
		// All connections are busy, return the first one and let HTTP/2 handle stream multiplexing
		if len(entries) > 0 && entries[0].conn != nil {
			if p.metrics != nil {
				p.metrics.StreamsActive.Add(1)
				p.metrics.StreamsTotal.Add(1)
			}
			return entries[0].conn, nil
		}
		return nil, fmt.Errorf("all connections to %s are busy and cannot take new requests", addr)
	}

	// Create a new connection
	newConn, err := p.dial(addr)
	if err != nil {
		return nil, fmt.Errorf("failed to dial %s: %w", addr, err)
	}

	// Add to pool
	entry := &connectionEntry{
		conn:      newConn,
		createdAt: time.Now(),
		addr:      addr,
	}

	if p.connections[addr] == nil {
		p.connections[addr] = make([]*connectionEntry, 0, p.config.ConnectionPoolSize)
	}
	p.connections[addr] = append(p.connections[addr], entry)

	if p.metrics != nil {
		p.metrics.ConnectionsActive.Add(1)
		p.metrics.ConnectionsCreated.Add(1)
		p.metrics.StreamsActive.Add(1)
		p.metrics.StreamsTotal.Add(1)
	}

	log.Debug().
		Str("addr", addr).
		Int("poolSize", len(p.connections[addr])).
		Msg("Created new HTTP/2 connection")

	return newConn, nil
}

// dial creates a new HTTP/2 connection to the given address.
func (p *Pool) dial(addr string) (*http2.ClientConn, error) {
	// Create dialer with timeout
	dialer := &net.Dialer{
		Timeout:   p.config.DialTimeout,
		KeepAlive: 30 * time.Second,
	}

	var netConn net.Conn
	var err error

	// Dial with or without TLS
	if p.tlsConfig != nil {
		tlsConfig := p.tlsConfig.Clone()
		// Ensure ALPN is set for HTTP/2
		if len(tlsConfig.NextProtos) == 0 {
			tlsConfig.NextProtos = []string{"h2", "http/1.1"}
		}
		netConn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		netConn, err = dialer.Dial("tcp", addr)
	}

	if err != nil {
		return nil, fmt.Errorf("dial error: %w", err)
	}

	// Create HTTP/2 transport and client connection
	tr := &http2.Transport{
		ReadIdleTimeout: p.config.ReadIdleTimeout,
		PingTimeout:     p.config.PingTimeout,
	}

	// Create HTTP/2 client connection
	clientConn, err := tr.NewClientConn(netConn)
	if err != nil {
		netConn.Close()
		return nil, fmt.Errorf("failed to create HTTP/2 connection: %w", err)
	}

	return clientConn, nil
}

// RemoveConnection removes a connection for the given address.
// This is typically called when a GOAWAY frame is received.
func (p *Pool) RemoveConnection(addr string, conn *http2.ClientConn) {
	p.mu.Lock()
	defer p.mu.Unlock()

	entries, ok := p.connections[addr]
	if !ok {
		return
	}

	// Find and remove the connection
	for i, entry := range entries {
		if entry.conn == conn {
			// Remove from slice
			p.connections[addr] = append(entries[:i], entries[i+1:]...)

			if p.metrics != nil {
				p.metrics.ConnectionsActive.Add(-1)
			}

			log.Debug().
				Str("addr", addr).
				Int("poolSize", len(p.connections[addr])).
				Msg("Removed HTTP/2 connection from pool")
			break
		}
	}

	// Clean up empty entries
	if len(p.connections[addr]) == 0 {
		delete(p.connections, addr)
	}
}

// HandleGoAway handles a GOAWAY frame received from a server.
// It removes the connection from the pool so new requests use a fresh connection.
func (p *Pool) HandleGoAway(addr string, conn *http2.ClientConn) {
	log.Debug().Str("addr", addr).Msg("Handling GOAWAY for HTTP/2 connection")
	p.RemoveConnection(addr, conn)
}

// ReleaseStream decrements the active stream counter.
// Should be called when a request completes.
func (p *Pool) ReleaseStream() {
	if p.metrics != nil {
		p.metrics.StreamsActive.Add(-1)
	}
}

// monitor periodically checks connection health and removes dead connections.
func (p *Pool) monitor() {
	defer p.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			p.cleanupConnections()
		}
	}
}

// cleanupConnections removes dead or unhealthy connections.
func (p *Pool) cleanupConnections() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for addr, entries := range p.connections {
		var healthy []*connectionEntry
		for _, entry := range entries {
			// Check if connection can still accept requests
			if entry.conn.CanTakeNewRequest() {
				healthy = append(healthy, entry)
			} else {
				if p.metrics != nil {
					p.metrics.ConnectionsActive.Add(-1)
				}
				log.Debug().
					Str("addr", addr).
					Msg("Removed unhealthy HTTP/2 connection")
			}
		}

		if len(healthy) > 0 {
			p.connections[addr] = healthy
		} else {
			delete(p.connections, addr)
		}
	}
}

// Close closes all connections in the pool and stops the monitor.
func (p *Pool) Close() error {
	// Stop the monitor
	close(p.stopCh)
	p.wg.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()

	// Close all connections
	for addr, entries := range p.connections {
		for range entries {
			// Note: http2.ClientConn doesn't have a Close method exposed
			// The underlying net.Conn will be closed when the connection is done
			log.Debug().
				Str("addr", addr).
				Msg("Closing HTTP/2 connection")
		}
	}

	p.connections = make(map[string][]*connectionEntry)

	if p.metrics != nil {
		p.metrics.ConnectionsActive.Set(0)
		p.metrics.StreamsActive.Set(0)
	}

	return nil
}

// Stats returns current pool statistics.
func (p *Pool) Stats() PoolStats {
	p.mu.RLock()
	defer p.mu.RUnlock()

	stats := PoolStats{
		TotalHosts:       len(p.connections),
		ConnectionsPerHost: make(map[string]int),
	}

	for addr, entries := range p.connections {
		stats.TotalConnections += len(entries)
		stats.ConnectionsPerHost[addr] = len(entries)

		for _, entry := range entries {
			if entry.conn.CanTakeNewRequest() {
				stats.ActiveConnections++
			}
		}
	}

	return stats
}

// PoolStats holds statistics about the connection pool.
type PoolStats struct {
	TotalHosts         int
	TotalConnections   int
	ActiveConnections  int
	ConnectionsPerHost map[string]int
}
