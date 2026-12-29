# 9. Sign in to the admin page with one password

Status: accepted, 2026-12-29

## Context

The owner manages monitors in a browser. There is one owner, so accounts and roles are not needed.
API tokens are for programs: a browser would have to keep one where scripts can read it.

## Decision

The settings hold a bcrypt hash of one password. The command `uptime password` creates it. Without it the page is off.

After signing in the browser gets a random session in a cookie that scripts cannot read. The database keeps only
its hash for seven days. The hash also depends on the password hash, so a new password ends all sessions.

Forms sent from other sites are rejected with `http.CrossOriginProtection` from the standard library.
One password is checked at a time, so guessing cannot take the whole processor from the monitoring.

## Consequences

- Signing out works at once, and a restart does not sign the owner out.
- During a flood of guesses the owner may have to try several times. Limits for one address belong to the proxy
  in front of the service, which knows the address of the visitor.
- The proxy must pass `Host` and `X-Forwarded-Proto`.
