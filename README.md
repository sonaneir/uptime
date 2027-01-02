<div align="center">

<img src="internal/httpserver/static/icon.svg" width="96" alt="uptime logo">

# uptime

**Self-hosted uptime monitoring for websites, APIs and ports, written in Go.**<br>
It checks them on a schedule, opens an incident when one goes down and alerts you in Telegram, Slack or email.

<a href="https://github.com/sonaneir/uptime/actions/workflows/ci.yml"><img src="https://github.com/sonaneir/uptime/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
<a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/sonaneir/uptime?color=55657f" alt="Go version"></a>
<a href="https://github.com/sonaneir/uptime/pkgs/container/uptime"><img src="https://img.shields.io/badge/image-amd64%20%7C%20arm64-55657f" alt="Docker image for amd64 and arm64"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-55657f" alt="MIT license"></a>

[Quick start](#quick-start) · [Server](#run-on-a-server) · [Dashboard](#dashboard) · [API](#monitors) · [How it works](#how-it-works) · [Development](#development)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/status-dark.png">
  <img width="880" alt="The status page: six services with their state, uptime and the last 30 days" src="docs/images/status-light.png">
</picture>

</div>

An alert says what is down and why, and the next one says how long it was down:

```text
🔴 Website is down
Reason: got status 503, want 200
Time: 29 Dec, 10:14 UTC
Address: https://example.com

🟢 Website is up again
Was down for: 5 min
Reason: got status 503, want 200
Time: 29 Dec, 10:14 to 10:19 UTC
Address: https://example.com
```

## Features

<table>
  <tr>
    <td width="33%" valign="top"><b>Four kinds of checks</b><br><sub>HTTP(S) status, TCP port, DNS record and the expiry of a TLS certificate.</sub></td>
    <td width="33%" valign="top"><b>No false alarms</b><br><sub>An incident opens after several failures in a row and resolves after several successes, even if the service restarts in between.</sub></td>
    <td width="33%" valign="top"><b>No lost alerts</b><br><sub>An alert is saved together with the incident and retried until it is delivered. A broken channel does not delay the others.</sub></td>
  </tr>
  <tr>
    <td width="33%" valign="top"><b>Maintenance windows</b><br><sub>Planned work sends no alerts. A target that is still down afterwards does.</sub></td>
    <td width="33%" valign="top"><b>Public status page</b><br><sub>The state of every monitor and its last 30 days, without addresses and error texts.</sub></td>
    <td width="33%" valign="top"><b>Admin page</b><br><sub>Monitors, response times, incidents and maintenance in a browser, behind a password or a GitHub account.</sub></td>
  </tr>
  <tr>
    <td width="33%" valign="top"><b>REST API and YAML</b><br><sub>Monitors change without a restart, one by one or from a file. Every request needs a token.</sub></td>
    <td width="33%" valign="top"><b>Metrics and dashboard</b><br><sub>Prometheus metrics, a ready Grafana dashboard and Go profiles on a private port.</sub></td>
    <td width="33%" valign="top"><b>Easy to run</b><br><sub>Docker Compose starts everything. HTTPS with a free certificate takes two settings.</sub></td>
  </tr>
</table>

## Quick start

You need Docker with Compose.

1. Create the settings and set `POSTGRES_PASSWORD`:

   ```bash
   cp .env.example .env
   ```

2. Start the service and its database:

   ```bash
   docker compose up -d --build
   ```

3. Create an API token. It is shown only once:

   ```bash
   docker compose exec uptime /uptime token create laptop
   ```

4. Add the first monitor, with your token instead of `uptime_...`:

   ```bash
   curl http://localhost:8080/api/v1/monitors \
     -H "Authorization: Bearer uptime_..." \
     -d '{"name": "Website", "type": "http", "target": "https://example.com"}'
   ```

The first check runs at once. To see problems, run `docker compose logs -f uptime`.

### Monitors in a file

To keep the list under version control, describe the monitors in a file like
[monitors.example.yaml](monitors.example.yaml) and apply it. The fields are the same as in the [API](#monitors).

```bash
export UPTIME_TOKEN=uptime_...
docker compose exec -T -e UPTIME_TOKEN uptime /uptime apply -f - < monitors.yaml
```

It prints what was created, updated and disabled. A monitor that is not in the file is disabled, but keeps its history.
With Go installed, `go run ./cmd/uptime apply -f monitors.yaml` does the same; `UPTIME_URL` or `-url` sets the address
of another server.

### Alerts

Alerts go to every channel that has settings in `.env`. Without any the service works, but sends no alerts.

- **Telegram:** create a bot with [@BotFather](https://t.me/BotFather), press **Start** in the chat with it,
  and set the bot token and your chat ID.
- **Slack:** create an app at [api.slack.com/apps](https://api.slack.com/apps), turn on **Incoming Webhooks**,
  add a webhook to a channel and set its URL.
- **Email:** set the SMTP server and login from your mail provider, and the addresses of the sender and the recipient.
  Many hosting providers block the usual mail ports, see [.env.example](.env.example).

Alerts contain the address of the target, but never a login or parameters from a URL.
After a change run `docker compose up -d`.

## Run on a server

Every change in `main` is published as `ghcr.io/sonaneir/uptime` for amd64 and arm64, so a small server
does not have to build anything. You need Docker with Compose and Git.

1. Get the project and create `.env` as in the quick start:

   ```bash
   git clone https://github.com/sonaneir/uptime.git
   cd uptime
   ```

2. Download the images and start:

   ```bash
   docker compose pull
   docker compose up -d --no-build
   ```

3. Create a token and add monitors as in the quick start.

The containers start again after a reboot. PostgreSQL has no published port, and the HTTP port listens
only on `127.0.0.1`, so neither can be reached from the internet. To open the site, see below.

### Open it to the internet

You need a domain with a DNS record of type `A` that points to the server, and open ports 80 and 443.
The [status page](#status-page) becomes public, so check the names of your monitors first.

1. Set both lines in `.env`:

   ```bash
   COMPOSE_PROFILES=https
   UPTIME_DOMAIN=status.example.com
   ```

2. Start nginx:

   ```bash
   docker compose up -d --no-build
   ```

It gets a certificate from [Let's Encrypt](https://letsencrypt.org) in about a minute, renews it later
and sends visitors from HTTP to HTTPS. If the site does not open, run `docker compose logs nginx`.
Port 8080 stays closed from the internet.

### Metrics and profiles

The service has [Prometheus](https://prometheus.io) metrics at `http://127.0.0.1:9091/metrics` and Go profiles
at `/debug/pprof/`. This port has no password, so it listens only on `127.0.0.1`. From your own computer open it over SSH:

```bash
ssh -L 9091:127.0.0.1:9091 your-server
```

| Metric | Meaning |
|---|---|
| `uptime_checks_total` | Finished checks by `type` and `result` |
| `uptime_check_duration_seconds` | How long checks take, by `type` |
| `uptime_checks_running`, `uptime_workers` | Checks that run right now and the most that can |
| `uptime_check_save_duration_seconds` | How long saving a check takes |
| `uptime_check_save_errors_total` | Checks that were not saved |
| `uptime_schedule_delay_seconds` | How much later than planned checks start |
| `uptime_alerts_total` | Attempts to send an alert by `channel` and `result` |
| `uptime_alerts_waiting` | Alerts in the queue by `channel` |

### Dashboard

Prometheus keeps the metrics for 15 days and Grafana draws them. Both are off by default:

```bash
docker compose --profile prometheus --profile grafana up -d
```

Open <http://localhost:3000>: the dashboard is already there. It shows how many checks run, how late they start,
how busy the workers are and what fails. Neither program has a login, so both listen only on `127.0.0.1`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-dark.png">
  <img alt="The Grafana dashboard: the workers were all busy and checks started late, then more workers were added and the delay went away" src="docs/images/dashboard-light.png">
</picture>

Here two workers were not enough and checks started late. With ten workers the delay went away.

Grafana needs about 300 MB of memory. On a small server run only Prometheus: add it to `.env`,
for example `COMPOSE_PROFILES=https,prometheus`, and repeat `docker compose up -d --no-build`.
Then start Grafana on your own computer with Docker Desktop, in a copy of this project that has an `.env`:

```bash
ssh -N -L 9090:127.0.0.1:9090 your-server
```

```bash
UPTIME_PROMETHEUS_URL=http://host.docker.internal:9090 docker compose up -d grafana
```

### Traces

A trace shows where one check spends its time: the check itself, saving it and opening an incident.
They are off by default. To look at them with [Jaeger](https://www.jaegertracing.io), set the address in `.env`:

```bash
UPTIME_TRACES_URL=http://jaeger:4318
```

Then start both and open <http://localhost:16686>:

```bash
docker compose --profile jaeger up -d
```

With many monitors record only a part of the checks, for example `UPTIME_TRACES_SHARE=0.1`.
Any other program that accepts OpenTelemetry traces over HTTP works too.

### Update

```bash
git pull
docker compose pull
docker compose up -d --no-build
```

Database migrations run at startup. To run a certain version, set `UPTIME_VERSION` in `.env` to a full commit SHA
from `main` and repeat the last two commands. Going back does not undo migrations, so save the database first:

```bash
docker compose exec -T db pg_dump -U uptime uptime > backup.sql
```

If Docker needs `sudo`, run the whole line with it, or it can hang on the password prompt:

```bash
sudo sh -c 'docker compose exec -T db pg_dump -U uptime uptime > backup.sql'
```

## Status page

The page at `/` needs no login: <http://localhost:8080> after the quick start. It shows the names of the enabled
monitors, so choose names that visitors may see. The same data is at `GET /api/v1/status`.
Checks during maintenance are not counted in the uptime.

## Admin page

At `/admin` you can add, change, turn off and delete monitors, plan maintenance, and see
response times and incidents.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/monitor-dark.png">
  <img alt="The page of a monitor: its state, uptime and a chart of the response time in the last 24 hours" src="docs/images/monitor-light.png">
</picture>

The page is off until you set a password:

1. Choose a password of at least 12 characters. The command prints a line with its hash:

   ```bash
   docker compose run --rm --no-deps uptime password
   ```

2. Put the line into `.env`, with the single quotes, and run `docker compose up -d`.

A new password signs out every browser.

You can also sign in with GitHub. The password stays as a backup:

1. On GitHub open Settings → Developer settings → OAuth apps and register a new app. The callback URL is
   `https://<your domain>/admin/login/github/callback`. Create a client secret.
2. Find the ID of your account: it is `id` at `https://api.github.com/users/<your name>`.
3. Put `UPTIME_GITHUB_CLIENT_ID`, `UPTIME_GITHUB_CLIENT_SECRET` and `UPTIME_GITHUB_USER_ID` into `.env`
   and run `docker compose up -d`.

Only the account with this ID gets in.

## Monitors

| Request | What it does |
|---|---|
| `GET /api/v1/monitors` | List all monitors |
| `POST /api/v1/monitors` | Create a monitor |
| `GET /api/v1/monitors/{id}` | Get one monitor |
| `PUT /api/v1/monitors/{id}` | Replace its settings |
| `DELETE /api/v1/monitors/{id}` | Delete it with its whole history |
| `PUT /api/v1/monitors` | Make the monitors match a list; the missing ones are disabled |
| `GET /api/v1/monitors/{id}/checks` | List its checks from new to old |
| `GET /api/v1/incidents` | List incidents; filter with `?monitor_id=1` and `?open=true` |
| `GET /api/v1/maintenance-windows` | List maintenance windows |
| `POST /api/v1/maintenance-windows` | Plan a window for one monitor, or for all without `monitor_id` |
| `DELETE /api/v1/maintenance-windows/{id}` | Delete a window |

Checks and incidents come in pages of 100. For the next page add `?before=` with the last ID you got;
`?limit=` changes the page size, up to 500.

The page `/docs` of the service describes every request and can send it. It is made from
[api/openapi.yaml](api/openapi.yaml), which the service also serves as `/openapi.yaml`. A monitor has these fields:

| Field | Meaning | Default |
|---|---|---|
| `name` | Unique name | required |
| `type` | `http`, `tcp`, `dns` or `tls` | required |
| `target` | URL for `http`, `host:port` for `tcp` and `tls`, host name for `dns` | required |
| `interval` | Time between checks | `60s` |
| `timeout` | Time limit of one check, shorter than `interval` | `10s` |
| `failure_threshold` | Failures in a row that open an incident | `3` |
| `recovery_threshold` | Successes in a row that resolve it | `2` |
| `expected_status` | Expected status code, `http` only | `200` |
| `cert_expiry_days` | Fail when the certificate expires sooner, `tls` only | `14` |
| `enabled` | `false` stops the checks and keeps the history | `true` |

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
  <img alt="nginx passes requests to the API and the pages. Their changes go to the scheduler, which sends jobs to the worker pool. Workers send results to the processor, which saves them in PostgreSQL. The notifier reads alerts from the database and sends them to every channel." src="docs/images/architecture-light.svg">
</picture>

It is one binary whose parts are connected by Go channels. The scheduler picks the next monitor from a min-heap,
a fixed number of workers run the checks, and a single goroutine owns the failure counters, so they need no locks.
After a change over the API or on the admin page these parts reload the monitors from the database.
The database allows only one open incident per monitor.

The reasons behind the main decisions are in [docs/adr](docs/adr).

**Stack:** Go, PostgreSQL, pgx, goose, viper, slog, testify, testcontainers, golangci-lint, HTMX, nginx, Docker, GitHub Actions.

## Development

You need Go and a running Docker: integration tests start a real PostgreSQL.

```bash
go test -race ./...
golangci-lint run ./...
```

Every change goes through a pull request, and GitHub Actions checks it:

```mermaid
flowchart LR
  pr[Pull request] --> test[Tests with the race detector] & lint[Linters] & build[Build]
  test & lint & build --> image[Docker image<br>amd64 and arm64]
  image -- only from main --> registry[(ghcr.io)]
```

A server then downloads the image, see [Update](#update).

## Roadmap

- **v0.3:** Prometheus metrics, Grafana dashboard, tracing, load testing
- **v1.0:** workers in several regions, Helm chart

## License

[MIT](LICENSE)
