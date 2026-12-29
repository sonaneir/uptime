# 6. Open no incidents during maintenance

Status: accepted, 2026-12-29

## Context

Planned work must not wake anyone up. Either the incident is opened and only its alert is muted,
or no incident is opened until the window is over.

## Decision

Checks run and are saved as usual, but a failure inside a window opens no incident. If the target is still down after
the window, the next failed check opens one, and it starts at the end of the window. The alert takes the usual way.
An incident that was opened before the window is resolved inside it, and the message about recovery is sent.

The processor asks the database about windows only when it is about to open an incident.

## Consequences

- Planned work does not appear in the list of incidents.
- A new or deleted window works at once, without a reload.
- The alert after a window comes with the next check, so it can be late by one interval.
