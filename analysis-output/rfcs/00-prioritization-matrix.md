# RFC Prioritization Matrix

> **Analysis based on commit:** `2ad42cd0ec2ebcc159f20544e45768d2e017b33b`

## Overview

This document prioritizes improvement proposals based on impact and effort. RFCs are categorized to help teams plan their roadmap.

## Prioritization Grid

```
                    IMPACT
              Low    Medium    High
         ┌─────────┬─────────┬─────────┐
    Low  │         │ RFC-0001│ RFC-0002│
         │         │ RFC-0004│         │
  E      ├─────────┼─────────┼─────────┤
  F      │         │         │ RFC-0003│
  F  Med │         │         │ RFC-0006│
  O      │         │         │         │
  R      ├─────────┼─────────┼─────────┤
  T      │         │         │ RFC-0005│
   High  │         │         │         │
         └─────────┴─────────┴─────────┘
```

## Quick Wins (< 1 week effort)

| RFC | Title | Impact | Effort | Priority |
|-----|-------|--------|--------|----------|
| [RFC-0001](RFC-0001-test-coverage-gates.md) | Add Test Coverage Gates to CI | Medium | 2 days | P1 |
| [RFC-0002](RFC-0002-enable-gosec-scanning.md) | Enable Security Scanning with gosec | High | 3 days | P1 |

## Strategic (2-4 weeks effort)

| RFC | Title | Impact | Effort | Priority |
|-----|-------|--------|--------|----------|
| [RFC-0003](RFC-0003-radix-tree-routing.md) | Implement Radix Tree Route Matching | High | 3 weeks | P2 |
| [RFC-0004](RFC-0004-consolidate-logging.md) | Consolidate Logging on Zerolog | Medium | 1 week | P3 |
| [RFC-0006](RFC-0006-http2-connection-pooling.md) | HTTP/2 Connection Pooling to Backends | High | 2 weeks | P2 |

## Long-term (> 1 month effort)

| RFC | Title | Impact | Effort | Priority |
|-----|-------|--------|--------|----------|
| [RFC-0005](RFC-0005-zero-copy-proxying.md) | Zero-Copy Proxying with splice() | High | 6 weeks | P3 |

## Recommended Implementation Order

### Phase 1: Foundation (Weeks 1-2)
1. **RFC-0001** - Test coverage gates (immediate visibility)
2. **RFC-0002** - Security scanning (risk reduction)

### Phase 2: Performance (Weeks 3-6)
3. **RFC-0003** - Radix tree routing (performance for large deployments)
4. **RFC-0006** - HTTP/2 pooling (backend efficiency)

### Phase 3: Maintenance (Weeks 7-8)
5. **RFC-0004** - Logging consolidation (reduce complexity)

### Phase 4: Advanced Optimization (Weeks 9+)
6. **RFC-0005** - Zero-copy proxying (throughput improvement)

## Success Metrics

| RFC | Key Metric | Target |
|-----|------------|--------|
| RFC-0001 | Test coverage | >80% for new code |
| RFC-0002 | Security issues | 0 high severity |
| RFC-0003 | Route matching | O(log n) complexity |
| RFC-0004 | Dependencies | -1 logging library |
| RFC-0005 | Throughput | +20% for large responses |
| RFC-0006 | Backend latency | -30% with HTTP/2 |

## Dependencies

```
RFC-0001 ──┐
           ├── (independent)
RFC-0002 ──┘

RFC-0003 ────── (independent)

RFC-0004 ────── (independent)

RFC-0005 ──┐
           ├── (can run in parallel)
RFC-0006 ──┘
```

## Resource Requirements

| Phase | Engineers | Duration |
|-------|-----------|----------|
| Phase 1 | 1 | 1 week |
| Phase 2 | 2 | 4 weeks |
| Phase 3 | 1 | 2 weeks |
| Phase 4 | 2 | 6 weeks |

**Total: 3-4 engineers, ~13 weeks**

## Risk Assessment

| RFC | Technical Risk | Breaking Change Risk |
|-----|----------------|---------------------|
| RFC-0001 | Low | None |
| RFC-0002 | Low | None |
| RFC-0003 | Medium | Low |
| RFC-0004 | Low | None |
| RFC-0005 | High | None |
| RFC-0006 | Medium | None |

---

*See individual RFCs for detailed specifications.*
