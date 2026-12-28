# 2. Monitors are defined in a YAML file

Status: accepted, 2026-12-24. The sync on start is replaced by [ADR 5](0005-database-owns-monitors.md).

## Context

The REST API and the CLI arrive in v0.2, but v0.1 already needs a way to define monitors.

## Decision

The service reads `monitors.yaml` on start and syncs it to PostgreSQL, matching monitors by unique name.
A monitor removed from the file is disabled, not deleted.

## Consequences

- The list of monitors can be reviewed and versioned like code.
- Changing the list requires a restart in v0.1.
- Renaming a monitor creates a new one, and the old one keeps its history.
- `uptime apply` (v0.2) can reuse the same format.
