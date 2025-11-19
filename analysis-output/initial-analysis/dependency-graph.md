# Traefik Dependency Analysis

> **Commit:** `2ad42cd0ec2ebcc159f20544e45768d2e017b33b`
> **Go Version:** 1.24.0

## Dependency Overview

| Category | Count | Key Libraries |
|----------|-------|---------------|
| Direct Dependencies | 100+ | See below |
| Total (with indirect) | 410+ | Including transitive |

## Core Technology Stack

### HTTP & Networking

| Library | Version | Purpose | Status |
|---------|---------|---------|--------|
| `gorilla/mux` | v1.8.1 | HTTP router | Stable, mature |
| `gorilla/websocket` | v1.5.4 | WebSocket support | Active |
| `valyala/fasthttp` | v1.58.0 | High-performance HTTP | Active |
| `quic-go/quic-go` | v0.55.0 | HTTP/3 QUIC protocol | Active |
| `google.golang.org/grpc` | v1.76.0 | gRPC support | Active |
| `traefik/grpc-web` | v0.16.0 | gRPC-Web bridge | Maintained |
| `pires/go-proxyproto` | v0.8.1 | PROXY protocol | Stable |

### Reverse Proxy & Load Balancing

| Library | Version | Purpose | Notes |
|---------|---------|---------|-------|
| `vulcand/oxy` | v2.0.3 | Core proxy engine | Foundation for LB |
| `vulcand/predicate` | v1.2.0 | Rule matching | Route evaluation |

### Cloud Providers

#### AWS
| Library | Version | Purpose |
|---------|---------|---------|
| `aws/aws-sdk-go-v2` | v1.39.4 | AWS SDK core |
| `aws-sdk-go-v2/service/ecs` | v1.53.15 | ECS provider |
| `aws-sdk-go-v2/service/ec2` | v1.203.1 | EC2 discovery |

#### Azure & Google Cloud
| Library | Version | Purpose |
|---------|---------|---------|
| `Azure/azure-sdk-for-go` | v68.0.0 | Azure SDK |
| `google.golang.org/api` | v0.254.0 | Google Cloud API |

### Kubernetes

| Library | Version | Purpose |
|---------|---------|---------|
| `k8s.io/client-go` | v0.34.1 | K8s client |
| `k8s.io/api` | v0.34.1 | K8s API types |
| `sigs.k8s.io/gateway-api` | v1.4.0 | Gateway API |
| `sigs.k8s.io/controller-runtime` | v0.22.1 | Controller framework |
| `knative.dev/networking` | v0.0.0-20241022 | Knative support |

### Service Discovery

| Library | Version | Purpose |
|---------|---------|---------|
| `hashicorp/consul/api` | v1.26.1 | Consul client |
| `kvtools/etcdv3` | v1.0.3 | etcd v3 |
| `kvtools/redis` | v1.2.0 | Redis KV |
| `kvtools/zookeeper` | v1.0.2 | ZooKeeper |
| `docker/docker` | v28.3.3 | Docker API |
| `hashicorp/nomad/api` | v0.0.0-20231213 | Nomad client |

### Configuration

| Library | Version | Purpose |
|---------|---------|---------|
| `traefik/paerser` | v0.2.2 | Config parser |
| `BurntSushi/toml` | v1.5.0 | TOML parsing |
| `gopkg.in/yaml.v3` | v3.0.1 | YAML parsing |

### Logging

| Library | Version | Purpose | Usage |
|---------|---------|---------|-------|
| `rs/zerolog` | v1.33.0 | Structured logging | **Primary** |
| `sirupsen/logrus` | v1.9.3 | Structured logging | Legacy support |
| `natefinch/lumberjack` | v2.2.1 | Log rotation | File output |

### Observability

| Library | Version | Purpose |
|---------|---------|---------|
| `prometheus/client_golang` | v1.23.0 | Prometheus metrics |
| `go.opentelemetry.io/otel` | v1.38.0 | OpenTelemetry core |
| `otel/exporters/otlp/*` | v1.38.0 | OTLP exporters |
| `influxdata/influxdb-client-go` | v2.7.0 | InfluxDB metrics |

### Security & TLS

| Library | Version | Purpose |
|---------|---------|---------|
| `go-acme/lego` | v4.28.0 | ACME/Let's Encrypt |
| `spiffe/go-spiffe` | v2.5.0 | SPIFFE identity |
| `golang.org/x/crypto` | v0.43.0 | Cryptography |

### Testing

| Library | Version | Purpose |
|---------|---------|---------|
| `stretchr/testify` | v1.11.1 | Test assertions |
| `testcontainers/testcontainers-go` | v0.32.0 | Container testing |

### Plugin System

| Library | Version | Purpose |
|---------|---------|---------|
| `traefik/yaegi` | v0.16.1 | Go interpreter |
| `tetratelabs/wazero` | v1.8.0 | WASM runtime |
| `http-wasm/http-wasm-host-go` | v0.7.0 | HTTP-WASM spec |

## Dependency Graph Visualization

```mermaid
graph TB
    subgraph "Entry Layer"
        CLI[CLI/Config]
    end

    subgraph "Core Dependencies"
        GMux[gorilla/mux]
        Oxy[vulcand/oxy]
        GRPC[google.golang.org/grpc]
    end

    subgraph "Providers"
        K8s[k8s.io/client-go]
        Docker[docker/docker]
        Consul[hashicorp/consul]
        AWS[aws-sdk-go-v2]
    end

    subgraph "Observability"
        OTel[OpenTelemetry]
        Prom[Prometheus]
        Zerolog[rs/zerolog]
    end

    subgraph "Security"
        ACME[go-acme/lego]
        SPIFFE[go-spiffe]
    end

    CLI --> GMux
    CLI --> Oxy
    GMux --> Oxy
    Oxy --> K8s
    Oxy --> Docker
    Oxy --> Consul
    Oxy --> AWS
    CLI --> OTel
    CLI --> Prom
    CLI --> Zerolog
    CLI --> ACME
    CLI --> SPIFFE
```

## Dependency Health Assessment

### Up-to-Date (Latest Versions)
- Go 1.24.0 - Cutting edge
- Kubernetes v0.34.1 - Latest stable
- OpenTelemetry v1.38.0 - Latest
- gRPC v1.76.0 - Latest
- Docker v28.3.3 - Latest

### Stable & Mature
- `gorilla/mux` - Battle-tested, archived but stable
- `prometheus/client_golang` - Production-proven
- `rs/zerolog` - High-performance, stable

### Requires Attention
| Library | Issue | Recommendation |
|---------|-------|----------------|
| `sirupsen/logrus` | Duplicate logging | Consider removing |
| `influxdb1-client` | Legacy v1.x | Migrate to v2 only |
| `hashicorp/nomad/api` | Untagged | Pin specific commit |

### Internal/Forked Dependencies
These are maintained by Traefik/Containous:
- `github.com/containous/alice` - Middleware chaining
- `github.com/traefik/paerser` - Config parser
- `github.com/traefik/yaegi` - Go interpreter
- Custom forks of `go-http-auth`, `gorilla/mux`

## License Compatibility

| License | Libraries | Compatible |
|---------|-----------|------------|
| MIT | Most dependencies | Yes |
| Apache 2.0 | AWS, K8s, OTel | Yes |
| BSD | Google, Docker | Yes |
| MPL 2.0 | HashiCorp (Consul) | Yes |

**Traefik License:** MIT - All dependencies are compatible.

## Version Pinning Strategy

Traefik uses:
- **Exact versions** in `go.mod` for direct dependencies
- **`go.sum`** for cryptographic verification
- **Semantic versioning** where available
- **Commit hashes** for untagged dependencies

## Security Considerations

### Positive
- TLS libraries from `golang.org/x/crypto`
- SPIFFE for zero-trust identity
- ACME for automated certificates

### Monitor
- Cloud SDK versions for CVEs
- gRPC for security advisories
- OpenTelemetry exporters

## Recommendations

1. **Consolidate Logging**: Standardize on zerolog only
2. **Update InfluxDB**: Migrate fully to v2 client
3. **Pin Nomad**: Use tagged release when available
4. **Monitor Gorilla**: `gorilla/mux` is archived; consider alternatives for new features
5. **Regular Audits**: Run `go mod audit` and check CVE databases

---

*See [metrics-summary.md](metrics-summary.md) for code quality metrics.*
