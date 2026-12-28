# 4. Describe the API first and protect it with tokens

Status: accepted, 2026-12-28

## Context

The CLI, the admin page and other people's scripts need one API. The public status page must work without a login.

## Decision

`api/openapi.yaml` is written before the handlers, and CI checks it. Everything under `/api/v1` needs a token
except the public status. A token is random, it is shown once, and the database stores only its SHA-256 hash.
A slow password hash is not needed, because a long random token cannot be guessed.

Lists are paged by ID and not by offset.

## Consequences

- A change of the API is visible in review as a change of one file.
- The description can drift from the code, so tests of the handlers follow it.
- A leaked database does not reveal the tokens, but a lost token cannot be shown again, only replaced.
- New rows do not shift the pages while a client reads them.
