# RFC-0004: Consolidate Logging on Zerolog

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 1 week
**Category:** Strategic

## Summary

Remove the `sirupsen/logrus` dependency and standardize all logging on `rs/zerolog`, reducing code complexity and dependency footprint.

## Motivation

Traefik currently has two logging libraries:

```go
// go.mod
require (
    github.com/rs/zerolog v1.33.0        // Primary
    github.com/sirupsen/logrus v1.9.3    // Legacy
)
```

This causes:
1. **Confusion** - Which logger to use?
2. **Inconsistency** - Different log formats
3. **Maintenance burden** - Two logging patterns
4. **Dependency bloat** - Extra ~5MB in binary

### Current State

- Primary logging uses zerolog
- Some legacy code and dependencies use logrus
- OpenTelemetry bridge exists for logrus

### Problems Addressed

1. Multiple logging patterns in codebase
2. Unnecessary dependency
3. Potential format inconsistencies
4. Increased maintenance burden

## Detailed Design

### 1. Audit Logrus Usage

Find all logrus imports:

```bash
grep -r "sirupsen/logrus" --include="*.go" | wc -l
```

Expected locations:
- Legacy code paths
- Third-party library integration
- OpenTelemetry logrus bridge

### 2. Migration Pattern

Replace logrus calls with zerolog:

```go
// Before (logrus)
import log "github.com/sirupsen/logrus"

log.WithFields(log.Fields{
    "router": name,
    "service": serviceName,
}).Info("Building router")

// After (zerolog)
import "github.com/rs/zerolog/log"

log.Info().
    Str("router", name).
    Str("service", serviceName).
    Msg("Building router")
```

### 3. Field Type Mapping

| Logrus | Zerolog |
|--------|---------|
| `WithField("key", value)` | `.Str("key", value)` |
| `WithFields(log.Fields{...})` | Chain of `.Str()`, `.Int()`, etc. |
| `WithError(err)` | `.Err(err)` |
| `log.Info(msg)` | `log.Info().Msg(msg)` |
| `log.Infof(format, args)` | `log.Info().Msgf(format, args)` |

### 4. Error Level Mapping

| Logrus | Zerolog |
|--------|---------|
| `log.Trace` | `log.Trace()` |
| `log.Debug` | `log.Debug()` |
| `log.Info` | `log.Info()` |
| `log.Warn` | `log.Warn()` |
| `log.Error` | `log.Error()` |
| `log.Fatal` | `log.Fatal()` |
| `log.Panic` | `log.Panic()` |

### 5. OpenTelemetry Integration

Update OTel bridge:

```go
// Before
import "go.opentelemetry.io/contrib/bridges/otellogrus"

// After
import "go.opentelemetry.io/contrib/bridges/otelzerolog"

// Configure zerolog with OTel
logger := zerolog.New(otelzerolog.New(provider))
```

### 6. Third-Party Library Handling

Some dependencies may use logrus. Options:
1. Fork and update (if Traefik-maintained)
2. Use adapter that forwards to zerolog
3. Accept dual logging for external libraries

```go
// Adapter for external libraries that require logrus
type zerologAdapter struct {
    logger zerolog.Logger
}

func (a *zerologAdapter) Info(args ...interface{}) {
    a.logger.Info().Msg(fmt.Sprint(args...))
}
```

## Implementation Plan

### Day 1-2: Audit
1. Identify all logrus imports and usages
2. Categorize by migration complexity
3. Document third-party dependencies using logrus

### Day 3-4: Migration
1. Update internal code to use zerolog
2. Create adapters where needed
3. Update tests

### Day 5: Cleanup
1. Remove logrus from go.mod
2. Update documentation
3. Run full test suite
4. Verify log output format consistency

## Example Changes

### Router Factory

```go
// pkg/server/routerfactory.go

// Before
import log "github.com/sirupsen/logrus"

func (f *RouterFactory) buildRouter(config *dynamic.Router) {
    log.WithFields(log.Fields{
        "router": name,
        "rule": config.Rule,
    }).Debug("Building router")
}

// After
import "github.com/rs/zerolog/log"

func (f *RouterFactory) buildRouter(config *dynamic.Router) {
    log.Debug().
        Str("router", name).
        Str("rule", config.Rule).
        Msg("Building router")
}
```

### Error Logging

```go
// Before
log.WithError(err).Error("Failed to build router")

// After
log.Error().Err(err).Msg("Failed to build router")
```

## Backwards Compatibility

**No breaking changes for users.** Log output format may change slightly but semantic content remains the same.

### Log Format Comparison

Logrus (default):
```
time="2025-01-15T10:30:00Z" level=info msg="Building router" router=api service=backend
```

Zerolog (JSON):
```json
{"level":"info","router":"api","service":"backend","time":"2025-01-15T10:30:00Z","message":"Building router"}
```

Both support JSON output, so format can be consistent.

## Alternatives Considered

### 1. Keep Both Libraries
Existing state, but maintenance burden continues.

### 2. Standardize on Logrus
Logrus is in maintenance mode; zerolog is actively developed and faster.

### 3. Use log/slog (Go 1.21+)
Standard library, but Traefik already invested in zerolog.

**Decision:** Zerolog is already the primary logger, is faster, and is actively maintained.

## Measurable Success Criteria

| Metric | Current | Target | Timeline |
|--------|---------|--------|----------|
| Logging libraries | 2 | 1 | Week 1 |
| Binary size | ~100MB | -5MB | Week 1 |
| Log format consistency | Mixed | 100% | Week 1 |

## Risks and Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Missing log statements | Medium | Code review + grep audit |
| Format changes | Low | Document changes |
| Third-party conflicts | Low | Adapters |

## Open Questions

1. **Log format:** Should JSON be the default?
   - Recommendation: Yes, with human-readable option

2. **Performance logging:** Any special considerations?
   - Recommendation: Use zerolog's sampling for high-volume logs

## Stakeholder Approvals

- [ ] Core maintainers
- [ ] DevOps (log parsing impact)

## Rollback Strategy

If issues discovered:
1. Re-add logrus to go.mod
2. Revert logging calls
3. No user-facing impact

---

*This RFC reduces complexity and aligns the codebase on a single, performant logging solution.*
