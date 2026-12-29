# 8. Render the pages on the server

Status: accepted, 2026-12-29

## Context

The status page is public and must refresh itself. A separate frontend would need its own build, its own
dependencies and a second thing to deploy.

## Decision

Pages are Go templates inside the binary. HTMX asks for the page again every 30 seconds and replaces one block.
HTMX, the styles and the icon are inside the binary too, so the browser loads nothing from other sites, and a
Content-Security-Policy forbids it.

The status is read from the database at most once in 15 seconds and shared between all visitors.
It holds no targets and no error texts, so the page and the API cannot show them by mistake.
Checks during maintenance are not counted in the uptime.

## Consequences

- There is still one binary to run, and the page works without JavaScript.
- Visitors do not load the database, but see changes up to 45 seconds late.
- The names of the enabled monitors are public.
- The days are counted from raw checks. With many monitors this will need a table of daily totals.
