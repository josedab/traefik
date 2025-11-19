# Traefik Codebase Analysis - Quick Start Guide

> **Analysis based on commit:** `2ad42cd0ec2ebcc159f20544e45768d2e017b33b`
> **Traefik Version:** v3.6.0
> **Date:** 2025-11-19

## What is Traefik?

Traefik is a modern HTTP reverse proxy and load balancer that makes deploying microservices easy. It automatically discovers services from your infrastructure (Docker, Kubernetes, Consul, etc.) and configures itself dynamically.

## Key Numbers at a Glance

| Metric | Value |
|--------|-------|
| Source Lines of Code | 71,595 |
| Test Lines of Code | 98,018 |
| Test Files | 207 (pkg/cmd) |
| Go Version | 1.24.0 |
| Direct Dependencies | 100+ |
| Middleware Types | 34+ |
| Provider Backends | 14 |

## Architecture in 30 Seconds

```
┌─────────────────────────────────────────────────────────────┐
│                        TRAEFIK                               │
├─────────────────────────────────────────────────────────────┤
│  Entry Points (HTTP/TCP/UDP listeners)                       │
│       ↓                                                      │
│  Routers (match rules: Host, Path, Headers)                  │
│       ↓                                                      │
│  Middlewares (auth, compress, headers, rate-limit...)        │
│       ↓                                                      │
│  Services (load balancing to backends)                       │
│       ↓                                                      │
│  Backend Servers                                             │
├─────────────────────────────────────────────────────────────┤
│  Providers (Docker, K8s, Consul, File) → Dynamic Config      │
└─────────────────────────────────────────────────────────────┘
```

## Top 5 Things to Know

### 1. Two Configuration Types
- **Static Config**: Set at startup (entry points, providers) - requires restart
- **Dynamic Config**: Updated at runtime (routes, services) - hot-reloaded

### 2. Provider Pattern
Traefik discovers services automatically:
- Watches Docker containers for labels
- Monitors Kubernetes Ingress/CRDs
- Polls Consul/etcd for changes
- Reads file configurations

### 3. Middleware Chain
Request processing is composable:
```go
Recovery → AccessLog → Auth → RateLimit → Compress → Headers → Service
```

### 4. Zero-Downtime Updates
Configuration changes are applied atomically without dropping connections.

### 5. Multi-Protocol Support
- HTTP/1.1, HTTP/2, HTTP/3 (QUIC)
- TCP with SNI routing
- UDP for DNS/QUIC
- WebSocket, gRPC, gRPC-Web

## Where to Find Things

| Looking for... | Location |
|----------------|----------|
| Main entry point | `cmd/traefik/traefik.go` |
| Configuration structures | `pkg/config/static/` and `pkg/config/dynamic/` |
| HTTP routing | `pkg/server/router/router.go` |
| Middleware implementations | `pkg/middlewares/` |
| Provider implementations | `pkg/provider/` |
| Load balancing | `pkg/server/service/loadbalancer/` |
| Metrics/Tracing | `pkg/observability/` |

## Quick Code Navigation

### Follow a Request
1. Entry point receives request → `pkg/server/server_entrypoint_tcp.go`
2. Router matches rules → `pkg/server/router/router.go`
3. Middleware chain executes → `pkg/server/middleware/middlewares.go`
4. Service load balances → `pkg/server/service/service.go`
5. Proxy forwards to backend → `pkg/proxy/`

### Follow Configuration
1. Provider watches backend → `pkg/provider/*/`
2. Aggregator merges configs → `pkg/provider/aggregator/aggregator.go`
3. Watcher distributes updates → `pkg/server/configurationwatcher.go`
4. Components rebuild → `pkg/server/routerfactory.go`

## Key Design Decisions

| Decision | Rationale | Trade-off |
|----------|-----------|-----------|
| Go language | Performance, single binary | Less ecosystem than Node/Python |
| Provider pattern | Auto-discovery, dynamic | Complexity in multi-provider |
| Middleware chains | Composable, reusable | Order-dependent behavior |
| OpenTelemetry | Modern observability | Additional overhead |

## Getting Started with Development

```bash
# Build
make binary

# Run tests
make test-unit

# Lint
make lint

# Run with sample config
./dist/traefik --configFile=traefik.sample.toml
```

## Read Next

1. **[Repository Structure](repository-structure.md)** - Detailed directory breakdown
2. **[Dependency Graph](dependency-graph.md)** - Technology stack analysis
3. **[Metrics Summary](metrics-summary.md)** - Code quality metrics
4. **[Blog Series](../blog-series/00-series-outline.md)** - Deep dive articles

---

*This analysis is part of a comprehensive codebase review. See the full deliverables in the `analysis-output/` directory.*
