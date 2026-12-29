# 11. Sign in with GitHub

Status: accepted, 2026-12-29

## Context

Typing a long password on every device is inconvenient, and most people who run the service have a GitHub account.

## Decision

GitHub is a second way to sign in. The password is still required in the settings,
so an outage of GitHub does not lock the owner out.

The service uses the OAuth authorization code flow with the `golang.org/x/oauth2` package:

- The settings hold the numeric ID of one account. A GitHub name can be changed and then taken by someone else.
- The app asks for no scopes, because the public profile has the ID. The token is used for one request and not stored.
- A random `state` in a cookie proves that the same browser started the sign-in.
- PKCE makes a stolen code useless: the exchange needs a secret that only this cookie has.
- After the check the browser gets the same session as with the password.

Google was considered too. For one owner a second provider adds settings, but no new possibility.

## Consequences

- Every installation needs its own OAuth app and an address that GitHub can send the browser back to.
- The security of the admin page now depends on the GitHub account too, so it should have two-factor authentication.
- Another ID in the settings does not end the sessions that are already open. A new password does.
