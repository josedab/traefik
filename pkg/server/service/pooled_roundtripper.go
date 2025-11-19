package service

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/traefik/traefik/v3/pkg/config/dynamic"
	"github.com/traefik/traefik/v3/pkg/server/service/h2pool"
	"golang.org/x/net/http/httpguts"
	"golang.org/x/net/http2"
)

// pooledRoundTripper is an HTTP/2 round tripper that uses connection pooling
// with multiplexing for improved performance.
type pooledRoundTripper struct {
	pool       *h2pool.Pool
	http1      *http.Transport
	h2c        *h2cTransportWrapper
	alpnCache  sync.Map // Cache for ALPN negotiation results
	tlsConfig  *tls.Config
	http2Cfg   *dynamic.HTTP2Config
}

// newPooledRoundTripper creates a new pooled round tripper.
func newPooledRoundTripper(
	transport *http.Transport,
	tlsConfig *tls.Config,
	forwardingTimeouts *dynamic.ForwardingTimeouts,
	http2Cfg *dynamic.HTTP2Config,
	metrics *h2pool.Metrics,
) (*pooledRoundTripper, error) {
	// Clone transport for HTTP/1.1 fallback
	transportHTTP1 := transport.Clone()

	// Create pool configuration from HTTP2Config
	poolConfig := &h2pool.PoolConfig{}
	if http2Cfg != nil {
		poolConfig.MaxConcurrentStreams = uint32(http2Cfg.MaxConcurrentStreams)
		poolConfig.ConnectionPoolSize = http2Cfg.ConnectionPoolSize
		poolConfig.PingTimeout = time.Duration(http2Cfg.PingTimeout)
	}

	// Apply forwarding timeouts
	if forwardingTimeouts != nil {
		poolConfig.DialTimeout = time.Duration(forwardingTimeouts.DialTimeout)
		poolConfig.IdleConnTimeout = time.Duration(forwardingTimeouts.IdleConnTimeout)
		poolConfig.ReadIdleTimeout = time.Duration(forwardingTimeouts.ReadIdleTimeout)
		if forwardingTimeouts.PingTimeout > 0 {
			poolConfig.PingTimeout = time.Duration(forwardingTimeouts.PingTimeout)
		}
	}

	// Create the connection pool
	pool := h2pool.NewPool(poolConfig, tlsConfig, metrics)

	// Create H2C transport for cleartext HTTP/2
	transportH2C := &h2cTransportWrapper{
		Transport: &http2.Transport{
			DialTLS: func(network, addr string, cfg *tls.Config) (net.Conn, error) {
				return net.Dial(network, addr)
			},
			AllowHTTP: true,
		},
	}

	if forwardingTimeouts != nil {
		transportH2C.ReadIdleTimeout = time.Duration(forwardingTimeouts.ReadIdleTimeout)
		transportH2C.PingTimeout = time.Duration(forwardingTimeouts.PingTimeout)
	}

	// Register H2C protocol handler
	transport.RegisterProtocol("h2c", transportH2C)

	return &pooledRoundTripper{
		pool:      pool,
		http1:     transportHTTP1,
		h2c:       transportH2C,
		tlsConfig: tlsConfig,
		http2Cfg:  http2Cfg,
	}, nil
}

// RoundTrip performs an HTTP request using the connection pool.
func (p *pooledRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	// If we have a connection upgrade (WebSocket, SPDY), use HTTP/1.1
	if httpguts.HeaderValuesContainsToken(req.Header["Connection"], "Upgrade") {
		return p.http1.RoundTrip(req)
	}

	// Handle h2c scheme explicitly
	if req.URL.Scheme == "h2c" {
		return p.h2c.RoundTrip(req)
	}

	// For HTTPS, use the pooled HTTP/2 connections
	if req.URL.Scheme == "https" {
		return p.roundTripHTTP2(req)
	}

	// For HTTP without h2c, use HTTP/1.1
	return p.http1.RoundTrip(req)
}

// roundTripHTTP2 performs an HTTP/2 request using the connection pool.
func (p *pooledRoundTripper) roundTripHTTP2(req *http.Request) (*http.Response, error) {
	host := req.URL.Host
	if req.URL.Port() == "" {
		host = net.JoinHostPort(req.URL.Hostname(), "443")
	}

	// Check if the host supports HTTP/2 (via ALPN cache)
	if p.supportsHTTP2(host) == false {
		// Fall back to HTTP/1.1 if we know the server doesn't support HTTP/2
		return p.http1.RoundTrip(req)
	}

	// Get a connection from the pool
	conn, err := p.pool.GetConnection(host)
	if err != nil {
		log.Debug().Err(err).Str("host", host).Msg("Failed to get pooled connection, falling back to HTTP/1.1")
		return p.http1.RoundTrip(req)
	}

	// Perform the request
	resp, err := conn.RoundTrip(req)

	// Release the stream on completion (success or error)
	defer p.pool.ReleaseStream()

	if err != nil {
		// Check if this is a connection error that requires removing the connection
		if isConnectionError(err) {
			log.Debug().Err(err).Str("host", host).Msg("Connection error, removing from pool")
			p.pool.HandleGoAway(host, conn)

			// Retry with a new connection
			conn, err = p.pool.GetConnection(host)
			if err != nil {
				return nil, fmt.Errorf("failed to get connection after retry: %w", err)
			}
			resp, err = conn.RoundTrip(req)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return resp, nil
}

// supportsHTTP2 checks if a host supports HTTP/2 based on cached ALPN results.
// Returns true if unknown (to attempt HTTP/2 first).
func (p *pooledRoundTripper) supportsHTTP2(host string) bool {
	if result, ok := p.alpnCache.Load(host); ok {
		return result.(bool)
	}
	// Default to true to attempt HTTP/2
	return true
}

// setHTTP2Support caches whether a host supports HTTP/2.
func (p *pooledRoundTripper) setHTTP2Support(host string, supports bool) {
	p.alpnCache.Store(host, supports)
}

// Clone creates a copy of the pooled round tripper.
// Note: The connection pool is shared between clones.
func (p *pooledRoundTripper) Clone() http.RoundTripper {
	return &pooledRoundTripper{
		pool:      p.pool,
		http1:     p.http1.Clone(),
		h2c:       p.h2c,
		tlsConfig: p.tlsConfig,
		http2Cfg:  p.http2Cfg,
	}
}

// Close closes the connection pool.
func (p *pooledRoundTripper) Close() error {
	return p.pool.Close()
}

// isConnectionError checks if an error indicates a connection-level failure
// that requires creating a new connection.
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	// Check for specific HTTP/2 errors
	errStr := err.Error()

	// GOAWAY errors
	if contains(errStr, "GOAWAY") {
		return true
	}

	// Connection closed errors
	if contains(errStr, "connection was closed") ||
		contains(errStr, "use of closed network connection") ||
		contains(errStr, "connection reset by peer") ||
		contains(errStr, "broken pipe") {
		return true
	}

	// Stream errors that indicate connection issues
	if contains(errStr, "stream error") && contains(errStr, "REFUSED_STREAM") {
		return true
	}

	return false
}

// contains is a simple substring check.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
