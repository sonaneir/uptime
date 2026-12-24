# 1. Single binary with a channel pipeline

Status: accepted, 2026-12-24

## Context

The service has to run many checks concurrently, stay simple to deploy, and later support
workers in several regions.

## Decision

v0.1 is one binary. Its parts are connected by Go channels:
scheduler -> jobs -> workers -> results -> processor. The number of workers is fixed.
A single processor goroutine owns the failure counters and restores them from stored checks on start.

## Consequences

- One process is easy to run and debug, and the counters need no locks.
- When all workers are busy, the scheduler waits, so checks can start late instead of piling up.
- Distributed workers (v1.0) can replace the channels with a message broker.
- If the host loses its own network, every target looks down. Checks from several regions will solve this.
