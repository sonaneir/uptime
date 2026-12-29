# 7. Deliver alerts to every channel separately

Status: accepted, 2026-12-29

## Context

Alerts go to several channels. If one of them is down, the others must still get the alert at once,
and a retry must not repeat it where it has already arrived.

## Decision

An incident change queues one row per channel that is turned on, still in the same transaction.
Every row has its own attempts, next attempt and delivery time.
Every channel has its own notifier goroutine that reads only the rows of its channel.

## Consequences

- A slow or broken channel delays only its own alerts.
- A new channel gets alerts about new events only, not the old ones.
- Alerts of a channel that is turned off stay in the queue and are sent when it is turned on again.
- With no channels nothing is queued.
