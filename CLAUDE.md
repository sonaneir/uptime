# uptime

Self-hosted uptime monitoring for websites, APIs and ports, written in Go.
It runs checks on a schedule, opens incidents, sends alerts and serves a public status page.

## Stack

Go, chi, PostgreSQL (pgx, goose), slog, viper, testify, testcontainers, golangci-lint,
Docker Compose, GitHub Actions. Later versions add HTMX, Prometheus, Grafana, OpenTelemetry,
NATS JetStream, Helm and OpenTofu.

Check tool versions against the official documentation before adding or upgrading them.

## Structure

- `cmd/uptime` - entry point
- `internal/monitor` - core types; imports no other internal package
- `internal/config` - settings and the monitors file
- `internal/checker`, `internal/scheduler`, `internal/worker` - running checks
- `internal/incident`, `internal/notify` - incidents and alerts
- `internal/storage` - PostgreSQL access; all SQL lives here
- `internal/httpserver` - HTTP endpoints
- `internal/metrics` - metrics and profiles on a private port
- `internal/tracing` - traces of checks
- `internal/auth` - API tokens, the admin password, sessions, sign-in with GitHub
- `internal/testdb` - PostgreSQL for tests
- `api` - OpenAPI description, written before the handlers
- `deploy` - settings of the services around it, such as nginx
- `docs/adr` - architecture decisions

## Commands

- `go build ./...`
- `go test -race ./...`
- `golangci-lint run ./...`

## Workflow

- `main` is protected: every change goes through a pull request.
- One issue describes one small stage: what should work and how to verify it.
- Branches: `feat/42-scheduler`, `fix/57-timezone`, `chore/ci-cache` (type, issue number, topic).
- Commits and PR titles follow Conventional Commits, e.g. `feat(checker): add TCP check`.
- Keep pull requests under about 400 changed lines. Squash merge only when CI is green.
- Record significant architecture decisions in `docs/adr/`.

## Rules

- Code, comments, commits, issues, pull requests and docs are in English.
- Never commit secrets. Real values live in `.env` and GitHub Secrets; `.env.example` lists the keys.
- Every change in behaviour comes with a test. Tests must pass with `go test -race ./...`.
- Docker images must build for both `linux/amd64` and `linux/arm64`.
