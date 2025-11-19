# Traefik Repository Structure

> **Commit:** `2ad42cd0ec2ebcc159f20544e45768d2e017b33b`

## Overview

Traefik follows a **layered + feature-based hybrid** organization pattern. Code is organized primarily by functionality within a layered architecture.

## Top-Level Directory Structure

```
traefik/
├── cmd/                    # CLI entry points and commands
├── pkg/                    # Core application packages (main logic)
├── internal/               # Internal utilities and code generation
├── integration/            # Integration test suite
├── docs/                   # Documentation source (MkDocs)
├── webui/                  # Web dashboard (Vue.js)
├── contrib/                # Community contributions (Grafana dashboards, systemd)
├── script/                 # Build and deployment scripts
├── .github/                # GitHub Actions CI/CD workflows
└── [config files]          # go.mod, Makefile, Dockerfile, etc.
```

## Core Packages (`pkg/`)

### Configuration Layer

```
pkg/config/
├── static/                 # Startup-time configuration
│   └── static_config.go    # EntryPoints, Providers, Global settings
├── dynamic/                # Runtime-updated configuration
│   ├── config.go           # Main configuration structure
│   ├── http_config.go      # HTTP routers, services, middlewares
│   ├── tcp_config.go       # TCP configuration
│   ├── udp_config.go       # UDP configuration
│   └── middlewares.go      # All middleware definitions (55KB)
├── runtime/                # Runtime state management
├── label/                  # Provider label parsing
└── kv/                     # Key-value store configuration
```

### Server Layer

```
pkg/server/
├── server.go               # Main server orchestration
├── aggregator.go           # Merges provider configurations
├── configurationwatcher.go # Watches for config changes
├── routerfactory.go        # Creates routers from config
├── router/                 # Request routing
│   ├── router.go           # HTTP routing with rule matching
│   ├── tcp/                # TCP SNI-based routing
│   └── udp/                # UDP routing
├── service/                # Service load balancing
│   ├── service.go          # HTTP service factory
│   ├── loadbalancer/       # LB algorithms (WRR, P2C, etc.)
│   ├── tcp/                # TCP services
│   └── udp/                # UDP services
└── middleware/             # Server-level middleware orchestration
```

### Provider Layer

```
pkg/provider/
├── provider.go             # Provider interface definition
├── aggregator/             # Combines multiple providers
├── kubernetes/             # Kubernetes integration (most complex)
│   ├── crd/                # Traefik CRDs
│   ├── ingress/            # Standard Ingress API
│   ├── gateway/            # Gateway API support
│   └── knative/            # Knative integration
├── docker/                 # Docker/Swarm discovery
├── consulcatalog/          # Consul service catalog
├── ecs/                    # AWS ECS
├── nomad/                  # HashiCorp Nomad
├── file/                   # File-based config
├── http/                   # HTTP endpoint config
├── rest/                   # REST API config
├── kv/                     # Key-value stores
│   ├── consul/
│   ├── etcd/
│   ├── redis/
│   └── zookeeper/
├── acme/                   # Let's Encrypt certificates
└── tailscale/              # Tailscale integration
```

### Middleware Layer

```
pkg/middlewares/
├── middleware.go           # Base middleware interface
├── auth/                   # Authentication (Basic, Digest, Forward)
├── ratelimiter/            # Rate limiting
├── circuitbreaker/         # Circuit breaker pattern
├── retry/                  # Automatic retry
├── compress/               # Gzip/Brotli compression
├── headers/                # Header manipulation
├── redirect/               # HTTP redirects
├── stripprefix/            # URL path manipulation
├── accesslog/              # Access logging
├── ipallowlist/            # IP filtering
├── chain/                  # Middleware chaining
├── tcp/                    # TCP-specific middlewares
└── [30+ more types]
```

### Observability Layer

```
pkg/observability/
├── observability.go        # Main observability interface
├── logs/                   # Structured logging
├── metrics/                # Metrics collection
│   ├── prometheus.go       # Prometheus exporter
│   ├── datadog.go          # Datadog/StatsD
│   └── influxdb2.go        # InfluxDB v2
└── tracing/                # Distributed tracing
    └── tracing.go          # OpenTelemetry implementation
```

### Supporting Packages

```
pkg/
├── api/                    # REST API handlers (dashboard backend)
├── cli/                    # CLI utilities and config loaders
├── plugins/                # Plugin system (WASM, Yaegi)
├── proxy/                  # Reverse proxy implementation
├── tls/                    # TLS/certificate management
├── types/                  # Common type definitions
├── muxer/                  # HTTP/TCP multiplexing
├── healthcheck/            # Health check implementation
├── ip/                     # IP address utilities
├── tcp/                    # TCP utilities
├── udp/                    # UDP utilities
├── safe/                   # Safe goroutine management
├── job/                    # Background job scheduling
└── version/                # Version information
```

## Command Entry Points (`cmd/`)

```
cmd/
├── traefik/                # Main Traefik binary
│   ├── traefik.go          # Main entry point
│   ├── plugins.go          # Plugin management
│   └── logger.go           # Logger initialization
├── healthcheck/            # Health check command
└── version/                # Version command
```

## Integration Tests (`integration/`)

```
integration/
├── *_test.go               # 35+ integration test suites
├── fixtures/               # Test configurations
│   └── [35 directories]    # Provider-specific fixtures
└── resources/
    ├── compose/            # Docker Compose files
    └── k8s/                # Kubernetes manifests
```

## Web UI (`webui/`)

```
webui/
├── src/                    # Vue.js source code
│   ├── components/         # Vue components
│   └── views/              # Page views
├── package.json            # Node.js dependencies
└── static/                 # Built assets
```

## Key Configuration Files

| File | Purpose |
|------|---------|
| `go.mod` | Go module dependencies |
| `Makefile` | Build orchestration |
| `Dockerfile` | Container build |
| `.golangci.yml` | Linting configuration |
| `.goreleaser.yml.tmpl` | Release automation |
| `traefik.sample.toml` | Sample TOML config |
| `traefik.sample.yml` | Sample YAML config |

## Code Organization Patterns

### By Functionality
- Each middleware in its own directory
- Each provider in its own directory
- Clear separation of concerns

### By Protocol
- HTTP, TCP, UDP separated throughout
- Protocol-specific routing, services, middlewares

### By Configuration Type
- Static vs Dynamic configuration clearly separated
- Runtime state management distinct from definitions

## File Naming Conventions

| Pattern | Meaning |
|---------|---------|
| `*_test.go` | Unit tests (colocated) |
| `*_mock_test.go` | Test mocks |
| `*_tcp.go` | TCP-specific implementation |
| `*_udp.go` | UDP-specific implementation |
| `generated/` | Auto-generated code (K8s CRDs) |

## Lines of Code by Package

| Package | Approx. LOC | Purpose |
|---------|-------------|---------|
| `pkg/provider/` | ~25,000 | Service discovery |
| `pkg/middlewares/` | ~15,000 | Request processing |
| `pkg/server/` | ~10,000 | Core server logic |
| `pkg/config/` | ~8,000 | Configuration |
| `pkg/observability/` | ~5,000 | Metrics/logs/traces |
| `integration/` | ~15,000 | Integration tests |

---

*See [dependency-graph.md](dependency-graph.md) for technology stack details.*
