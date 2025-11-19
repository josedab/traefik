# Contributing

Here are some guidelines that should help to start contributing to the project.

- [Submitting pull Requests](https://doc.traefik.io/traefik/contributing/submitting-pull-requests/)
- [Submitting issues](https://doc.traefik.io/traefik/contributing/submitting-issues/)
- [Submitting security issues](https://doc.traefik.io/traefik/contributing/submitting-security-issues/)
- [Advocating for Traefik](https://doc.traefik.io/traefik/contributing/advocating/)
- [Triage Process](https://github.com/traefik/contributors-guide/blob/master/issue_triage.md)

## Test Coverage Requirements

Traefik maintains code quality through test coverage gates. When submitting pull requests, please ensure:

### Coverage Thresholds

- **Overall project coverage**: Minimum 70%
- **New code (patch coverage)**: Minimum 80%
- **Coverage regression**: Maximum 1% decrease allowed

### Package-Specific Targets

Different packages have specific coverage targets:

- **Core packages** (`pkg/server/`, `pkg/config/`): 80%
- **Middlewares** (`pkg/middlewares/`): 85%
- **Providers** (`pkg/provider/`): 70%

### How It Works

1. CI automatically runs tests with coverage measurement
2. Coverage reports are uploaded to [Codecov](https://codecov.io/gh/traefik/traefik)
3. PRs receive automated coverage comments showing:
   - Overall coverage change
   - Coverage of changed files
   - Files that don't meet thresholds

### Running Coverage Locally

To check coverage locally before submitting a PR:

```bash
# Run tests with coverage
go test -cover -coverprofile=coverage.out -covermode=atomic ./pkg/... ./cmd/...

# View coverage report
go tool cover -func=coverage.out

# Generate HTML coverage report
go tool cover -html=coverage.out -o coverage.html
```

### Excluded Files

The following are excluded from coverage calculations:
- Generated code (`**/generated/**`)
- Mock files (`**/mocks/**`)
- Test files (`**/*_test.go`)

If you are willing to become a maintainer of the project, please take a look at the [maintainers guidelines](docs/content/contributing/maintainers-guidelines.md).
