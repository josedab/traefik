# Traefik Terminology Glossary

> **Commit:** `2ad42cd0ec2ebcc159f20544e45768d2e017b33b`

## Core Concepts

### Entry Point
A network endpoint (IP:port) where Traefik listens for incoming connections.

**Example:**
```yaml
entryPoints:
  web:
    address: ":80"
  websecure:
    address: ":443"
```

**Key Files:**
- `pkg/config/static/entrypoints.go`
- `pkg/server/server_entrypoint_tcp.go`

---

### Router
A component that matches incoming requests to services based on rules (host, path, headers, etc.).

**Types:**
- HTTP Router - Matches HTTP requests
- TCP Router - Matches TCP connections (SNI)
- UDP Router - Matches UDP datagrams

**Example:**
```yaml
http:
  routers:
    my-router:
      rule: "Host(`example.com`) && PathPrefix(`/api`)"
      service: my-service
```

**Key Files:**
- `pkg/server/router/router.go`
- `pkg/config/dynamic/http_config.go`

---

### Service
A backend destination that receives forwarded traffic. Handles load balancing across multiple servers.

**Types:**
- LoadBalancer - Distributes traffic
- Weighted - Weighted distribution
- Mirroring - Duplicate traffic
- Failover - Backup destinations

**Example:**
```yaml
http:
  services:
    my-service:
      loadBalancer:
        servers:
          - url: "http://10.0.0.1:8080"
          - url: "http://10.0.0.2:8080"
```

**Key Files:**
- `pkg/server/service/service.go`
- `pkg/server/service/loadbalancer/`

---

### Middleware
A component that modifies requests/responses in a chain. Can add authentication, compression, headers, etc.

**Example:**
```yaml
http:
  middlewares:
    add-prefix:
      addPrefix:
        prefix: "/api"
    auth:
      basicAuth:
        users:
          - "user:$apr1$..."
```

**Key Files:**
- `pkg/middlewares/`
- `pkg/server/middleware/middlewares.go`

---

### Provider
A source of dynamic configuration. Watches infrastructure and generates routers/services.

**Types:**
- Docker - Container labels
- Kubernetes - Ingress/CRDs
- Consul - Service catalog
- File - YAML/TOML files
- And more...

**Key Files:**
- `pkg/provider/provider.go`
- `pkg/provider/*/`

---

## Configuration Types

### Static Configuration
Configuration set at startup that cannot change without restart.

**Includes:**
- Entry points
- Provider definitions
- Global settings
- Experimental features

**Sources:** CLI flags, environment variables, config file

---

### Dynamic Configuration
Configuration that can change at runtime through providers.

**Includes:**
- Routers
- Services
- Middlewares
- TLS certificates

**Key Files:**
- `pkg/config/static/static_config.go`
- `pkg/config/dynamic/config.go`

---

## Load Balancing Terms

### Round Robin (RR)
Distributes requests sequentially across servers.

### Weighted Round Robin (WRR)
Distributes based on assigned weights.

### Least Connections
Routes to server with fewest active connections.

### Sticky Sessions
Routes requests from same client to same server using cookies.

**Key Files:**
- `pkg/server/service/loadbalancer/`

---

## Kubernetes Terms

### IngressRoute
Traefik CRD for defining HTTP routing rules.

```yaml
apiVersion: traefik.io/v1alpha1
kind: IngressRoute
spec:
  routes:
    - match: Host(`example.com`)
      services:
        - name: my-service
          port: 80
```

### IngressRouteTCP/UDP
CRDs for TCP and UDP routing.

### Middleware (CRD)
CRD for defining reusable middleware configurations.

### TLSOption
CRD for TLS configuration (versions, ciphers).

### ServersTransport
CRD for backend connection settings.

**Key Files:**
- `pkg/provider/kubernetes/crd/`

---

## Gateway API Terms

### Gateway
Kubernetes Gateway API resource for defining listeners.

### HTTPRoute
Gateway API resource for HTTP routing rules.

### GRPCRoute
Gateway API resource for gRPC routing.

**Key Files:**
- `pkg/provider/kubernetes/gateway/`

---

## TLS Terms

### TLS Termination
Decrypting TLS at Traefik before forwarding.

### TLS Passthrough
Forwarding encrypted traffic directly to backend.

### SNI (Server Name Indication)
TLS extension indicating target hostname.

### ACME
Protocol for automatic certificate management (Let's Encrypt).

### OCSP Stapling
Optimization for certificate revocation checking.

**Key Files:**
- `pkg/tls/`
- `pkg/provider/acme/`

---

## Observability Terms

### Access Log
Log of all HTTP requests processed.

**Formats:** CLF (Common Log Format), JSON

### Metrics
Numerical measurements (request count, latency, etc.).

**Backends:** Prometheus, StatsD, InfluxDB, OpenTelemetry

### Tracing
Distributed request tracing across services.

**Protocol:** OpenTelemetry (OTLP)

**Key Files:**
- `pkg/middlewares/accesslog/`
- `pkg/observability/`

---

## Health Check Terms

### Active Health Check
Periodic probes to backend servers.

### Passive Health Check
Detecting failures during normal traffic.

### Circuit Breaker
Stops sending traffic to failing backends.

**Key Files:**
- `pkg/healthcheck/`
- `pkg/middlewares/circuitbreaker/`

---

## Internal Terms

### Aggregator
Combines configurations from multiple providers.

**Key File:** `pkg/provider/aggregator/aggregator.go`

### Configuration Watcher
Monitors for configuration changes and triggers rebuilds.

**Key File:** `pkg/server/configurationwatcher.go`

### Handler Switcher
Atomic switching of HTTP handlers for zero-downtime updates.

**Key File:** `pkg/server/router/router.go`

### Safe Pool
Goroutine pool with panic recovery.

**Key File:** `pkg/safe/`

---

## Plugin Terms

### Yaegi
Go interpreter for dynamic plugin execution.

### WASM
WebAssembly runtime for plugins.

### Pilot
Traefik's plugin marketplace service.

**Key Files:**
- `pkg/plugins/`

---

## Rule Matching Syntax

### Host
Match by hostname: `Host(\`example.com\`)`

### Path
Match by URL path: `Path(\`/api\`)`

### PathPrefix
Match by path prefix: `PathPrefix(\`/api\`)`

### Headers
Match by header: `Headers(\`X-Custom\`, \`value\`)`

### Method
Match by HTTP method: `Method(\`GET\`, \`POST\`)`

### Query
Match by query parameter: `Query(\`key\`, \`value\`)`

### ClientIP
Match by client IP: `ClientIP(\`10.0.0.0/8\`)`

**Operators:** `&&` (and), `||` (or), `!` (not)

**Key Files:**
- `pkg/muxer/http/`
- `pkg/rules/`

---

## Abbreviations

| Abbreviation | Meaning |
|--------------|---------|
| LB | Load Balancer |
| WRR | Weighted Round Robin |
| SNI | Server Name Indication |
| ACME | Automatic Certificate Management Environment |
| CRD | Custom Resource Definition |
| OTLP | OpenTelemetry Protocol |
| mTLS | Mutual TLS |
| SPIFFE | Secure Production Identity Framework for Everyone |

---

*This glossary covers the most commonly used terms in the Traefik codebase. For more details, refer to the [official documentation](https://doc.traefik.io/).*
