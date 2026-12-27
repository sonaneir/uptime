# uptime

[![ci](https://github.com/sonaneir/uptime/actions/workflows/ci.yml/badge.svg)](https://github.com/sonaneir/uptime/actions/workflows/ci.yml)

Self-hosted uptime monitoring for websites, APIs and ports, written in Go.
It runs checks on a schedule, opens an incident when a target goes down and sends an alert to Telegram.

```text
🔴 DOWN: Website
Reason: got status 503, want 200
Since: 2026-12-27 12:00:05 UTC

🟢 UP: Website
Down for: 5m0s
From: 2026-12-27 12:00:05 UTC
To: 2026-12-27 12:05:05 UTC
Reason: got status 503, want 200
```

## Features

- **Four kinds of checks:** HTTP(S) status, TCP port, DNS record, TLS certificate expiry
- **No false alarms:** an incident opens after several failures in a row and resolves after several successes
- **No lost alerts:** a notification is saved in the same transaction as the incident and retried until it is delivered
- **Survives restarts:** failure counters are restored from the stored checks
- **Clean shutdown:** running checks finish and their results are saved

## Quick start

You need Docker with Compose.

1. Create the settings and set `POSTGRES_PASSWORD`:

   ```bash
   cp .env.example .env
   ```

2. Create the list of targets and edit it:

   ```bash
   cp monitors.example.yaml monitors.yaml
   ```

3. Start the service and its database:

   ```bash
   docker compose up -d --build
   ```

4. Check that it works:

   ```bash
   curl http://localhost:8080/health
   docker compose logs -f uptime
   ```

After changing `monitors.yaml`, run `docker compose restart uptime`.

### Telegram alerts

Create a bot with [@BotFather](https://t.me/BotFather), press **Start** in the chat with it, and put the bot token
and your chat ID into `.env`. Without them the service works, but sends no alerts.

## Monitors

```yaml
monitors:
  - name: Website
    type: http
    target: https://example.com
```

| Field | Meaning | Default |
|---|---|---|
| `name` | Unique name; renaming creates a new monitor | required |
| `type` | `http`, `tcp`, `dns` or `tls` | required |
| `target` | URL for `http`, `host:port` for `tcp` and `tls`, host name for `dns` | required |
| `interval` | Time between checks | `60s` |
| `timeout` | Time limit of one check, shorter than `interval` | `10s` |
| `failure_threshold` | Failures in a row that open an incident | `3` |
| `recovery_threshold` | Successes in a row that resolve it | `2` |
| `expected_status` | Expected status code, `http` only | `200` |
| `cert_expiry_days` | Fail when the certificate expires sooner, `tls` only | `14` |

A monitor removed from the file is disabled, and its history stays in the database.

## How it works

```mermaid
flowchart LR
    F[monitors.yaml] --> S[Scheduler<br/>min-heap]
    S -- jobs --> W[Worker pool]
    W -- results --> P[Processor<br/>incidents]
    P --> DB[(PostgreSQL)]
    DB --> N[Notifier]
    N --> T[Telegram]
```

It is one binary whose parts are connected by Go channels. The scheduler picks the next monitor from a min-heap,
a fixed number of workers run the checks, and a single goroutine owns the failure counters, so they need no locks.
The database allows only one open incident per monitor.

The reasons behind the main decisions are in [docs/adr](docs/adr).

**Stack:** Go, PostgreSQL, pgx, goose, viper, slog, testify, testcontainers, golangci-lint, Docker, GitHub Actions.

## Development

You need Go and a running Docker: integration tests start a real PostgreSQL.

```bash
go test -race ./...
golangci-lint run ./...
```

## Roadmap

- **v0.2:** REST API, CLI, public status page, Slack and email alerts
- **v0.3:** Prometheus metrics, Grafana dashboard, tracing, load testing
- **v1.0:** workers in several regions, Helm chart

## License

[MIT](LICENSE)
