# 10. HTTPS with nginx

Status: accepted, 2026-12-29

## Context

The status page has to be open to everyone, and the admin page sends a password, so the site needs HTTPS.
The service listens only on `127.0.0.1`. Many people will run it at home, without a domain.

## Decision

nginx runs as one more container of the Compose project. It is in the profile `https`, so it is off by default.
Only nginx publishes ports to the internet: 80 and 443.

nginx gets and renews the Let's Encrypt certificate itself with its ACME module, which is part of the official image.
certbot would need one more container, shared files and a reload after every renewal.
The certificate is stored in a volume, because Let's Encrypt limits how often it can be issued.

nginx also limits sending the sign-in form: 10 requests a minute from one address, with a small reserve.
Requests with another host name get no answer.

## Consequences

- The whole setup is two lines in `.env` and a DNS record.
- Port 80 has to stay open: Let's Encrypt uses it to check the domain.
- Published ports of Docker bypass `ufw`, so a port in `compose.yaml` is open even when `ufw` denies it.
- One more proxy in front, such as Cloudflare, would hide the addresses of visitors from nginx,
  and the limit would count all of them as one.
