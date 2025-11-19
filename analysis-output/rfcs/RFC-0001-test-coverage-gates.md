# RFC-0001: Add Test Coverage Gates to CI

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 2 days
**Category:** Quick Win

## Summary

Add test coverage measurement and enforcement to CI/CD pipelines, ensuring new code meets minimum coverage thresholds and preventing coverage regression.

## Motivation

Currently, Traefik generates coverage profiles (`cover.out`) but doesn't:
- Report coverage percentages in CI
- Block PRs that decrease coverage
- Set minimum coverage thresholds
- Track coverage trends over time

With a 1.37:1 test-to-code ratio, Traefik clearly values testing. Adding gates formalizes this commitment and prevents regression.

### Problems Addressed

1. No visibility into current coverage percentage
2. PRs can decrease coverage without warning
3. New packages can be added without tests
4. No historical coverage trends

## Detailed Design

### 1. Coverage Measurement

Modify `test-unit.yaml` to capture and process coverage:

```yaml
# .github/workflows/test-unit.yaml
jobs:
  test:
    steps:
      - name: Run tests with coverage
        run: |
          go test -cover -coverprofile=coverage.out -covermode=atomic ./pkg/... ./cmd/...
          go tool cover -func=coverage.out -o=coverage.txt

      - name: Check coverage threshold
        run: |
          COVERAGE=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')
          echo "Total coverage: ${COVERAGE}%"
          if (( $(echo "$COVERAGE < 70" | bc -l) )); then
            echo "Coverage ${COVERAGE}% is below threshold 70%"
            exit 1
          fi

      - name: Upload coverage to Codecov
        uses: codecov/codecov-action@v4
        with:
          files: coverage.out
          fail_ci_if_error: true
```

### 2. Codecov Configuration

Create `.codecov.yml`:

```yaml
coverage:
  precision: 2
  round: down
  range: "70...100"

  status:
    project:
      default:
        target: auto
        threshold: 1%  # Allow 1% decrease

    patch:
      default:
        target: 80%  # New code must have 80% coverage

comment:
  layout: "reach,diff,flags,files"
  behavior: default
  require_changes: true
```

### 3. Package-Level Thresholds

Different packages may need different thresholds:

```yaml
# .codecov.yml
flags:
  core:
    paths:
      - pkg/server/
      - pkg/config/
    target: 80%

  providers:
    paths:
      - pkg/provider/
    target: 70%

  middlewares:
    paths:
      - pkg/middlewares/
    target: 85%
```

### 4. PR Comments

Codecov will automatically comment on PRs:

```
## Coverage Report

| Totals | Coverage |
|--------|----------|
| Overall | 73.4% |
| Changed | 89.2% |

### New Files (require 80%)
✅ pkg/middlewares/newmw/newmw.go - 92%
❌ pkg/provider/newprov/provider.go - 65%
```

## Example Usage

### Before (current)

```bash
$ make test-unit
# Tests pass, no coverage info displayed
```

### After

```bash
$ make test-unit
=== Coverage Report ===
Total: 73.4%
pkg/server: 81.2%
pkg/middlewares: 87.5%
pkg/provider: 68.9%

✅ Coverage meets threshold (70%)
```

## Implementation Plan

### Day 1
1. Add coverage measurement to `test-unit.yaml`
2. Create `.codecov.yml` configuration
3. Sign up for Codecov and add repository

### Day 2
1. Set initial thresholds based on current coverage
2. Add coverage badge to README
3. Test with sample PR
4. Document coverage requirements in CONTRIBUTING.md

## Backwards Compatibility

No breaking changes. This adds checks without modifying existing behavior.

### Migration

1. Existing PRs continue to work
2. New requirement communicated via CONTRIBUTING.md
3. Grace period of 2 weeks before enforcing on all PRs

## Alternatives Considered

### 1. Coveralls
Similar to Codecov but less GitHub integration.

### 2. Custom Go Coverage Script
More control but requires maintenance.

### 3. SonarQube
More comprehensive but heavier infrastructure.

**Decision:** Codecov is the standard for open-source Go projects with excellent GitHub integration.

## Measurable Success Criteria

| Metric | Current | Target | Timeline |
|--------|---------|--------|----------|
| Coverage visibility | None | Per-PR reports | Week 1 |
| New code coverage | Unknown | >80% | Week 2 |
| Coverage regressions blocked | 0 | 100% | Week 2 |

## Open Questions

1. **Initial threshold:** Should we start at current coverage or aspirational (70%)?
   - Recommendation: Start at current minus 2%, increase over time

2. **Exclude generated code?**
   - Recommendation: Yes, exclude `**/generated/**`

3. **Integration test coverage?**
   - Recommendation: Track separately, don't enforce gates yet

## Stakeholder Approvals

- [ ] Core maintainers
- [ ] CI/CD owner
- [ ] Documentation maintainer

## Rollback Strategy

1. Remove Codecov GitHub app
2. Revert workflow changes
3. Remove `.codecov.yml`

No impact on existing functionality.

---

*This RFC addresses a gap in the current development workflow and establishes a foundation for quality enforcement.*
