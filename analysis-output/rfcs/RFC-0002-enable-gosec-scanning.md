# RFC-0002: Enable Security Scanning with gosec

**Status:** Draft
**Author:** Codebase Analysis
**Created:** 2025-11-19
**Effort:** 3 days
**Category:** Quick Win

## Summary

Enable the `gosec` security scanner in CI with carefully tuned exclusions to catch real vulnerabilities while minimizing false positives.

## Motivation

Traefik is a security-critical component—it terminates TLS, handles authentication, and routes all traffic. Currently, `gosec` is disabled in `.golangci.yml`:

```yaml
linters:
  disable:
    - gosec  # Currently disabled
```

This means security issues like:
- Hardcoded credentials
- Weak crypto usage
- SQL injection (if applicable)
- Command injection
- Path traversal

...are not automatically detected during development.

### Problems Addressed

1. Security vulnerabilities may reach production
2. No automated security feedback for contributors
3. Manual security reviews are inconsistent
4. Missing visibility into security debt

## Detailed Design

### 1. Enable gosec with Exclusions

Update `.golangci.yml`:

```yaml
linters:
  enable:
    - gosec

linters-settings:
  gosec:
    excludes:
      # Exclude known false positives
      - G101  # Hardcoded credentials (false positives on test data)
      - G104  # Audit errors not checked (too noisy)
      - G304  # File path provided as taint input (intentional in providers)

    exclude-generated: true

    config:
      # Configure specific rules
      G301: "0750"  # Directory permissions
      G302: "0600"  # File permissions
```

### 2. Severity-Based Enforcement

Configure to fail only on high-severity issues:

```yaml
linters-settings:
  gosec:
    severity: medium  # Report medium and high
    confidence: medium  # Filter low-confidence findings
```

### 3. File-Specific Exclusions

Some files legitimately need exceptions:

```yaml
issues:
  exclude-rules:
    # Test files can have hardcoded test credentials
    - path: _test\.go
      linters:
        - gosec
      text: "G101"

    # Integration tests need file operations
    - path: integration/
      linters:
        - gosec
      text: "G304"
```

### 4. CI Integration

Add security scanning as a separate job:

```yaml
# .github/workflows/security.yaml
name: Security Scan

on: [push, pull_request]

jobs:
  gosec:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Run gosec
        uses: securego/gosec@master
        with:
          args: '-exclude-generated -severity medium ./...'

      - name: Upload SARIF
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: results.sarif
```

This enables GitHub Security tab integration.

### 5. Expected Findings to Address

Based on analysis, these patterns need attention:

| Pattern | Rule | Action |
|---------|------|--------|
| Weak TLS versions | G402 | Verify minimum TLS 1.2 |
| Hardcoded IPs in tests | G101 | Exclude in tests |
| File permissions | G302 | Review ACME storage |
| Subprocess calls | G204 | Review script execution |

## Example Usage

### Before (current)

Security issues go unnoticed until manual review or production incident.

### After

```bash
$ make lint
...
pkg/provider/file/file.go:123:15: G304: Potential file inclusion via variable (gosec)
pkg/tls/certificate.go:45:8: G402: TLS MinVersion too low (gosec)

Error: gosec found 2 issues
```

### SARIF in GitHub

![GitHub Security Tab](Security findings appear in the Security tab with severity, location, and remediation guidance.)

## Implementation Plan

### Day 1: Analysis
1. Run gosec locally on full codebase
2. Categorize findings (true positive, false positive)
3. Document necessary exclusions

### Day 2: Configuration
1. Update `.golangci.yml` with tuned rules
2. Create `.github/workflows/security.yaml`
3. Add inline `//nolint:gosec` where appropriate with justification

### Day 3: Integration
1. Test on sample PR
2. Fix any high-severity findings
3. Document in SECURITY.md
4. Create issue templates for security reports

## Backwards Compatibility

No breaking changes. Adds additional CI checks.

### Migration

1. Existing code with findings gets baseline exceptions
2. New code must pass gosec
3. Tech debt issues created for baseline findings

## Alternatives Considered

### 1. CodeQL
More comprehensive but heavier CI infrastructure.

### 2. Semgrep
Good pattern matching but less Go-specific.

### 3. trivy
Better for container scanning, less for source code.

**Decision:** gosec is the standard for Go security scanning, integrates with golangci-lint, and has good GitHub SARIF support.

## Measurable Success Criteria

| Metric | Current | Target | Timeline |
|--------|---------|--------|----------|
| Automated security scanning | None | Every PR | Week 1 |
| High-severity issues | Unknown | 0 | Week 1 |
| Medium-severity issues | Unknown | <10 | Week 2 |
| Security tab integration | No | Yes | Week 1 |

## Open Questions

1. **Baseline tolerance:** How many existing issues are acceptable?
   - Recommendation: Create issues for all, fix critical immediately

2. **Block PRs?** Should security findings block merge?
   - Recommendation: Yes for high severity, warning for medium

3. **Dependency scanning?** Include `nancy` or `govulncheck`?
   - Recommendation: Add in separate RFC

## Stakeholder Approvals

- [ ] Security team
- [ ] Core maintainers
- [ ] CI/CD owner

## Rollback Strategy

1. Disable gosec in `.golangci.yml`
2. Remove security workflow
3. No functional impact

---

*This RFC establishes automated security scanning as a development practice, reducing the risk of shipping vulnerable code.*
