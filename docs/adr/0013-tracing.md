# 13. Traces of checks

Status: accepted, 2027-01-02

## Context

Metrics show that checks became slow, but not where one of them spent its time. A check goes through
several goroutines that are connected by channels, and a context does not go through a channel.

## Decision

The service records a trace of every check with OpenTelemetry and sends it over OTLP.
The package `internal/tracing` wraps the checkers and the store, so only this package knows about OpenTelemetry.

A check result carries the ID of its trace as text in the W3C `traceparent` format,
and the processor continues the trace from it.

Tracing is off without `UPTIME_TRACES_URL`. `UPTIME_TRACES_SHARE` limits the part of the checks that is recorded.

## Consequences

- The same text can later travel in a message between workers in different regions.
- The owner can choose any program that accepts OTLP. Docker Compose has Jaeger.
- Targets and logins are not part of a trace, and a checked site does not receive the ID.
- An alert is sent later from the database and is not part of the trace.
