# 3. Store incidents and notifications separately from checks

Status: accepted, 2026-12-24

## Context

Incidents could be computed from raw checks, but thresholds change over time and old checks will be deleted.
Alerts must not be lost when the notification channel or the service itself is down.

## Decision

Incidents have their own table. The database allows only one open incident per monitor.
A notification row is written in the same transaction as the incident change, and a separate
notifier sends pending rows and retries failures.

## Consequences

- Incident history survives the deletion of old checks.
- A slow notification channel does not delay checks.
- A crash between sending and saving the result can produce a duplicate alert. A duplicate is better than a lost alert.
