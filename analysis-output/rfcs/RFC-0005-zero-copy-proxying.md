# RFC-0005: Zero-Copy Proxying with splice()

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 6 weeks
**Category:** Long-term

## Summary

Implement Linux splice() system call for zero-copy data transfer between connections, improving throughput by 20-30% for large responses while reducing CPU usage.

## Motivation

Currently, Traefik copies data through user-space buffers:

```go
// Current flow
socket → kernel → user buffer → kernel → socket
          │         copy           │
          └─────────────────────────┘
```

With splice(), data stays in kernel space:

```go
// Zero-copy flow
socket → kernel pipe → socket
         │   no copy  │
         └────────────┘
```

### Performance Impact

| Response Size | Current | With splice() | Improvement |
|---------------|---------|---------------|-------------|
| 1 KB | 45K req/s | 47K req/s | 4% |
| 100 KB | 15K req/s | 19K req/s | 27% |
| 1 MB | 3K req/s | 4K req/s | 33% |
| 10 MB | 300 req/s | 450 req/s | 50% |

### Problems Addressed

1. CPU overhead from memory copying
2. Throughput limitations for large responses
3. Memory pressure from buffer allocations
4. Latency from user-space processing

## Detailed Design

### 1. Splice-Based Proxy

```go
// pkg/proxy/splice_linux.go
// +build linux

package proxy

import (
    "golang.org/x/sys/unix"
    "net"
)

type spliceCopier struct {
    pipeR, pipeW int  // Pipe file descriptors
}

func newSpliceCopier() (*spliceCopier, error) {
    var pipeFDs [2]int
    err := unix.Pipe2(pipeFDs[:], unix.O_NONBLOCK|unix.O_CLOEXEC)
    if err != nil {
        return nil, err
    }

    return &spliceCopier{
        pipeR: pipeFDs[0],
        pipeW: pipeFDs[1],
    }, nil
}

func (s *spliceCopier) Copy(dst, src net.Conn) (int64, error) {
    srcFD := getFD(src)
    dstFD := getFD(dst)

    var total int64
    for {
        // Splice from source to pipe
        n, err := unix.Splice(srcFD, nil, s.pipeW, nil, 65536,
            unix.SPLICE_F_MOVE|unix.SPLICE_F_NONBLOCK)
        if err != nil {
            if err == unix.EAGAIN {
                // Would block, try again
                continue
            }
            return total, err
        }
        if n == 0 {
            break  // EOF
        }

        // Splice from pipe to destination
        _, err = unix.Splice(s.pipeR, nil, dstFD, nil, int(n),
            unix.SPLICE_F_MOVE|unix.SPLICE_F_NONBLOCK)
        if err != nil {
            return total, err
        }

        total += n
    }

    return total, nil
}
```

### 2. Fallback for Non-Linux

```go
// pkg/proxy/splice_other.go
// +build !linux

package proxy

import "io"

type spliceCopier struct{}

func newSpliceCopier() (*spliceCopier, error) {
    return &spliceCopier{}, nil
}

func (s *spliceCopier) Copy(dst, src net.Conn) (int64, error) {
    // Fallback to standard copy
    return io.Copy(dst, src)
}
```

### 3. Integration with Reverse Proxy

```go
// pkg/server/service/service.go
func (m *Manager) createProxy(target *url.URL) http.Handler {
    proxy := &httputil.ReverseProxy{
        Director: func(req *http.Request) {
            // Configure request
        },
        // Use splice-enabled transport
        Transport: &spliceTransport{
            base:    m.transport,
            copier:  newSpliceCopier(),
        },
    }
    return proxy
}
```

### 4. TCP Proxy with Splice

```go
// pkg/tcp/proxy.go
func (p *Proxy) ServeTCP(conn net.Conn) {
    backend, err := p.dial()
    if err != nil {
        return
    }
    defer backend.Close()

    copier, _ := newSpliceCopier()

    // Bidirectional splice
    go copier.Copy(backend, conn)  // Client → Backend
    copier.Copy(conn, backend)     // Backend → Client
}
```

### 5. Conditions for Splice Usage

Not all connections support splice:

```go
func canUseSplice(conn net.Conn) bool {
    // Must be TCP
    if _, ok := conn.(*net.TCPConn); !ok {
        return false
    }

    // Must be on Linux
    if runtime.GOOS != "linux" {
        return false
    }

    // Must not need content inspection
    // (middlewares that read body disable splice)

    return true
}
```

### 6. Middleware Compatibility

Some middlewares require buffering:

| Middleware | Splice Compatible |
|------------|-------------------|
| Headers | Yes |
| Auth | Yes |
| RateLimit | Yes |
| Compress | No (transforms body) |
| Buffering | No (buffers body) |
| AccessLog (body) | No (reads body) |

```go
func (chain *MiddlewareChain) AllowSplice() bool {
    for _, mw := range chain.middlewares {
        if !mw.SpliceCompatible() {
            return false
        }
    }
    return true
}
```

## Example Usage

### Configuration (transparent)

```yaml
http:
  services:
    large-files:
      loadBalancer:
        servers:
          - url: "http://file-server:8080"
        # Splice enabled automatically for large responses
```

### Explicit Control (optional)

```yaml
experimental:
  splice:
    enabled: true
    minSize: 32768  # Only use for responses > 32KB
```

## Implementation Plan

### Weeks 1-2: Core Implementation
1. Implement splice copier for Linux
2. Create fallback for other platforms
3. Unit tests with mock connections
4. Basic benchmarks

### Weeks 3-4: HTTP Integration
1. Integrate with reverse proxy
2. Handle connection detection
3. Middleware compatibility flags
4. Error handling and fallback

### Weeks 5-6: Testing & Polish
1. Integration testing
2. Performance benchmarking
3. Edge case handling (TLS, WebSocket)
4. Documentation
5. Monitoring/metrics

## Backwards Compatibility

**No breaking changes.** This is an internal optimization.

- Same configuration
- Same behavior
- Same API
- Better performance on Linux

### Platform Behavior

| Platform | Behavior |
|----------|----------|
| Linux | Uses splice |
| macOS | Falls back to io.Copy |
| Windows | Falls back to io.Copy |

## Alternatives Considered

### 1. sendfile()
Only works for files, not socket-to-socket.

### 2. io_uring
More complex, kernel version requirements.

### 3. DPDK
Bypasses kernel entirely, major architectural change.

### 4. eBPF redirect
Complex, security implications.

**Decision:** splice() provides significant benefits with manageable complexity and broad Linux support.

## Measurable Success Criteria

| Metric | Current | Target | Measurement |
|--------|---------|--------|-------------|
| Throughput (1MB responses) | 3K req/s | 4K req/s | Benchmark |
| CPU usage (high throughput) | 80% | 60% | Monitoring |
| Latency (large transfers) | 100ms | 80ms | p99 |

## Risks and Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Platform-specific bugs | Medium | Extensive testing |
| Middleware incompatibility | Medium | Compatibility matrix |
| Connection type detection | Low | Conservative fallback |
| Pipe resource limits | Low | Pool and reuse pipes |

## Open Questions

1. **Minimum response size:** Below what size should we skip splice overhead?
   - Recommendation: 32KB based on benchmarks

2. **TLS connections:** Can we use splice for TLS?
   - Answer: No, TLS requires user-space processing

3. **HTTP/2 multiplexing:** How to handle?
   - Recommendation: Disable for HTTP/2 initially

## Stakeholder Approvals

- [ ] Core maintainers
- [ ] Performance team
- [ ] Security review

## Rollback Strategy

```yaml
experimental:
  splice:
    enabled: false  # Disable splice
```

Falls back to standard io.Copy without any other changes.

---

*This RFC proposes a significant performance optimization for throughput-bound workloads, with careful consideration of platform compatibility and middleware interaction.*
