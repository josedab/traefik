# Part 3: Patterns and Practices in Traefik

> **Based on commit:** [`2ad42cd`](https://github.com/traefik/traefik/tree/2ad42cd0ec2ebcc159f20544e45768d2e017b33b)
> **Reading time:** 16 minutes

## What You'll Learn

- Design patterns used throughout the codebase
- Middleware chain implementation (Chain of Responsibility)
- Error handling and resilience patterns
- Testing strategies and code organization

## Introduction

Traefik's codebase is a study in practical Go patterns. With 70,000+ lines of source code and 14 provider implementations, maintaining consistency requires discipline. This post explores the patterns that make Traefik's code readable and maintainable.

## Pattern 1: Chain of Responsibility (Middlewares)

The most prominent pattern in Traefik is the middleware chain. Each middleware wraps the next, forming a processing pipeline.

### Implementation

Traefik uses the Alice library for middleware composition:

```go
// pkg/server/middleware/middlewares.go
func (b *Builder) BuildChain(ctx context.Context, names []string) (*alice.Chain, error) {
    chain := alice.New()

    for _, name := range names {
        constructor, err := b.buildConstructor(ctx, name)
        if err != nil {
            return nil, err
        }
        chain = chain.Append(constructor)
    }

    return &chain, nil
}
```

Each middleware implements `alice.Constructor`:

```go
type Constructor func(http.Handler) (http.Handler, error)
```

### Example: Rate Limiter Middleware

```go
// pkg/middlewares/ratelimiter/rate_limiter.go
type rateLimiter struct {
    next    http.Handler  // Next handler in chain
    limiter *rate.Limiter
    name    string
}

func New(ctx context.Context, next http.Handler, config Config, name string) (http.Handler, error) {
    limiter := rate.NewLimiter(rate.Limit(config.Average), int(config.Burst))

    return &rateLimiter{
        next:    next,
        limiter: limiter,
        name:    name,
    }, nil
}

func (r *rateLimiter) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    if !r.limiter.Allow() {
        http.Error(rw, "Too Many Requests", http.StatusTooManyRequests)
        return
    }

    // Pass to next handler
    r.next.ServeHTTP(rw, req)
}
```

### Pattern Benefits

1. **Single responsibility**: Each middleware does one thing
2. **Composable**: Mix and match as needed
3. **Testable**: Test each middleware in isolation
4. **Order control**: Explicit processing sequence

**Code reference:** [`pkg/server/middleware/middlewares.go:43`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/middleware/middlewares.go#L43)

## Pattern 2: Strategy Pattern (Load Balancing)

Load balancing algorithms are interchangeable strategies:

```go
// pkg/server/service/loadbalancer/balancer.go
type Balancer interface {
    Next() (*url.URL, error)
    AddServer(server *url.URL)
    RemoveServer(server *url.URL)
}
```

### Implementations

```go
// Weighted Round Robin
// pkg/server/service/loadbalancer/wrr/wrr.go
type WRR struct {
    servers []*server
    mutex   sync.RWMutex
    index   int
}

func (w *WRR) Next() (*url.URL, error) {
    w.mutex.Lock()
    defer w.mutex.Unlock()

    // Select based on weights
    // ...
}

// Random selection with P2C
// pkg/server/service/loadbalancer/p2c/p2c.go
type P2C struct {
    servers []*server
    mutex   sync.RWMutex
}

func (p *P2C) Next() (*url.URL, error) {
    // Power of two choices algorithm
    // ...
}
```

### Usage

The service factory selects the appropriate strategy:

```go
// pkg/server/service/service.go
func (m *Manager) buildLoadBalancer(config *dynamic.ServersLoadBalancer) (http.Handler, error) {
    var balancer Balancer

    switch config.Strategy {
    case "wrr":
        balancer = wrr.New()
    case "p2c":
        balancer = p2c.New()
    default:
        balancer = wrr.New()
    }

    for _, server := range config.Servers {
        balancer.AddServer(server.URL)
    }

    return &loadBalancerHandler{balancer: balancer}, nil
}
```

**Code reference:** [`pkg/server/service/loadbalancer/wrr/wrr.go:34`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/loadbalancer/wrr/wrr.go#L34)

## Pattern 3: Factory Pattern (Service Creation)

Traefik uses factories to construct complex objects:

```go
// pkg/server/service/service.go
type Manager struct {
    // Dependencies
    tlsManager    *tls.Manager
    roundTripperManager *RoundTripperManager
}

func (m *Manager) BuildHTTP(rootCtx context.Context, serviceName string) (http.Handler, error) {
    conf := m.configs[serviceName]

    switch {
    case conf.LoadBalancer != nil:
        return m.buildLoadBalancer(ctx, conf.LoadBalancer)
    case conf.Weighted != nil:
        return m.buildWeighted(ctx, conf.Weighted)
    case conf.Mirroring != nil:
        return m.buildMirroring(ctx, conf.Mirroring)
    case conf.Failover != nil:
        return m.buildFailover(ctx, conf.Failover)
    default:
        return nil, errors.New("unknown service type")
    }
}
```

### Router Factory

```go
// pkg/server/routerfactory.go
type RouterFactory struct {
    serviceManager    *service.Manager
    middlewareBuilder *middleware.Builder
    tlsManager        *tls.Manager
}

func (f *RouterFactory) CreateRouters(conf *runtime.Configuration) (map[string]http.Handler, error) {
    routers := make(map[string]http.Handler)

    for name, routerConfig := range conf.Routers {
        handler, err := f.buildRouter(routerConfig)
        if err != nil {
            return nil, err
        }
        routers[name] = handler
    }

    return routers, nil
}
```

**Code reference:** [`pkg/server/service/service.go:108`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/service.go#L108)

## Pattern 4: Observer Pattern (Configuration Watching)

The configuration system uses observer pattern for updates:

```go
// pkg/server/configurationwatcher.go
type ConfigurationWatcher struct {
    providers []provider.Provider
    listeners []func(*dynamic.Configuration)
}

func (c *ConfigurationWatcher) AddListener(listener func(*dynamic.Configuration)) {
    c.listeners = append(c.listeners, listener)
}

func (c *ConfigurationWatcher) notify(conf *dynamic.Configuration) {
    for _, listener := range c.listeners {
        listener(conf)
    }
}

func (c *ConfigurationWatcher) Start() {
    for msg := range c.configurationChan {
        // Merge and validate
        merged := c.merge(msg)

        // Notify all listeners
        c.notify(merged)
    }
}
```

Listeners include:
- Router rebuilder
- TLS certificate manager
- Metrics updater
- API cache

**Code reference:** [`pkg/server/configurationwatcher.go:67`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/configurationwatcher.go#L67)

## Pattern 5: Adapter Pattern (Providers)

Each provider adapts its source to Traefik's configuration model:

```go
// Docker adapter
func (p *DockerProvider) buildRouter(container docker.Container) *dynamic.Router {
    // Adapt Docker labels to Traefik router
    return &dynamic.Router{
        Rule:        container.Labels["traefik.http.routers.X.rule"],
        Service:     container.Labels["traefik.http.routers.X.service"],
        EntryPoints: parseEntryPoints(container.Labels),
    }
}

// Kubernetes adapter
func (p *K8sProvider) buildRouter(ingress *v1.Ingress) *dynamic.Router {
    // Adapt Ingress to Traefik router
    return &dynamic.Router{
        Rule:    buildRuleFromIngress(ingress),
        Service: buildServiceName(ingress),
    }
}
```

All providers produce the same output type (`*dynamic.Configuration`), despite consuming different inputs.

## Pattern 6: Atomic Switching (Zero-Downtime Updates)

Traefik updates handlers atomically without dropping requests:

```go
// pkg/server/router/router.go
type HTTPHandlerSwitcher struct {
    handler atomic.Value
}

func (h *HTTPHandlerSwitcher) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Atomically get current handler
    handler := h.handler.Load().(http.Handler)
    handler.ServeHTTP(rw, req)
}

func (h *HTTPHandlerSwitcher) UpdateHandler(newHandler http.Handler) {
    // Atomically swap handler
    h.handler.Store(newHandler)
}
```

When configuration changes:
1. Build new routing table completely
2. Atomically swap the handler pointer
3. In-flight requests continue on old handler
4. New requests use new handler

**Code reference:** [`pkg/server/router/router.go:47`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/router/router.go#L47)

## Error Handling Patterns

### Structured Errors

Traefik uses wrapped errors with context:

```go
// pkg/provider/kubernetes/crd/kubernetes.go
func (p *Provider) loadIngress(namespace, name string) error {
    ingress, err := p.client.Get(namespace, name)
    if err != nil {
        return fmt.Errorf("failed to get ingress %s/%s: %w", namespace, name, err)
    }
    // ...
}
```

### Graceful Degradation

Configuration errors don't crash Traefik:

```go
// pkg/server/configurationwatcher.go
func (c *ConfigurationWatcher) applyConfiguration(conf *dynamic.Configuration) {
    // Validate routers
    for name, router := range conf.HTTP.Routers {
        if err := validateRouter(router); err != nil {
            log.Error().Err(err).Str("router", name).Msg("Invalid router configuration")
            // Mark as invalid but continue
            router.Status = "invalid"
            continue
        }
    }

    // Apply valid configuration
    c.notify(conf)
}
```

### Recovery Middleware

Panic recovery at the top of middleware chains:

```go
// pkg/middlewares/recovery/recovery.go
func (r *recovery) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    defer func() {
        if err := recover(); err != nil {
            log.Error().Interface("error", err).Msg("Recovered from panic")
            http.Error(rw, "Internal Server Error", http.StatusInternalServerError)
        }
    }()

    r.next.ServeHTTP(rw, req)
}
```

## Testing Patterns

### Table-Driven Tests

Standard Go pattern used throughout:

```go
// pkg/middlewares/headers/headers_test.go
func TestHeaders(t *testing.T) {
    tests := []struct {
        name           string
        config         Config
        requestHeaders map[string]string
        expected       map[string]string
    }{
        {
            name: "add header",
            config: Config{
                CustomRequestHeaders: map[string]string{
                    "X-Custom": "value",
                },
            },
            requestHeaders: map[string]string{},
            expected: map[string]string{
                "X-Custom": "value",
            },
        },
        // More test cases...
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            // Test implementation
        })
    }
}
```

### Mock Implementations

Providers have dedicated mocks:

```go
// pkg/provider/kubernetes/ingress/client_mock_test.go
type clientMock struct {
    ingresses      []*netv1.Ingress
    services       []*corev1.Service
    secrets        []*corev1.Secret
    apiServiceError error
}

func (c *clientMock) GetIngresses() []*netv1.Ingress {
    return c.ingresses
}
```

### Test Helpers

Shared utilities in `pkg/testhelpers/`:

```go
// pkg/testhelpers/helpers.go
func MustNewRequest(method, url string, body io.Reader) *http.Request {
    req, err := http.NewRequest(method, url, body)
    if err != nil {
        panic(err)
    }
    return req
}
```

### Integration Test Suites

Testify suites for integration tests:

```go
// integration/simple_test.go
type SimpleSuite struct {
    BaseSuite
}

func TestSimpleSuite(t *testing.T) {
    suite.Run(t, new(SimpleSuite))
}

func (s *SimpleSuite) SetupSuite() {
    s.BaseSuite.SetupSuite()
    // Start test containers
}

func (s *SimpleSuite) TestBasicRouting() {
    // Test implementation
}
```

## Code Organization Patterns

### Package by Feature

Middlewares are organized by feature:

```
pkg/middlewares/
├── auth/           # Authentication
├── compress/       # Compression
├── headers/        # Header manipulation
├── ratelimiter/    # Rate limiting
└── retry/          # Retry logic
```

### Internal Subpackages

Complex packages have internal organization:

```
pkg/provider/kubernetes/
├── crd/            # Custom Resource Definitions
├── gateway/        # Gateway API
├── ingress/        # Standard Ingress
└── k8s/            # Shared K8s utilities
```

### Configuration Separation

Static and dynamic configs in separate packages:

```
pkg/config/
├── static/         # Startup configuration
└── dynamic/        # Runtime configuration
```

## Concurrency Patterns

### Safe Goroutine Pool

```go
// pkg/safe/safe.go
type Pool struct {
    waitGroup sync.WaitGroup
    ctx       context.Context
}

func (p *Pool) Go(goroutine func()) {
    p.waitGroup.Add(1)
    go func() {
        defer p.waitGroup.Done()
        defer func() {
            if err := recover(); err != nil {
                log.Error().Interface("error", err).Msg("Panic in goroutine")
            }
        }()
        goroutine()
    }()
}
```

### Mutex Patterns

Consistent mutex usage:

```go
type service struct {
    servers []server
    mutex   sync.RWMutex
}

func (s *service) GetServers() []server {
    s.mutex.RLock()
    defer s.mutex.RUnlock()
    return s.servers
}

func (s *service) AddServer(srv server) {
    s.mutex.Lock()
    defer s.mutex.Unlock()
    s.servers = append(s.servers, srv)
}
```

## Best Practices Observed

### 1. Interface Segregation

Small, focused interfaces:

```go
// Good: Specific interface
type Provider interface {
    Provide(chan<- dynamic.Message, *safe.Pool) error
    Init() error
}

// Not: Large interface with everything
```

### 2. Dependency Injection

Constructor injection throughout:

```go
func NewManager(tlsManager *tls.Manager, roundTripper http.RoundTripper) *Manager {
    return &Manager{
        tlsManager:   tlsManager,
        roundTripper: roundTripper,
    }
}
```

### 3. Context Propagation

Context flows through the call stack:

```go
func (m *Manager) BuildHTTP(ctx context.Context, name string) (http.Handler, error) {
    // Pass context to sub-builders
    return m.buildLoadBalancer(ctx, config)
}
```

### 4. Logging with Context

Structured logging with fields:

```go
log.Debug().
    Str("router", name).
    Str("service", serviceName).
    Msg("Building router")
```

## Anti-Patterns Avoided

### Global State
Configuration and services are explicitly passed, not global.

### Magic Strings
Constants and enums instead of string literals:
```go
const (
    ProviderDocker     = "docker"
    ProviderKubernetes = "kubernetes"
)
```

### Tight Coupling
Interfaces between layers allow substitution.

## Key Takeaways

1. **Chain of Responsibility** enables composable request processing

2. **Strategy Pattern** makes load balancing algorithms swappable

3. **Factory Pattern** centralizes complex object creation

4. **Atomic updates** provide zero-downtime configuration changes

5. **Table-driven tests** ensure comprehensive coverage

6. **Package by feature** keeps related code together

7. **Context propagation** enables cancellation and tracing

## Next Steps

- **Apply these patterns:** Use them in your own Go projects
- **Next post:** [Extending and Integrating Traefik](04-extending-integrating.md)
- **Explore:** Read the middleware implementations as pattern examples

## Code Files to Explore

| Pattern | Example File |
|---------|-------------|
| Chain of Responsibility | [`pkg/server/middleware/middlewares.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/middleware/middlewares.go) |
| Strategy | [`pkg/server/service/loadbalancer/wrr/wrr.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/loadbalancer/wrr/wrr.go) |
| Factory | [`pkg/server/service/service.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/service/service.go) |
| Observer | [`pkg/server/configurationwatcher.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/configurationwatcher.go) |
| Atomic Switching | [`pkg/server/router/router.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/server/router/router.go) |

---

*Continue to [Part 4: Extending and Integrating Traefik](04-extending-integrating.md) to learn how to customize Traefik for your needs.*
