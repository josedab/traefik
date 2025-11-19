# Part 4: Extending and Integrating Traefik

> **Based on commit:** [`2ad42cd`](https://github.com/traefik/traefik/tree/2ad42cd0ec2ebcc159f20544e45768d2e017b33b)
> **Reading time:** 14 minutes

## What You'll Learn

- Plugin architecture (Yaegi and WASM)
- Creating custom middlewares
- API design and integration patterns
- Real-world integration examples

## Introduction

Out of the box, Traefik handles most use cases. But sometimes you need custom logic—specific authentication, proprietary protocols, or unique transformations. This post covers Traefik's extension points and how to integrate it into your infrastructure.

## Plugin Architecture Overview

Traefik supports plugins through two runtimes:

| Runtime | Language | Use Case | Performance |
|---------|----------|----------|-------------|
| Yaegi | Go | Simple plugins, quick development | Good |
| WASM | Any → WASM | Complex plugins, any language | Moderate |

```
┌─────────────────────────────────┐
│         Traefik Core            │
├─────────────────────────────────┤
│                                 │
│   ┌─────────┐   ┌─────────┐    │
│   │  Yaegi  │   │  WASM   │    │
│   │ Runtime │   │ Runtime │    │
│   └────┬────┘   └────┬────┘    │
│        │             │          │
│   ┌────▼────┐   ┌────▼────┐    │
│   │   Go    │   │  WASM   │    │
│   │ Plugins │   │ Modules │    │
│   └─────────┘   └─────────┘    │
│                                 │
└─────────────────────────────────┘
```

**Code reference:** [`pkg/plugins/plugins.go:32`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/plugins.go#L32)

## Creating a Yaegi Plugin

Yaegi is a Go interpreter that runs Go source code without compilation.

### Plugin Structure

```
my-plugin/
├── .traefik.yml       # Plugin manifest
├── go.mod             # Go module
├── plugin.go          # Main implementation
└── plugin_test.go     # Tests
```

### Manifest File

```yaml
# .traefik.yml
displayName: My Custom Plugin
type: middleware

import: github.com/myorg/my-plugin

summary: Adds custom headers based on request
```

### Plugin Implementation

```go
// plugin.go
package my_plugin

import (
    "context"
    "net/http"
)

// Config holds plugin configuration
type Config struct {
    HeaderName  string `json:"headerName,omitempty"`
    HeaderValue string `json:"headerValue,omitempty"`
}

// CreateConfig creates default configuration
func CreateConfig() *Config {
    return &Config{
        HeaderName:  "X-Custom",
        HeaderValue: "default",
    }
}

// MyPlugin is the plugin implementation
type MyPlugin struct {
    next   http.Handler
    config *Config
    name   string
}

// New creates a new plugin instance
func New(ctx context.Context, next http.Handler, config *Config, name string) (http.Handler, error) {
    return &MyPlugin{
        next:   next,
        config: config,
        name:   name,
    }, nil
}

// ServeHTTP implements http.Handler
func (p *MyPlugin) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Add custom header
    req.Header.Set(p.config.HeaderName, p.config.HeaderValue)

    // Call next handler
    p.next.ServeHTTP(rw, req)
}
```

### Using the Plugin

```yaml
# Static configuration
experimental:
  plugins:
    my-plugin:
      moduleName: github.com/myorg/my-plugin
      version: v1.0.0

# Dynamic configuration
http:
  middlewares:
    custom-headers:
      plugin:
        my-plugin:
          headerName: X-Request-ID
          headerValue: "{{.RequestID}}"

  routers:
    my-router:
      middlewares:
        - custom-headers
```

**Code reference:** [`pkg/plugins/middlewareyaegi.go:45`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/middlewareyaegi.go#L45)

## WASM Plugin Development

For plugins in languages other than Go, use WebAssembly.

### WASM Runtime

Traefik uses Wazero as the WASM runtime:

```go
// pkg/plugins/middlewarewasm.go
func (b *wasmBuilder) Build(ctx context.Context, name string) (http.Handler, error) {
    // Load WASM module
    module, err := wazero.NewRuntime(ctx).
        Instantiate(ctx, b.wasmCode)
    if err != nil {
        return nil, err
    }

    return &wasmMiddleware{
        next:   next,
        module: module,
    }, nil
}
```

### Example: Rust Plugin

```rust
// Rust plugin compiled to WASM
use http_wasm_guest::*;

#[no_mangle]
pub extern "C" fn handle_request() -> i32 {
    // Get request header
    let auth = get_header("Authorization").unwrap_or_default();

    if auth.is_empty() {
        // Block request
        set_status_code(401);
        return 1;  // Handled
    }

    0  // Continue to next handler
}
```

**Code reference:** [`pkg/plugins/middlewarewasm.go:78`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/middlewarewasm.go#L78)

## Traefik REST API

Traefik exposes a REST API for querying configuration and health.

### Enabling the API

```yaml
# Static configuration
api:
  dashboard: true     # Enable dashboard
  insecure: true      # HTTP without auth (dev only)

# Or secure with router
api:
  dashboard: true

# Dynamic configuration
http:
  routers:
    api-router:
      rule: "Host(`traefik.example.com`)"
      service: api@internal
      middlewares:
        - auth
```

### API Endpoints

| Endpoint | Description |
|----------|-------------|
| `GET /api/overview` | System overview |
| `GET /api/entrypoints` | Entry points list |
| `GET /api/http/routers` | HTTP routers |
| `GET /api/http/services` | HTTP services |
| `GET /api/http/middlewares` | HTTP middlewares |
| `GET /api/tcp/routers` | TCP routers |
| `GET /api/version` | Traefik version |

### API Response Example

```bash
curl http://localhost:8080/api/http/routers
```

```json
[
  {
    "name": "api-router@docker",
    "rule": "Host(`api.example.com`)",
    "service": "api@docker",
    "status": "enabled",
    "entryPoints": ["websecure"],
    "middlewares": ["auth@docker"],
    "tls": {
      "certResolver": "letsencrypt"
    }
  }
]
```

### API Handler Implementation

```go
// pkg/api/handler.go
type Handler struct {
    runtimeConfiguration *runtime.Configuration
}

func (h *Handler) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Router dispatches to specific handlers
}

// pkg/api/handler_http.go
func (h *Handler) getRouters(rw http.ResponseWriter, req *http.Request) {
    routers := h.runtimeConfiguration.GetRouters()
    json.NewEncoder(rw).Encode(routers)
}
```

**Code reference:** [`pkg/api/handler.go:47`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/api/handler.go#L47)

## Integration Patterns

### Pattern 1: Sidecar in Kubernetes

Deploy Traefik as a sidecar for service mesh functionality:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-app
spec:
  containers:
    - name: app
      image: my-app:latest
      ports:
        - containerPort: 8080

    - name: traefik
      image: traefik:v3.0
      args:
        - --entrypoints.web.address=:80
        - --providers.file.filename=/etc/traefik/config.yml
      ports:
        - containerPort: 80
      volumeMounts:
        - name: config
          mountPath: /etc/traefik
```

### Pattern 2: HTTP Provider for External Config

Fetch configuration from an external service:

```yaml
# Static configuration
providers:
  http:
    endpoint: "https://config-service.internal/traefik"
    pollInterval: 30s
    tls:
      ca: /etc/ssl/ca.crt
```

Your config service returns:

```json
{
  "http": {
    "routers": {
      "dynamic-router": {
        "rule": "Host(`dynamic.example.com`)",
        "service": "dynamic-service"
      }
    },
    "services": {
      "dynamic-service": {
        "loadBalancer": {
          "servers": [
            {"url": "http://10.0.0.1:8080"}
          ]
        }
      }
    }
  }
}
```

**Code reference:** [`pkg/provider/http/http.go:67`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/http/http.go#L67)

### Pattern 3: Service Mesh with Consul Connect

Integrate with Consul for service mesh capabilities:

```yaml
# Static configuration
providers:
  consulCatalog:
    endpoint:
      address: http://consul:8500
    connectAware: true
    connectByDefault: true
```

Traefik automatically uses Consul Connect for mTLS between services.

### Pattern 4: Canary Deployments

Use weighted services for gradual rollouts:

```yaml
http:
  services:
    app-service:
      weighted:
        services:
          - name: app-v1
            weight: 90
          - name: app-v2
            weight: 10

    app-v1:
      loadBalancer:
        servers:
          - url: "http://app-v1:8080"

    app-v2:
      loadBalancer:
        servers:
          - url: "http://app-v2:8080"
```

### Pattern 5: A/B Testing with Headers

Route based on custom headers:

```yaml
http:
  routers:
    test-a:
      rule: "Host(`app.example.com`) && Headers(`X-Test-Group`, `A`)"
      service: app-variant-a

    test-b:
      rule: "Host(`app.example.com`) && Headers(`X-Test-Group`, `B`)"
      service: app-variant-b

    default:
      rule: "Host(`app.example.com`)"
      service: app-default
      priority: 1
```

### Pattern 6: Circuit Breaker Integration

Protect services with circuit breakers:

```yaml
http:
  middlewares:
    circuit-breaker:
      circuitBreaker:
        expression: "ResponseCodeRatio(500, 600, 0, 600) > 0.30"
        checkPeriod: 10s
        fallbackDuration: 30s
        recoveryDuration: 60s

  routers:
    protected-router:
      middlewares:
        - circuit-breaker
      service: fragile-service
```

## Forward Authentication

Delegate authentication to an external service:

```yaml
http:
  middlewares:
    auth-forward:
      forwardAuth:
        address: "https://auth.internal/verify"
        trustForwardHeader: true
        authResponseHeaders:
          - X-User-ID
          - X-User-Role

  routers:
    secure-router:
      middlewares:
        - auth-forward
      service: protected-service
```

The auth service:
1. Receives the original request headers
2. Returns 2xx to allow, 4xx to deny
3. Can add response headers that Traefik forwards

```go
// Example auth service
func authHandler(w http.ResponseWriter, r *http.Request) {
    token := r.Header.Get("Authorization")

    user, err := validateToken(token)
    if err != nil {
        w.WriteHeader(http.StatusUnauthorized)
        return
    }

    // Add user info as headers
    w.Header().Set("X-User-ID", user.ID)
    w.Header().Set("X-User-Role", user.Role)
    w.WriteHeader(http.StatusOK)
}
```

## Metrics Integration

### Prometheus

```yaml
metrics:
  prometheus:
    entryPoint: metrics
    addEntryPointsLabels: true
    addServicesLabels: true
    buckets:
      - 0.1
      - 0.3
      - 1.2
      - 5.0

entryPoints:
  metrics:
    address: ":8082"
```

Metrics available at `/metrics`:

```prometheus
traefik_entrypoint_requests_total{code="200",entrypoint="web",method="GET"} 1234
traefik_service_request_duration_seconds_bucket{service="api@docker",le="0.1"} 456
traefik_service_server_up{service="api@docker",url="http://10.0.0.1:8080"} 1
```

### Datadog

```yaml
metrics:
  datadog:
    address: "127.0.0.1:8125"
    pushInterval: 10s
    prefix: traefik
```

## Real-World Integration Example

Here's a complete setup for a production microservices environment:

```yaml
# traefik.yml (static)
entryPoints:
  web:
    address: ":80"
    http:
      redirections:
        entryPoint:
          to: websecure
          scheme: https
  websecure:
    address: ":443"

providers:
  kubernetescrd:
    namespaces:
      - production
    throttleDuration: 2s

certificatesResolvers:
  letsencrypt:
    acme:
      email: admin@example.com
      storage: /data/acme.json
      httpChallenge:
        entryPoint: web

metrics:
  prometheus: {}

tracing:
  otlp:
    grpc:
      endpoint: "otel-collector:4317"

api:
  dashboard: true

log:
  level: INFO
  format: json
```

```yaml
# IngressRoute for an API service
apiVersion: traefik.io/v1alpha1
kind: IngressRoute
metadata:
  name: api-route
  namespace: production
spec:
  entryPoints:
    - websecure
  routes:
    - match: Host(`api.example.com`)
      kind: Rule
      middlewares:
        - name: rate-limit
        - name: cors
        - name: auth
      services:
        - name: api-service
          port: 8080
  tls:
    certResolver: letsencrypt

---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: rate-limit
  namespace: production
spec:
  rateLimit:
    average: 100
    burst: 200

---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: cors
  namespace: production
spec:
  headers:
    accessControlAllowMethods:
      - GET
      - POST
      - PUT
      - DELETE
    accessControlAllowOriginList:
      - https://app.example.com
    accessControlMaxAge: 100
```

## Key Takeaways

1. **Yaegi plugins** are best for simple Go-based customizations

2. **WASM plugins** enable any-language plugins with isolation

3. **REST API** provides runtime visibility and integration

4. **HTTP provider** enables external configuration management

5. **ForwardAuth** delegates authentication cleanly

6. **Weighted services** enable canary deployments

7. **Metrics/tracing** integrate with standard observability stacks

## Next Steps

- **Try it:** Create a simple Yaegi plugin
- **Next post:** [Performance Analysis](05-performance-analysis.md)
- **Explore:** Check the [Traefik Plugin Catalog](https://plugins.traefik.io/)

## Code Files to Explore

| Feature | File |
|---------|------|
| Plugin Manager | [`pkg/plugins/plugins.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/plugins.go) |
| Yaegi Runtime | [`pkg/plugins/middlewareyaegi.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/middlewareyaegi.go) |
| WASM Runtime | [`pkg/plugins/middlewarewasm.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/plugins/middlewarewasm.go) |
| API Handler | [`pkg/api/handler.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/api/handler.go) |
| HTTP Provider | [`pkg/provider/http/http.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/http/http.go) |
| Forward Auth | [`pkg/middlewares/auth/forward.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/auth/forward.go) |

---

*Continue to [Part 5: Performance Analysis](05-performance-analysis.md) to understand Traefik's performance characteristics.*
