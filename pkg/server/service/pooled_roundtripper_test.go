package service

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/traefik/traefik/v3/pkg/config/dynamic"
	"github.com/traefik/traefik/v3/pkg/server/service/h2pool"
	"golang.org/x/net/http2"
)

func TestNewPooledRoundTripper(t *testing.T) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:              true,
		MaxConcurrentStreams: 100,
		ConnectionPoolSize:   3,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)
	require.NotNil(t, rt)

	assert.NotNil(t, rt.pool)
	assert.NotNil(t, rt.http1)
	assert.NotNil(t, rt.h2c)
}

func TestPooledRoundTripper_Clone(t *testing.T) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	cloned := rt.Clone()
	require.NotNil(t, cloned)

	// Verify it's a pooledRoundTripper
	prt, ok := cloned.(*pooledRoundTripper)
	require.True(t, ok)

	// The pool should be shared
	assert.Equal(t, rt.pool, prt.pool)
}

func TestPooledRoundTripper_RoundTrip_HTTP1Fallback(t *testing.T) {
	// Create an HTTP/1.1 server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("HTTP/1.1 OK"))
	}))
	defer server.Close()

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	// Create request to HTTP server (not HTTPS)
	req, err := http.NewRequest("GET", server.URL, nil)
	require.NoError(t, err)

	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "HTTP/1.1 OK", string(body))
}

func TestPooledRoundTripper_RoundTrip_ConnectionUpgrade(t *testing.T) {
	// Create an HTTP/1.1 server that handles upgrades
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if it's an upgrade request
		if r.Header.Get("Connection") == "Upgrade" {
			w.WriteHeader(http.StatusSwitchingProtocols)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	// Create request with Connection: Upgrade header
	req, err := http.NewRequest("GET", server.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")

	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	// Should use HTTP/1.1 for upgrades
	assert.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
}

func TestPooledRoundTripper_RoundTrip_HTTP2(t *testing.T) {
	// Create an HTTP/2 TLS server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("HTTP/2 OK"))
	}))

	// Configure for HTTP/2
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

	transport := &http.Transport{
		TLSClientConfig: tlsConfig,
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, tlsConfig, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	// Create request to HTTPS server
	req, err := http.NewRequest("GET", server.URL, nil)
	require.NoError(t, err)

	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "HTTP/2 OK", string(body))
}

func TestPooledRoundTripper_Close(t *testing.T) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	err = rt.Close()
	require.NoError(t, err)
}

func TestPooledRoundTripper_WithForwardingTimeouts(t *testing.T) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	forwardingTimeouts := &dynamic.ForwardingTimeouts{
		DialTimeout:     dynamic.Duration(10 * time.Second),
		IdleConnTimeout: dynamic.Duration(60 * time.Second),
		PingTimeout:     dynamic.Duration(30 * time.Second),
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, forwardingTimeouts, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)
	require.NotNil(t, rt)

	err = rt.Close()
	require.NoError(t, err)
}

func TestPooledRoundTripper_SupportsHTTP2(t *testing.T) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, nil, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)

	// Unknown host should default to true
	assert.True(t, rt.supportsHTTP2("unknown:443"))

	// Set support to false
	rt.setHTTP2Support("nohttp2:443", false)
	assert.False(t, rt.supportsHTTP2("nohttp2:443"))

	// Set support to true
	rt.setHTTP2Support("hashttp2:443", true)
	assert.True(t, rt.supportsHTTP2("hashttp2:443"))
}

func TestIsConnectionError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "regular error",
			err:      assert.AnError,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isConnectionError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestContains(t *testing.T) {
	tests := []struct {
		s        string
		substr   string
		expected bool
	}{
		{"hello world", "world", true},
		{"hello", "hello", true},
		{"hello", "world", false},
		{"", "", true},
		{"hello", "", true},
		{"", "hello", false},
		{"GOAWAY received", "GOAWAY", true},
		{"connection reset by peer", "reset", true},
	}

	for _, tt := range tests {
		t.Run(tt.s+"_"+tt.substr, func(t *testing.T) {
			result := contains(tt.s, tt.substr)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Test that the pooled roundtripper properly handles multiple concurrent requests
func TestPooledRoundTripper_ConcurrentRequests(t *testing.T) {
	// Create an HTTP/2 TLS server
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Add small delay to simulate work
		time.Sleep(10 * time.Millisecond)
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

	transport := &http.Transport{
		TLSClientConfig: tlsConfig,
	}

	http2Cfg := &dynamic.HTTP2Config{
		Enabled:            true,
		ConnectionPoolSize: 2,
	}

	rt, err := newPooledRoundTripper(transport, tlsConfig, nil, http2Cfg, h2pool.NoopMetrics())
	require.NoError(t, err)
	defer rt.Close()

	// Make concurrent requests
	done := make(chan bool, 10)
	errors := make(chan error, 10)

	for i := 0; i < 10; i++ {
		go func() {
			req, err := http.NewRequest("GET", server.URL, nil)
			if err != nil {
				errors <- err
				return
			}

			resp, err := rt.RoundTrip(req)
			if err != nil {
				errors <- err
				return
			}
			resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				errors <- assert.AnError
				return
			}

			done <- true
		}()
	}

	// Wait for all requests to complete
	successCount := 0
	for i := 0; i < 10; i++ {
		select {
		case <-done:
			successCount++
		case err := <-errors:
			t.Errorf("Request failed: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("Timeout waiting for requests")
		}
	}

	assert.Equal(t, 10, successCount)
}

// Helper type for Duration
type Duration = dynamic.Duration
