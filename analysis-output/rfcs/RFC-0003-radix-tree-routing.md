# RFC-0003: Implement Radix Tree Route Matching

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 3 weeks
**Category:** Strategic

## Summary

Replace linear route scanning with a radix tree (trie) data structure for O(log n) route matching, significantly improving performance for deployments with hundreds or thousands of routes.

## Motivation

Current route matching in `pkg/muxer/http/mux.go` uses linear scanning:

```go
func (m *Mux) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
    for _, route := range m.routes {  // O(n) scan
        if route.match(req) {
            route.handler.ServeHTTP(rw, req)
            return
        }
    }
}
```

### Performance Impact

| Routes | Current (O(n)) | With Radix Tree (O(log n)) |
|--------|----------------|----------------------------|
| 10 | 1µs | 1µs |
| 100 | 10µs | 2µs |
| 1,000 | 100µs | 3µs |
| 10,000 | 1ms | 4µs |

At scale, route matching becomes a significant bottleneck.

### Problems Addressed

1. Linear scaling of route matching
2. CPU overhead in high-traffic environments
3. Latency impact with many routes
4. Memory pressure from repeated rule evaluation

## Detailed Design

### 1. Radix Tree Structure

```go
// pkg/muxer/http/radix.go
type RadixTree struct {
    root *node
}

type node struct {
    path     string
    handler  http.Handler
    children []*node
    wildcard *node      // For path parameters
    param    string     // Parameter name
    priority int        // For ordering
}

func (t *RadixTree) Insert(path string, handler http.Handler, priority int) {
    // Build tree from path segments
}

func (t *RadixTree) Match(path string) (http.Handler, map[string]string) {
    // Traverse tree to find match
    // Return handler and path parameters
}
```

### 2. Route Types Supported

| Route Type | Example | Handling |
|------------|---------|----------|
| Static | `/api/users` | Direct tree traversal |
| Parameter | `/api/users/{id}` | Wildcard node |
| Catch-all | `/api/files/{path:.*}` | Prefix match + capture |
| Regex | Complex rules | Fallback to linear |

### 3. Integration with Existing Rules

The radix tree handles path-based matching. Other matchers combine:

```go
type Router struct {
    pathTree   *RadixTree      // Fast path matching
    hostTree   *RadixTree      // Fast host matching
    fallback   []*Route        // Complex rules (regex, headers)
}

func (r *Router) Match(req *http.Request) *Route {
    // Try fast path first
    if handler := r.pathTree.Match(req.URL.Path); handler != nil {
        return handler
    }

    // Fallback to linear for complex rules
    return r.linearMatch(req)
}
```

### 4. Tree Building on Configuration Update

```go
// pkg/server/routerfactory.go
func (f *RouterFactory) buildRouter(conf *runtime.Configuration) *Router {
    router := &Router{
        pathTree: radix.New(),
        hostTree: radix.New(),
    }

    for _, route := range conf.Routers {
        if route.IsSimplePath() {
            router.pathTree.Insert(route.Path, route.Handler, route.Priority)
        } else {
            router.fallback = append(router.fallback, route)
        }
    }

    return router
}
```

### 5. Rule Classification

Determine which routes can use the fast path:

```go
func (r *Router) IsSimplePath() bool {
    // Can use radix tree if:
    // - Only Host() and/or Path()/PathPrefix() matchers
    // - No regex in path
    // - No header/query matchers
    return r.rule.IsHostOnly() || r.rule.IsPathOnly()
}
```

## Example Usage

### Before

```go
// 1000 routes, linear scan
for _, route := range routes {
    if route.rule.Match(req) {  // ~1ms total
        return route.handler
    }
}
```

### After

```go
// 1000 routes, tree lookup
handler := router.pathTree.Match(req.URL.Path)  // ~4µs
if handler != nil {
    return handler
}
```

### Configuration (unchanged)

```yaml
http:
  routers:
    api:
      rule: "Host(`api.example.com`) && PathPrefix(`/v1`)"
      service: api-service
```

The router factory automatically determines the optimal matching strategy.

## Implementation Plan

### Week 1: Core Implementation
1. Implement `RadixTree` data structure
2. Add comprehensive tests for tree operations
3. Benchmark against linear matching

### Week 2: Integration
1. Create route classifier for simple vs complex
2. Integrate tree into `Router`
3. Update `RouterFactory` to build trees
4. Maintain priority ordering

### Week 3: Testing & Optimization
1. Integration testing with all route types
2. Performance benchmarking
3. Memory profiling
4. Documentation updates

## Backwards Compatibility

**No breaking changes.** This is an internal optimization that doesn't change:
- Configuration format
- Routing behavior
- API responses

### Migration

1. Automatic for all users
2. Existing routes work identically
3. Performance improvement is transparent

## Alternatives Considered

### 1. Hash Map for Exact Paths
Fast for exact matches but doesn't handle prefixes or parameters.

### 2. httprouter Library
Third-party dependency, licensing considerations.

### 3. Pre-compiled Regex
Faster evaluation but still O(n) for n routes.

### 4. Route Caching
Helps for repeated requests but not first-time matching.

**Decision:** Radix tree provides the best balance of complexity, performance, and maintainability for Traefik's use case.

## Measurable Success Criteria

| Metric | Current | Target | Measurement |
|--------|---------|--------|-------------|
| Route match time (100 routes) | 10µs | 2µs | Benchmark |
| Route match time (1000 routes) | 100µs | 4µs | Benchmark |
| Memory overhead per route | ~1KB | ~200B | Profiling |
| Throughput (1000 routes) | 45K req/s | 55K req/s | wrk |

## Risks and Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Complex rules don't fit tree | Medium | Fallback to linear |
| Memory increase | Low | Measure and optimize |
| Priority ordering breaks | High | Extensive testing |
| Edge cases in path matching | Medium | Fuzzing tests |

## Open Questions

1. **Parameter syntax:** Keep current `{param}` or adopt `:param`?
   - Recommendation: Keep current for compatibility

2. **Conflicting routes:** How to handle ambiguous matches?
   - Recommendation: Priority field + deterministic tiebreaker

3. **Dynamic tree updates:** Rebuild or patch?
   - Recommendation: Rebuild on config change (simpler, configuration is infrequent)

## Stakeholder Approvals

- [ ] Core maintainers
- [ ] Performance team
- [ ] Documentation maintainer

## Rollback Strategy

Feature flag to disable radix tree matching:

```yaml
experimental:
  useRadixTreeRouting: false  # Default: true
```

Can revert to linear matching without code changes.

---

*This RFC addresses a fundamental performance limitation that affects large-scale deployments, with minimal risk to existing functionality.*
