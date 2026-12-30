# 12. Metrics and profiles on a private port

Status: accepted, 2026-12-30

## Context

The owner needs to know whether the service keeps up and what slows it down. Metrics and profiles tell this,
but they also show how the service is built, and taking profiles costs processor time.
The public port is open to everyone through nginx.

## Decision

A second HTTP server serves `/metrics` for Prometheus and `/debug/pprof/` for the pprof tool.
It is off unless `UPTIME_METRICS_ADDR` is set. Docker Compose sets it and publishes the port only on `127.0.0.1`.

Prometheus asks the service for the metrics. The service does not know about Prometheus and works without it.

## Consequences

- A mistake in the nginx settings cannot open the metrics, because nginx passes requests only to the public port.
- There is no password on this port, so it must never be published to the internet.
- From another computer it is reached through SSH.
