# 5. The database owns the list of monitors

Status: accepted, 2026-12-28. Replaces the sync on start from [ADR 2](0002-monitors-file.md).

## Context

Since v0.1 the service syncs `monitors.yaml` on every start and disables monitors that are not in the file.
With the API and the admin page, a monitor added there would be disabled by the next restart.

## Decision

The database is the only source of truth. The service does not read the file on start.
`uptime apply -f monitors.yaml` sends the list to the API, and only this command disables missing monitors.

## Consequences

- The file format stays the same, and existing monitors stay in the database after the update.
- A restart never changes the list.
- Applying a file overrides changes made in the admin page, so it is an explicit step.
