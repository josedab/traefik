# Part 1: Understanding Traefik - Architecture and Core Concepts

> **Based on commit:** [`2ad42cd`](https://github.com/traefik/traefik/tree/2ad42cd0ec2ebcc159f20544e45768d2e017b33b)
> **Reading time:** 15 minutes

## What You'll Learn

- How Traefik processes requests from entry to response
- The distinction between static and dynamic configuration
- Core abstractions and their relationships
- Why Traefik chose this architecture over alternatives

## Introduction

Traefik is more than just a reverse proxy—it's a dynamic edge router designed for cloud-native environments. Unlike traditional proxies that require manual configuration updates, Traefik automatically discovers services and configures itself. This post explores how that magic works under the hood.

## The Big Picture

Let's start with a 30,000-foot view of how Traefik handles a request:

```
                    ┌─────────────────────────────────────┐
   Request          │           TRAEFIK                   │
──────────────────► │                                     │
                    │  ┌─────────────┐                    │
                    │  │ Entry Point │ (Listen on :80)    │
                    │  └──────┬──────┘                    │
                    │         ▼                           │
                    │  ┌─────────────┐                    │
                    │  │   Router    │ (Match rules)      │
                    │  └──────┬──────┘                    │
                    │         ▼                           │
                    │  ┌─────────────┐                    │
                    │  │ Middlewares │ (Transform)        │
                    │  └──────┬──────┘                    │
                    │         ▼                           │
                    │  ┌─────────────┐                    │
                    │  │   Service   │ (Load balance)     │
                    │  └──────┬──────┘                    │
                    │         │                           │
                    └─────────┼───────────────────────────┘
                              ▼
                    ┌─────────────────┐
                    │  Backend Server │
                    └─────────────────┘
```

This flow is the heart of Traefik. Every HTTP request follows this path, and understanding each component is key to mastering the system.

## Core Abstractions

### Entry Points: Where Connections Arrive

Entry points are the network ports where Traefik listens. Think of them as the "front door" of your infrastructure.

```go
// pkg/config/static/entrypoints.go
type EntryPoint struct {
    Address          string
    Transport        *EntryPointsTransport
    HTTP             *HTTPConfig
    HTTP2            *HTTP2Config
    HTTP3            *HTTP3Config
    // ...
}
```

**Key insight:** Entry points are **static configuration**—they're defined at startup and can't change without restarting Traefik. This makes sense because changing listening ports at runtime would be disruptive.

Here's a typical configuration:

```yaml
# Static configuration
entryPoints:
  web:
    address: ":80"
  websecure:
    address: ":443"
    http:
      tls: {}
```

**Code reference:** [`pkg/config/static/entrypoints.go:27`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/config/static/entrypoints.go#L27)

### Routers: Matching Requests to Services

Routers are the decision-makers. They evaluate incoming requests against rules and decide where to send them.

```go
// pkg/config/dynamic/http_config.go
type Router struct {
    EntryPoints []string
    Middlewares []string
    Service     string
    Rule        string
    Priority    int
    TLS         *RouterTLSConfig
}
```

The rule syntax is where Traefik shines:

```yaml
# Dynamic configuration
http:
  routers:
    api-router:
      rule: "Host(`api.example.com`) && PathPrefix(`/v1`)"
      service: api-service
      middlewares:
        - rate-limit
        - auth
```

Rules can match on:
- `Host()` - Hostname
- `Path()`, `PathPrefix()` - URL path
- `Headers()` - HTTP headers
- `Method()` - HTTP method
- `Query()` - Query parameters
- `ClientIP()` - Client IP address

These can be combined with `&&`, `||`, and `!` operators.

**Code reference:** [`pkg/muxer/http/mux.go:89`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/muxer/http/mux.go#L89)

### Middlewares: The Processing Pipeline

Middlewares modify requests and responses as they pass through. They're the building blocks for cross-cutting concerns like authentication, compression, and rate limiting.

```go
// pkg/middlewares/auth/basic_auth.go
func (b *basicAuth) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    user, password, ok := req.BasicAuth()
    if !ok || !b.users.IsAuthenticated(user, password) {
        b.next.ServeHTTP(rw, req)  // Authentication failed
        return
    }
    // Pass to next middleware
    b.next.ServeHTTP(rw, req)
}
```

Traefik includes 34+ built-in middlewares:

| Category | Middlewares |
|----------|-------------|
| Authentication | BasicAuth, DigestAuth, ForwardAuth |
| Traffic Control | RateLimit, CircuitBreaker, Retry, InFlightReq |
| Transformation | Headers, AddPrefix, StripPrefix, ReplacePath |
| Content | Compress, ContentType, Buffering |
| Security | IPAllowList, PassTLSClientCert |

The order matters! Middlewares execute in the order they're defined:

```yaml
http:
  routers:
    my-router:
      middlewares:
        - recovery      # First: catch panics
        - access-log    # Second: log request
        - auth          # Third: authenticate
        - compress      # Fourth: compress response
```

**Code reference:** [`pkg/server/middleware/middlewares.go:43`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/middleware/middlewares.go#L43)

### Services: Load Balancing to Backends

Services represent your actual backend servers and handle load balancing.

```go
// pkg/config/dynamic/http_config.go
type Service struct {
    LoadBalancer *ServersLoadBalancer
    Weighted     *WeightedRoundRobin
    Mirroring    *Mirroring
    Failover     *Failover
}
```

Load balancing strategies:
- **Round Robin** - Sequential distribution
- **Weighted Round Robin** - Based on weights
- **Least Connections** - To least busy server
- **Random** - Random selection

```yaml
http:
  services:
    api-service:
      loadBalancer:
        servers:
          - url: "http://10.0.0.1:8080"
          - url: "http://10.0.0.2:8080"
        healthCheck:
          path: /health
          interval: 10s
        sticky:
          cookie:
            name: server_id
```

**Code reference:** [`pkg/server/service/service.go:108`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/service.go#L108)

## Static vs Dynamic Configuration

This is one of the most important concepts in Traefik:

| Aspect | Static Configuration | Dynamic Configuration |
|--------|---------------------|----------------------|
| When applied | Startup only | Runtime (hot-reload) |
| What it defines | Entry points, providers | Routers, services, middlewares |
| How to change | Restart Traefik | Update provider source |
| Sources | CLI, env vars, file | Providers (Docker, K8s, etc.) |

**Why this split?** Some things fundamentally can't change at runtime (like which ports to listen on), while others need to be dynamic (like which services exist). Traefik embraces this reality rather than fighting it.

**Code reference:** [`pkg/config/static/static_config.go:34`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/config/static/static_config.go#L34)

## The Provider Architecture

Here's where Traefik's auto-discovery comes from. Providers watch your infrastructure and generate dynamic configuration:

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Docker    │     │  Kubernetes │     │    File     │
│  Provider   │     │   Provider  │     │  Provider   │
└──────┬──────┘     └──────┬──────┘     └──────┬──────┘
       │                   │                   │
       └───────────────────┼───────────────────┘
                           ▼
                  ┌─────────────────┐
                  │   Aggregator    │
                  │  (Merge configs)│
                  └────────┬────────┘
                           ▼
                  ┌─────────────────┐
                  │  Configuration  │
                  │    Watcher      │
                  └────────┬────────┘
                           ▼
                  ┌─────────────────┐
                  │ Rebuild Routes  │
                  └─────────────────┘
```

Each provider implements a simple interface:

```go
// pkg/provider/provider.go
type Provider interface {
    Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error
    Init() error
}
```

When Docker starts a container with Traefik labels:

```bash
docker run -l "traefik.http.routers.myapp.rule=Host(\`myapp.local\`)" myimage
```

The Docker provider:
1. Detects the new container
2. Reads its labels
3. Generates a router/service configuration
4. Sends it to the aggregator
5. Traefik rebuilds its routing table

All without any manual intervention or restart.

**Code reference:** [`pkg/provider/docker/docker.go:154`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/docker/docker.go#L154)

## Request Flow in Detail

Let's trace a request through the actual code:

### 1. Connection Arrives

The TCP listener accepts the connection:

```go
// pkg/server/server_entrypoint_tcp.go
func (e *TCPEntryPoint) Start(ctx context.Context) {
    for {
        conn, err := e.listener.Accept()
        if err != nil {
            continue
        }
        go e.handleConnection(ctx, conn)
    }
}
```

### 2. TLS Termination (if HTTPS)

If TLS is configured, Traefik terminates it:

```go
// pkg/server/server_entrypoint_tcp.go
func (e *TCPEntryPoint) handleConnection(ctx context.Context, conn net.Conn) {
    // TLS handshake if configured
    if e.tlsConfig != nil {
        conn = tls.Server(conn, e.tlsConfig)
    }
    // ...
}
```

### 3. Router Matching

The HTTP muxer finds the matching router:

```go
// pkg/muxer/http/mux.go
func (m *Mux) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    for _, route := range m.routes {
        if route.match(req) {
            route.handler.ServeHTTP(rw, req)
            return
        }
    }
    http.NotFound(rw, req)
}
```

### 4. Middleware Execution

Middlewares wrap each other in a chain:

```go
// pkg/server/middleware/middlewares.go
func (b *Builder) buildConstructor(ctx context.Context, name string) (alice.Constructor, error) {
    // Each middleware wraps the next
    return func(next http.Handler) (http.Handler, error) {
        return middleware.New(ctx, next, config, name)
    }, nil
}
```

### 5. Load Balancing

The service selects a backend server:

```go
// pkg/server/service/loadbalancer/wrr/wrr.go
func (w *WRR) Next() (*url.URL, error) {
    w.mutex.Lock()
    defer w.mutex.Unlock()

    // Weighted round-robin selection
    // ...
    return server.URL, nil
}
```

### 6. Reverse Proxy

Finally, the request is forwarded:

```go
// Using httputil.ReverseProxy
proxy := httputil.NewSingleHostReverseProxy(target)
proxy.ServeHTTP(rw, req)
```

## Why This Architecture?

Traefik's architecture represents deliberate trade-offs:

### Trade-off 1: Complexity vs Flexibility

**Choice:** Provider-based auto-discovery

**Why:** Manual configuration doesn't scale in dynamic environments. The complexity of supporting multiple providers is worth the operational simplicity.

**Alternative considered:** Single config file (like Nginx). Rejected because it requires manual updates for every service change.

### Trade-off 2: Performance vs Features

**Choice:** Middleware chains evaluated per-request

**Why:** Flexibility to compose behaviors outweighs the small per-request overhead.

**Alternative considered:** Compiled routing rules. This would be faster but less flexible.

### Trade-off 3: Memory vs Responsiveness

**Choice:** Keep all configuration in memory

**Why:** Enables microsecond routing decisions without disk I/O.

**Alternative considered:** On-disk configuration with caching. Would reduce memory but increase latency.

## Comparing to Alternatives

| Aspect | Traefik | Nginx | HAProxy | Envoy |
|--------|---------|-------|---------|-------|
| Config style | Dynamic | Static files | Static files | xDS (dynamic) |
| Service discovery | Built-in | External | External | External |
| Hot reload | Automatic | Requires signal | Requires reload | Automatic |
| Learning curve | Moderate | Low | Low | High |
| Cloud-native focus | Strong | Moderate | Low | Strong |

Traefik occupies a sweet spot: easier than Envoy's complexity while more dynamic than Nginx/HAProxy.

## Key Takeaways

1. **Entry Points** are static (startup), **Routers/Services/Middlewares** are dynamic (runtime)

2. **Providers** are the source of truth—they watch your infrastructure and generate configuration automatically

3. **Middlewares** are composable—combine simple behaviors into complex processing pipelines

4. **Load balancing** happens at the Service level with multiple algorithm choices

5. The architecture prioritizes **operational simplicity** over raw performance—automatic discovery beats manual configuration

## Next Steps

- **Hands-on:** Run Traefik locally with Docker and see providers in action
- **Next post:** [Deep Dive: The Provider System](02-deep-dive-providers.md)
- **Reference:** Check the [terminology glossary](../initial-analysis/terminology-glossary.md)

## Code Files to Explore

| Component | File |
|-----------|------|
| Main entry | [`cmd/traefik/traefik.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/cmd/traefik/traefik.go) |
| Static config | [`pkg/config/static/static_config.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/config/static/static_config.go) |
| Dynamic config | [`pkg/config/dynamic/config.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/config/dynamic/config.go) |
| HTTP router | [`pkg/server/router/router.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/router/router.go) |
| Service LB | [`pkg/server/service/service.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/service.go) |

---

*Continue to [Part 2: Deep Dive - The Provider System](02-deep-dive-providers.md) to learn how Traefik auto-discovers your services.*
