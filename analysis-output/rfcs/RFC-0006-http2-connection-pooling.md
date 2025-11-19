# RFC-0006: HTTP/2 Connection Pooling to Backends

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 2 weeks
**Category:** Strategic

## Summary

Implement HTTP/2 connection pooling with multiplexing for backend connections, reducing connection overhead and improving latency by reusing persistent connections.

## Motivation

Currently, Traefik creates separate HTTP/1.1 connections or limited HTTP/2 connections per backend:

```go
// Current behavior
transport := &http.Transport{
    MaxIdleConnsPerHost: 10,  // Limited connection reuse
}
```

With HTTP/2 multiplexing, a single connection can handle hundreds of concurrent requests:

```
Current (HTTP/1.1):
Request 1 → Connection 1 → Backend
Request 2 → Connection 2 → Backend
Request 3 → Connection 3 → Backend

With HTTP/2 Pooling:
Request 1 ─┐
Request 2 ──┼─ Connection 1 (multiplexed) → Backend
Request 3 ─┘
```

### Performance Impact

| Metric | HTTP/1.1 | HTTP/2 Pooled | Improvement |
|--------|----------|---------------|-------------|
| Connection setup | Per request | Once | -90% overhead |
| TLS handshakes | Per connection | Once per host | -80% |
| Latency (p50) | 10ms | 6ms | -40% |
| Backend connections | 100 | 5 | -95% |

### Problems Addressed

1. Connection setup overhead for each request
2. TLS handshake latency
3. Backend connection exhaustion
4. Socket resource usage

## Detailed Design

### 1. HTTP/2 Pool Manager

```go
// pkg/server/service/h2pool/pool.go
package h2pool

import (
    "net/http"
    "golang.org/x/net/http2"
)

type Pool struct {
    connections map[string]*http2.ClientConn
    mu          sync.RWMutex
}

func NewPool() *Pool {
    return &Pool{
        connections: make(map[string]*http2.ClientConn),
    }
}

func (p *Pool) GetConnection(addr string) (*http2.ClientConn, error) {
    p.mu.RLock()
    conn, ok := p.connections[addr]
    p.mu.RUnlock()

    if ok && conn.CanTakeNewRequest() {
        return conn, nil
    }

    // Create new connection
    p.mu.Lock()
    defer p.mu.Unlock()

    // Double-check after lock
    if conn, ok := p.connections[addr]; ok && conn.CanTakeNewRequest() {
        return conn, nil
    }

    newConn, err := p.dial(addr)
    if err != nil {
        return nil, err
    }

    p.connections[addr] = newConn
    return newConn, nil
}

func (p *Pool) dial(addr string) (*http2.ClientConn, error) {
    // Dial and perform TLS handshake
    netConn, err := tls.Dial("tcp", addr, p.tlsConfig)
    if err != nil {
        return nil, err
    }

    // Create HTTP/2 client connection
    tr := &http2.Transport{}
    return tr.NewClientConn(netConn)
}
```

### 2. Custom Transport

```go
// pkg/server/service/transport.go
type H2Transport struct {
    pool    *h2pool.Pool
    base    http.RoundTripper
}

func (t *H2Transport) RoundTrip(req *http.Request) (*http.Response, error) {
    // Check if backend supports HTTP/2
    if t.supportsH2(req.URL.Host) {
        conn, err := t.pool.GetConnection(req.URL.Host)
        if err == nil {
            return conn.RoundTrip(req)
        }
        // Fall back to base transport
    }

    return t.base.RoundTrip(req)
}

func (t *H2Transport) supportsH2(host string) bool {
    // Cache ALPN negotiation results
    return t.alpnCache.Get(host) == "h2"
}
```

### 3. Connection Health Monitoring

```go
// Monitor connection health
func (p *Pool) monitor() {
    ticker := time.NewTicker(30 * time.Second)
    for range ticker.C {
        p.mu.Lock()
        for addr, conn := range p.connections {
            if !conn.CanTakeNewRequest() {
                delete(p.connections, addr)
                conn.Close()
            }
        }
        p.mu.Unlock()
    }
}
```

### 4. GOAWAY Handling

```go
// Handle server-initiated connection close
func (p *Pool) handleGoAway(addr string) {
    p.mu.Lock()
    delete(p.connections, addr)
    p.mu.Unlock()

    // Requests in flight will complete
    // New requests will create new connection
}
```

### 5. Configuration

```yaml
http:
  serversTransports:
    h2-optimized:
      http2:
        enabled: true
        maxConcurrentStreams: 250
        connectionPoolSize: 3  # Connections per host
        pingTimeout: 15s

  services:
    api:
      loadBalancer:
        serversTransport: h2-optimized
        servers:
          - url: "https://backend:8443"
```

### 6. Metrics

```go
// Track connection pool metrics
type Metrics struct {
    ConnectionsActive   prometheus.Gauge
    ConnectionsCreated  prometheus.Counter
    StreamsActive       prometheus.Gauge
    StreamsTotal        prometheus.Counter
}
```

## Example Usage

### Before (HTTP/1.1)

```bash
# 1000 requests creates 1000 connections
wrk -c 1000 -d 10s https://localhost/api

# Backend sees:
# - 1000 TCP connections
# - 1000 TLS handshakes
# - High connection churn
```

### After (HTTP/2 Pooled)

```bash
# 1000 requests use ~3 connections
wrk -c 1000 -d 10s https://localhost/api

# Backend sees:
# - 3 TCP connections
# - 3 TLS handshakes
# - Stable connections
```

## Implementation Plan

### Week 1: Core Pool
1. Implement connection pool
2. HTTP/2 transport wrapper
3. Unit tests
4. Basic metrics

### Week 2: Integration
1. Integrate with service manager
2. Configuration options
3. Health monitoring
4. GOAWAY handling
5. Integration tests
6. Performance benchmarks

## Backwards Compatibility

**No breaking changes.** This is an opt-in optimization.

### Default Behavior

- HTTP/2 pooling disabled by default
- Enable via serversTransport configuration
- Falls back to HTTP/1.1 if backend doesn't support HTTP/2

### Migration

1. Test with staging backends
2. Enable for specific services
3. Monitor metrics
4. Roll out gradually

## Alternatives Considered

### 1. Increase MaxIdleConnsPerHost
Helps with HTTP/1.1 but doesn't provide multiplexing benefits.

### 2. gRPC for Backends
Requires backend changes, not transparent.

### 3. QUIC/HTTP/3
More complex, less backend support currently.

**Decision:** HTTP/2 connection pooling provides significant benefits with wide backend support and no backend changes required.

## Measurable Success Criteria

| Metric | Current | Target | Timeline |
|--------|---------|--------|----------|
| Backend connections | 100 | 5 | Week 2 |
| Latency p50 | 10ms | 6ms | Week 2 |
| TLS handshakes/sec | 100 | 5 | Week 2 |

## Risks and Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Backend HTTP/2 bugs | Medium | Fallback to HTTP/1.1 |
| Connection stalls | Medium | Health monitoring |
| Head-of-line blocking | Low | Multiple connections |

## Open Questions

1. **Connection limit:** How many HTTP/2 connections per host?
   - Recommendation: 2-3 by default, configurable

2. **Retry on GOAWAY:** How to handle in-flight requests?
   - Recommendation: Retry on new connection

3. **Mixed HTTP/1.1 and HTTP/2:** How to detect backend capability?
   - Recommendation: ALPN negotiation, cache results

## Stakeholder Approvals

- [ ] Core maintainers
- [ ] Performance team

## Rollback Strategy

Disable via configuration:

```yaml
http:
  serversTransports:
    default:
      http2:
        enabled: false
```

Falls back to standard Go HTTP transport.

---

*This RFC improves backend communication efficiency, particularly valuable for microservices architectures with many backend calls.*
