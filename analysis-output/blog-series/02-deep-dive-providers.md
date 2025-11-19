# Part 2: Deep Dive - The Provider System

> **Based on commit:** [`2ad42cd`](https://github.com/traefik/traefik/tree/2ad42cd0ec2ebcc159f20544e45768d2e017b33b)
> **Reading time:** 18 minutes

## What You'll Learn

- How providers auto-discover services from your infrastructure
- The Provider interface and aggregation pattern
- Implementation details of Docker, Kubernetes, and File providers
- Configuration merging and conflict resolution

## Introduction

Traefik's killer feature is automatic service discovery. Deploy a container, and Traefik configures itself. Scale a Kubernetes deployment, and load balancing updates automatically. This post explores the provider system that makes this possible.

## The Provider Interface

At its core, a provider is simple:

```go
// pkg/provider/provider.go
type Provider interface {
    Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error
    Init() error
}
```

Every provider—Docker, Kubernetes, Consul, File—implements this interface. The `Provide` method watches something and sends configuration updates through a channel.

```go
// Dynamic configuration message
type Message struct {
    ProviderName  string
    Configuration *Configuration
}
```

**Key insight:** Providers are **push-based**. They don't poll periodically; they watch for events and push updates immediately.

**Code reference:** [`pkg/provider/provider.go:22`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/provider.go#L22)

## The Aggregator: Merging Multiple Providers

When you run multiple providers (e.g., Docker + File), the aggregator combines their configurations:

```
┌──────────┐  ┌──────────┐  ┌──────────┐
│  Docker  │  │   File   │  │   K8s    │
│ Provider │  │ Provider │  │ Provider │
└────┬─────┘  └────┬─────┘  └────┬─────┘
     │             │             │
     └─────────────┼─────────────┘
                   ▼
          ┌────────────────┐
          │   Aggregator   │
          │                │
          │ - Merge configs│
          │ - Resolve names│
          │ - Deduplicate  │
          └───────┬────────┘
                  ▼
          ┌────────────────┐
          │  Config Watcher│
          └────────────────┘
```

```go
// pkg/provider/aggregator/aggregator.go
func (a *Aggregator) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    // Start all providers concurrently
    for _, p := range a.providers {
        safe.Go(func() {
            p.Provide(a.internalChan, pool)
        })
    }

    // Merge configurations as they arrive
    for msg := range a.internalChan {
        a.configurations[msg.ProviderName] = msg.Configuration
        merged := a.mergeConfigurations()
        configurationChan <- merged
    }
}
```

**Naming convention:** Resources are prefixed with `@providername` to avoid conflicts:
- `myrouter@docker` - Router from Docker provider
- `myrouter@file` - Router from File provider (different resource!)

**Code reference:** [`pkg/provider/aggregator/aggregator.go:78`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/aggregator/aggregator.go#L78)

## Docker Provider: Label-Based Discovery

The Docker provider watches the Docker daemon for container events and reads Traefik labels.

### How It Works

```go
// pkg/provider/docker/docker.go
func (p *Provider) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    // Watch for container events
    eventsChan, errsChan := p.client.Events(ctx, events.ListOptions{
        Filters: filters.NewArgs(
            filters.Arg("type", "container"),
        ),
    })

    for {
        select {
        case event := <-eventsChan:
            // Container started/stopped/updated
            configuration := p.buildConfiguration(ctx)
            configurationChan <- dynamic.Message{
                ProviderName:  "docker",
                Configuration: configuration,
            }
        case err := <-errsChan:
            // Handle error
        }
    }
}
```

### Label Syntax

Docker labels define Traefik configuration:

```bash
docker run -d \
  --label "traefik.enable=true" \
  --label "traefik.http.routers.myapp.rule=Host(\`myapp.local\`)" \
  --label "traefik.http.routers.myapp.entrypoints=websecure" \
  --label "traefik.http.routers.myapp.tls=true" \
  --label "traefik.http.services.myapp.loadbalancer.server.port=8080" \
  myimage
```

The provider parses these into:

```go
// pkg/provider/docker/config.go
func (p *Provider) buildConfiguration(ctx context.Context) *dynamic.Configuration {
    containers, _ := p.client.ContainerList(ctx, container.ListOptions{})

    for _, container := range containers {
        labels := container.Labels
        // Parse labels into routers, services, middlewares
        router := p.parseRouterLabels(labels)
        service := p.parseServiceLabels(labels)
        // ...
    }
}
```

### Key Features

1. **Automatic port detection**: If only one port is exposed, Traefik uses it automatically
2. **Network awareness**: Uses container network IPs, not published ports
3. **Swarm mode**: Discovers services across the swarm cluster
4. **Constraint filtering**: Only consider containers matching specific labels

**Code reference:** [`pkg/provider/docker/docker.go:154`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/docker/docker.go#L154)

## Kubernetes Provider: CRDs and Ingress

Kubernetes is Traefik's most complex provider, supporting multiple resource types.

### Supported Resources

| Resource | Type | Description |
|----------|------|-------------|
| Ingress | Standard K8s | Basic HTTP routing |
| IngressRoute | Traefik CRD | Advanced HTTP routing |
| IngressRouteTCP | Traefik CRD | TCP routing |
| IngressRouteUDP | Traefik CRD | UDP routing |
| Middleware | Traefik CRD | Reusable middleware configs |
| HTTPRoute | Gateway API | Modern K8s routing |

### Using Informers

Rather than polling the API, Traefik uses Kubernetes informers:

```go
// pkg/provider/kubernetes/crd/kubernetes.go
func (p *Provider) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    // Create informers for each resource type
    factory := informers.NewSharedInformerFactory(p.client, resyncPeriod)

    // Watch IngressRoutes
    ingressRouteInformer := factory.Traefik().V1alpha1().IngressRoutes().Informer()
    ingressRouteInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
        AddFunc:    p.handleAdd,
        UpdateFunc: p.handleUpdate,
        DeleteFunc: p.handleDelete,
    })

    // When any resource changes, rebuild configuration
    p.eventHandler = func() {
        conf := p.buildConfiguration()
        configurationChan <- dynamic.Message{
            ProviderName:  "kubernetescrd",
            Configuration: conf,
        }
    }
}
```

### Example IngressRoute

```yaml
apiVersion: traefik.io/v1alpha1
kind: IngressRoute
metadata:
  name: myapp
spec:
  entryPoints:
    - websecure
  routes:
    - match: Host(`myapp.example.com`) && PathPrefix(`/api`)
      kind: Rule
      services:
        - name: myapp-service
          port: 80
      middlewares:
        - name: rate-limit
  tls:
    certResolver: letsencrypt
```

### Gateway API Support

Traefik also implements the Kubernetes Gateway API:

```go
// pkg/provider/kubernetes/gateway/kubernetes.go
func (p *Provider) buildConfiguration(ctx context.Context) *dynamic.Configuration {
    // Watch Gateway, HTTPRoute, GRPCRoute resources
    gateways := p.client.GetGateways()
    httpRoutes := p.client.GetHTTPRoutes()

    for _, route := range httpRoutes {
        // Build routers and services from HTTPRoute spec
    }
}
```

**Code reference:** [`pkg/provider/kubernetes/crd/kubernetes.go:201`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/kubernetes/crd/kubernetes.go#L201)

## File Provider: Static Yet Dynamic

The File provider watches configuration files and reloads on changes.

```go
// pkg/provider/file/file.go
func (p *Provider) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    if p.Watch {
        // Use fsnotify to watch for file changes
        watcher, _ := fsnotify.NewWatcher()
        watcher.Add(p.Filename)

        for {
            select {
            case event := <-watcher.Events:
                if event.Op&fsnotify.Write == fsnotify.Write {
                    configuration := p.loadConfiguration()
                    configurationChan <- dynamic.Message{
                        ProviderName:  "file",
                        Configuration: configuration,
                    }
                }
            }
        }
    }
}
```

### Directory Mode

Watch an entire directory of config files:

```yaml
# traefik.yml (static)
providers:
  file:
    directory: /etc/traefik/conf.d
    watch: true
```

Any `.yml` or `.toml` file in the directory is loaded and merged.

### Template Support

File configurations support Go templates:

```yaml
# routers.yml
http:
  routers:
    {{range $i, $svc := .Services}}
    router-{{$svc.Name}}:
      rule: "Host(`{{$svc.Domain}}`)"
      service: "{{$svc.Name}}"
    {{end}}
```

**Code reference:** [`pkg/provider/file/file.go:89`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/file/file.go#L89)

## Consul Catalog Provider

Discovers services registered in Consul's service catalog:

```go
// pkg/provider/consulcatalog/consul_catalog.go
func (p *Provider) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    // Watch Consul for service changes
    watchPlan, _ := watch.Parse(map[string]interface{}{
        "type": "services",
    })

    watchPlan.Handler = func(idx uint64, data interface{}) {
        services := data.(map[string][]string)
        configuration := p.buildConfiguration(services)
        configurationChan <- dynamic.Message{
            ProviderName:  "consulcatalog",
            Configuration: configuration,
        }
    }

    watchPlan.Run(p.Address)
}
```

Services are configured via Consul tags:

```bash
# Register service with Consul
consul services register -name=myapp \
  -tag="traefik.enable=true" \
  -tag="traefik.http.routers.myapp.rule=Host(\`myapp.local\`)"
```

**Code reference:** [`pkg/provider/consulcatalog/consul_catalog.go:142`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/consulcatalog/consul_catalog.go#L142)

## Configuration Merging Deep Dive

When configurations arrive from multiple providers, they're merged carefully:

```go
// pkg/config/runtime/runtime.go
func (c *Configuration) Merge(conf *dynamic.Configuration) {
    // Merge HTTP routers
    for name, router := range conf.HTTP.Routers {
        qualifiedName := name + "@" + providerName
        c.HTTP.Routers[qualifiedName] = router
    }

    // Merge HTTP services
    for name, service := range conf.HTTP.Services {
        qualifiedName := name + "@" + providerName
        c.HTTP.Services[qualifiedName] = service
    }

    // Merge middlewares, TLS configs, etc.
}
```

### Conflict Resolution

What happens when two providers define the same name?

1. **Provider qualification**: Names become `name@provider`
2. **Priority**: If explicitly set, higher priority wins
3. **Deterministic**: Same config always produces same result

```yaml
# Docker container
labels:
  - "traefik.http.routers.api.rule=Host(`api.local`)"
# Creates: api@docker

# File provider
http:
  routers:
    api:
      rule: "Host(`api.local`)"
# Creates: api@file

# These are DIFFERENT routers!
```

## Provider-Specific Features

### Constraints

Filter which resources each provider handles:

```yaml
providers:
  docker:
    constraints: "Label(`traefik.env`, `production`)"

  kubernetes:
    namespaces:
      - production
      - staging
```

### Throttling

Prevent cascade updates when many changes happen:

```yaml
providers:
  docker:
    throttleDuration: 2s
```

### TLS Certificate Discovery

Providers can also discover TLS certificates:

```go
// Kubernetes secrets
type TLSConfiguration struct {
    Certificates []*tls.CertAndStores
    Options      map[string]tls.Options
    Stores       map[string]tls.Store
}
```

## Building Your Own Provider

Let's sketch a custom provider:

```go
package myprovider

import (
    "github.com/traefik/traefik/v3/pkg/config/dynamic"
    "github.com/traefik/traefik/v3/pkg/safe"
)

type Provider struct {
    // Configuration fields
}

func (p *Provider) Init() error {
    // Validate configuration
    return nil
}

func (p *Provider) Provide(configurationChan chan<- dynamic.Message, pool *safe.Pool) error {
    // Watch your data source
    for {
        // When something changes:
        conf := p.buildConfiguration()
        configurationChan <- dynamic.Message{
            ProviderName:  "myprovider",
            Configuration: conf,
        }
    }
}

func (p *Provider) buildConfiguration() *dynamic.Configuration {
    return &dynamic.Configuration{
        HTTP: &dynamic.HTTPConfiguration{
            Routers: map[string]*dynamic.Router{
                "myrouter": {
                    Rule:    "Host(`example.com`)",
                    Service: "myservice",
                },
            },
            Services: map[string]*dynamic.Service{
                "myservice": {
                    LoadBalancer: &dynamic.ServersLoadBalancer{
                        Servers: []dynamic.Server{
                            {URL: "http://10.0.0.1:8080"},
                        },
                    },
                },
            },
        },
    }
}
```

## Performance Considerations

### Event Coalescing

Providers don't send updates for every tiny change. They coalesce events:

```go
// Wait for a brief period to batch multiple changes
time.Sleep(throttleDuration)
// Then send one merged configuration
```

### Incremental Updates

Some providers track what changed:
- Docker: Full rebuild (simple, reliable)
- Kubernetes: Informer cache (efficient)
- File: Full reload on change

### Memory Impact

Each provider keeps its current configuration in memory. With many services, this adds up:
- 1000 services ≈ 10-50 MB depending on complexity

## Debugging Provider Issues

### Common Problems

1. **Service not appearing**
   - Check labels/annotations are correct
   - Verify constraints match
   - Look at Traefik logs for parsing errors

2. **Wrong IP/port discovered**
   - Docker: Check network configuration
   - K8s: Verify service selectors

3. **Updates not reflecting**
   - Check provider is running (API logs)
   - Verify watch permissions
   - Check throttle duration

### Debug Logging

Enable debug mode to see provider activity:

```yaml
log:
  level: DEBUG
```

Look for messages like:
```
level=debug msg="Configuration received" providerName=docker
level=debug msg="Skipping container" container=xxx reason="no traefik.enable label"
```

## Key Takeaways

1. **Providers push configuration** - They watch infrastructure and send updates through channels

2. **Aggregator merges everything** - Names are qualified with `@provider` to avoid conflicts

3. **Each provider has strengths**:
   - Docker: Simple label-based config
   - Kubernetes: Rich CRD support
   - File: Template support for complex configs
   - Consul: Service mesh integration

4. **Event-driven, not polling** - Providers react to changes immediately

5. **Extensible design** - Implementing a new provider is straightforward

## Next Steps

- **Hands-on:** Enable multiple providers and see how they merge
- **Next post:** [Patterns and Practices](03-patterns-practices.md)
- **Explore:** Try the HTTP provider for external configuration sources

## Code Files to Explore

| Provider | Main File |
|----------|-----------|
| Interface | [`pkg/provider/provider.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/provider.go) |
| Aggregator | [`pkg/provider/aggregator/aggregator.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/aggregator/aggregator.go) |
| Docker | [`pkg/provider/docker/docker.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/docker/docker.go) |
| Kubernetes CRD | [`pkg/provider/kubernetes/crd/kubernetes.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/kubernetes/crd/kubernetes.go) |
| File | [`pkg/provider/file/file.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/file/file.go) |
| Consul | [`pkg/provider/consulcatalog/consul_catalog.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/consulcatalog/consul_catalog.go) |

---

*Continue to [Part 3: Patterns and Practices](03-patterns-practices.md) to learn the design patterns that make Traefik maintainable.*
