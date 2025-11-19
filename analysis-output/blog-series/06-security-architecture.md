# Part 6: Security Architecture

> **Based on commit:** [`2ad42cd`](https://github.com/traefik/traefik/tree/2ad42cd0ec2ebcc159f20544e45768d2e017b33b)
> **Reading time:** 14 minutes

## What You'll Learn

- TLS termination and certificate management
- Authentication middleware implementations
- ACME/Let's Encrypt integration
- Security patterns and best practices

## Introduction

A reverse proxy is a security boundary. It terminates TLS, validates requests, and protects backend services. This post examines how Traefik implements security features and how to configure them correctly.

## TLS Management

### Certificate Configuration

Traefik supports multiple TLS certificate sources:

```yaml
# Static configuration
tls:
  certificates:
    - certFile: /certs/example.com.crt
      keyFile: /certs/example.com.key
    - certFile: /certs/wildcard.example.com.crt
      keyFile: /certs/wildcard.example.com.key

  options:
    default:
      minVersion: VersionTLS12
      cipherSuites:
        - TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384
        - TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384
```

### TLS Manager

The TLS manager orchestrates certificates:

```go
// pkg/tls/tlsmanager.go
type Manager struct {
    certificates map[string]*tls.Certificate
    options      map[string]*Options
    stores       map[string]*Store
}

func (m *Manager) Get(name string) (*tls.Config, error) {
    options := m.options[name]

    config := &tls.Config{
        MinVersion:   options.MinVersion,
        CipherSuites: options.CipherSuites,
        GetCertificate: func(info *tls.ClientHelloInfo) (*tls.Certificate, error) {
            return m.getCertificate(info.ServerName)
        },
    }

    return config, nil
}
```

### SNI-Based Certificate Selection

Traefik selects certificates based on SNI:

```go
// pkg/tls/certificate_store.go
func (s *Store) GetBestCertificate(serverName string) *tls.Certificate {
    // Exact match
    if cert, ok := s.certificates[serverName]; ok {
        return cert
    }

    // Wildcard match
    if cert := s.getWildcard(serverName); cert != nil {
        return cert
    }

    // Default certificate
    return s.defaultCertificate
}
```

**Code reference:** [`pkg/tls/tlsmanager.go:67`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/tls/tlsmanager.go#L67)

## ACME Integration (Let's Encrypt)

### Automatic Certificate Management

Traefik can automatically obtain and renew certificates:

```yaml
# Static configuration
certificatesResolvers:
  letsencrypt:
    acme:
      email: admin@example.com
      storage: /data/acme.json
      httpChallenge:
        entryPoint: web  # Challenge on port 80
```

### ACME Provider Implementation

```go
// pkg/provider/acme/provider.go
type Provider struct {
    Configuration *Configuration
    account       *Account
    client        *lego.Client
    store         Store
}

func (p *Provider) Provide(configurationChan chan<- dynamic.Message) error {
    // Watch for certificate requests
    for domain := range p.requestChan {
        cert, err := p.obtainCertificate(domain)
        if err != nil {
            log.Error().Err(err).Str("domain", domain).Msg("Failed to obtain certificate")
            continue
        }

        // Send new certificate to configuration
        p.store.SaveCertificate(domain, cert)
        configurationChan <- p.buildMessage()
    }
}
```

### Challenge Types

| Challenge | Use Case | Configuration |
|-----------|----------|---------------|
| HTTP-01 | Standard websites | `httpChallenge.entryPoint` |
| TLS-ALPN-01 | Port 443 only | `tlsChallenge: {}` |
| DNS-01 | Wildcards, internal | `dnsChallenge.provider` |

### DNS Challenge Example

```yaml
certificatesResolvers:
  letsencrypt:
    acme:
      email: admin@example.com
      storage: /data/acme.json
      dnsChallenge:
        provider: cloudflare
        resolvers:
          - "1.1.1.1:53"
          - "8.8.8.8:53"
```

**Code reference:** [`pkg/provider/acme/provider.go:134`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/acme/provider.go#L134)

## Authentication Middlewares

### Basic Authentication

```go
// pkg/middlewares/auth/basic_auth.go
type basicAuth struct {
    next    http.Handler
    users   map[string]string
    realm   string
}

func (b *basicAuth) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    user, password, ok := req.BasicAuth()
    if !ok {
        b.requireAuth(rw)
        return
    }

    // Verify password (bcrypt or htpasswd format)
    storedHash, exists := b.users[user]
    if !exists || !checkPassword(password, storedHash) {
        b.requireAuth(rw)
        return
    }

    // Set user in header for downstream
    req.Header.Set("X-Forwarded-User", user)
    b.next.ServeHTTP(rw, req)
}
```

Usage:

```yaml
http:
  middlewares:
    auth:
      basicAuth:
        users:
          - "admin:$apr1$..."  # htpasswd format
        removeHeader: true     # Don't forward Authorization
```

### Digest Authentication

More secure than basic auth over HTTP:

```go
// pkg/middlewares/auth/digest_auth.go
type digestAuth struct {
    next   http.Handler
    users  map[string]string
    realm  string
    opaque string
}
```

### Forward Authentication

Delegate to external auth service:

```go
// pkg/middlewares/auth/forward.go
type forwardAuth struct {
    next    http.Handler
    address string
    client  *http.Client
}

func (f *forwardAuth) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Create auth request
    authReq, _ := http.NewRequest(http.MethodGet, f.address, nil)

    // Copy relevant headers
    copyHeaders(authReq.Header, req.Header)

    // Call auth service
    authResp, err := f.client.Do(authReq)
    if err != nil || authResp.StatusCode >= 400 {
        // Auth failed - return error
        copyResponse(rw, authResp)
        return
    }

    // Copy auth response headers to request
    for _, header := range f.authResponseHeaders {
        if value := authResp.Header.Get(header); value != "" {
            req.Header.Set(header, value)
        }
    }

    f.next.ServeHTTP(rw, req)
}
```

**Code reference:** [`pkg/middlewares/auth/forward.go:89`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/auth/forward.go#L89)

## IP Filtering

### IP Allow List

```go
// pkg/middlewares/ipallowlist/ip_allowlist.go
type ipAllowList struct {
    next    http.Handler
    checker *ip.Checker
}

func (a *ipAllowList) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    clientIP := a.getClientIP(req)

    if !a.checker.IsAllowed(clientIP) {
        http.Error(rw, "Forbidden", http.StatusForbidden)
        return
    }

    a.next.ServeHTTP(rw, req)
}
```

Usage:

```yaml
http:
  middlewares:
    internal-only:
      ipAllowList:
        sourceRange:
          - "10.0.0.0/8"
          - "172.16.0.0/12"
          - "192.168.0.0/16"
        ipStrategy:
          depth: 1  # Use first X-Forwarded-For
```

### IP Strategy

Determine real client IP behind proxies:

```go
// pkg/ip/strategy.go
type Strategy struct {
    Depth         int
    ExcludedIPs   []net.IP
}

func (s *Strategy) GetIP(req *http.Request) string {
    xff := req.Header.Get("X-Forwarded-For")
    if xff == "" {
        return req.RemoteAddr
    }

    ips := strings.Split(xff, ",")

    // Count from right, excluding known proxies
    return ips[len(ips)-s.Depth]
}
```

## Client Certificate Authentication (mTLS)

### Configuration

```yaml
tls:
  options:
    mtls:
      clientAuth:
        caFiles:
          - /certs/ca.crt
        clientAuthType: RequireAndVerifyClientCert

http:
  routers:
    secure-router:
      tls:
        options: mtls
```

### Pass Client Cert Middleware

Forward certificate info to backends:

```go
// pkg/middlewares/passtlsclientcert/pass_tls_client_cert.go
func (p *passTLSClientCert) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    if req.TLS != nil && len(req.TLS.PeerCertificates) > 0 {
        cert := req.TLS.PeerCertificates[0]

        // Add certificate info as headers
        if p.info.Subject {
            req.Header.Set("X-Forwarded-Tls-Client-Cert-Info",
                fmt.Sprintf("Subject=\"%s\"", cert.Subject.String()))
        }
    }

    p.next.ServeHTTP(rw, req)
}
```

## Rate Limiting

Protect against abuse:

```go
// pkg/middlewares/ratelimiter/rate_limiter.go
type rateLimiter struct {
    next    http.Handler
    limiter *rate.Limiter
    average float64
    burst   int64
}

func (r *rateLimiter) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Get limiter for this source
    source := r.sourceMatcher.Extract(req)
    limiter := r.getLimiter(source)

    if !limiter.Allow() {
        rw.Header().Set("Retry-After", r.retryAfter())
        http.Error(rw, "Too Many Requests", http.StatusTooManyRequests)
        return
    }

    r.next.ServeHTTP(rw, req)
}
```

Usage:

```yaml
http:
  middlewares:
    rate-limit:
      rateLimit:
        average: 100
        burst: 200
        period: 1s
        sourceCriterion:
          ipStrategy:
            depth: 1
```

## Security Headers

Add security headers automatically:

```yaml
http:
  middlewares:
    security-headers:
      headers:
        frameDeny: true
        contentTypeNosniff: true
        browserXssFilter: true
        stsSeconds: 31536000
        stsIncludeSubdomains: true
        stsPreload: true
        contentSecurityPolicy: "default-src 'self'"
```

Implementation:

```go
// pkg/middlewares/headers/secure.go
func (s *secure) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    // Set security headers
    if s.config.FrameDeny {
        rw.Header().Set("X-Frame-Options", "DENY")
    }
    if s.config.ContentTypeNosniff {
        rw.Header().Set("X-Content-Type-Options", "nosniff")
    }
    if s.config.STSSeconds > 0 {
        value := fmt.Sprintf("max-age=%d", s.config.STSSeconds)
        if s.config.STSIncludeSubdomains {
            value += "; includeSubDomains"
        }
        rw.Header().Set("Strict-Transport-Security", value)
    }

    s.next.ServeHTTP(rw, req)
}
```

## SPIFFE Integration

Zero-trust identity with SPIFFE/SPIRE:

```yaml
# Static configuration
tls:
  spiffe:
    workloadAPIAddr: unix:///run/spire/sockets/agent.sock
    trustDomain: example.org
```

Traefik obtains workload identities automatically:

```go
// Integration with go-spiffe
client, err := workloadapi.New(ctx,
    workloadapi.WithAddr(config.WorkloadAPIAddr))

x509Source, err := workloadapi.NewX509Source(ctx, client)
```

## Security Best Practices

### 1. TLS Configuration

```yaml
tls:
  options:
    modern:
      minVersion: VersionTLS13
    intermediate:
      minVersion: VersionTLS12
      cipherSuites:
        - TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384
        - TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384
        - TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305
        - TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305
```

### 2. Secure the Dashboard

```yaml
api:
  dashboard: true
  # Never use insecure: true in production

http:
  routers:
    dashboard:
      rule: "Host(`traefik.internal`)"
      service: api@internal
      middlewares:
        - auth
        - internal-only
      tls: {}
```

### 3. Disable Unnecessary Entry Points

```yaml
entryPoints:
  web:
    address: ":80"
    http:
      redirections:
        entryPoint:
          to: websecure
          scheme: https
          permanent: true

  websecure:
    address: ":443"
```

### 4. Use Forward Auth for Complex Auth

```yaml
http:
  middlewares:
    oauth:
      forwardAuth:
        address: "http://oauth-proxy:4180/oauth2/auth"
        trustForwardHeader: true
        authResponseHeaders:
          - X-Auth-Request-User
          - X-Auth-Request-Email
```

### 5. Configure Trusted Proxies

```yaml
entryPoints:
  websecure:
    address: ":443"
    forwardedHeaders:
      trustedIPs:
        - "10.0.0.0/8"
        - "172.16.0.0/12"
```

### 6. Enable Access Logs

```yaml
accessLog:
  filePath: "/var/log/traefik/access.log"
  format: json
  fields:
    headers:
      names:
        Authorization: drop
        Cookie: drop
```

## Common Security Pitfalls

### Pitfall 1: Exposing Internal Services

**Wrong:**
```yaml
http:
  routers:
    internal:
      rule: "PathPrefix(`/internal`)"
      service: internal-service
```

**Right:**
```yaml
http:
  routers:
    internal:
      rule: "Host(`internal.example.com`)"
      middlewares:
        - internal-only
      service: internal-service

  middlewares:
    internal-only:
      ipAllowList:
        sourceRange:
          - "10.0.0.0/8"
```

### Pitfall 2: Insecure Development Config in Production

**Wrong:**
```yaml
api:
  insecure: true  # Never in production!
```

### Pitfall 3: Missing Rate Limits

Always add rate limiting for public endpoints.

### Pitfall 4: Not Redirecting HTTP to HTTPS

**Right:**
```yaml
entryPoints:
  web:
    address: ":80"
    http:
      redirections:
        entryPoint:
          to: websecure
          scheme: https
```

## Key Takeaways

1. **Use TLS 1.2+** minimum with modern cipher suites

2. **ACME automates certificates** - No excuses for expired certs

3. **Forward auth** is powerful for complex authentication

4. **IP filtering** adds defense in depth

5. **Rate limiting** protects against abuse

6. **Security headers** prevent common attacks

7. **Access logs** are essential for security monitoring

## Next Steps

- **Audit:** Review your Traefik configuration against these practices
- **Enable:** Add missing security middlewares
- **Monitor:** Set up alerting on access log patterns

## Code Files to Explore

| Feature | File |
|---------|------|
| TLS Manager | [`pkg/tls/tlsmanager.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/tls/tlsmanager.go) |
| ACME Provider | [`pkg/provider/acme/provider.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/provider/acme/provider.go) |
| Basic Auth | [`pkg/middlewares/auth/basic_auth.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/auth/basic_auth.go) |
| Forward Auth | [`pkg/middlewares/auth/forward.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/auth/forward.go) |
| IP Allow List | [`pkg/middlewares/ipallowlist/ip_allowlist.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/ipallowlist/ip_allowlist.go) |
| Rate Limiter | [`pkg/middlewares/ratelimiter/rate_limiter.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/ratelimiter/rate_limiter.go) |
| Security Headers | [`pkg/middlewares/headers/secure.go`](https://github.com/traefik/traefik/blob/2ad42cd0ec2ebcc159f20544e45768d2e017b33b/pkg/middlewares/headers/secure.go) |

---

*This concludes the Traefik Deep Dive series. Check out the [RFCs](../rfcs/) for improvement proposals and the [initial analysis](../initial-analysis/) for reference materials.*
